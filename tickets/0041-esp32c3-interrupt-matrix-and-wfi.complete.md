# Ticket 0041: ESP32-C3 Interrupt Matrix, Peripheral IRQs, and WFI Wake Logic

## Status: Complete
**Branch:** `0041-esp32c3-interrupt-matrix-and-wfi`  
**Depends On:** `0040-rv32mc-and-esp32c3-core.complete.md`

---

## 1. Objective
Replace the polling stub (`IRQPending() == false`) from Ticket 0040 with an accurate implementation of the ESP32-C3 interrupt pipeline. This wires peripheral interrupt sources through the Interrupt Matrix to standard RISC-V CPU interrupts, implements the 64-bit System Timer (`SYSTIMER`) to generate real timer interrupts, and makes the CPU `WFI` instruction exit its waiting state when an interrupt is pending and enabled.

---

## 2. Technical Specification

### 2.1 Interrupt Architecture Overview
The ESP32-C3 features a two-tiered interrupt scheme:
1. **Peripheral Sources:** ~31 peripheral interrupt lines (UART0, GPIO, SYSTIMER, etc.).
2. **Interrupt Matrix (`INTERRUPT_CORE0` at `0x600C2000`):** Routes any of the peripheral sources to any of the 31 available CPU interrupt lines (CPU IRQ 1 to 31; CPU IRQ 0 is typically unassigned).
3. **Core Control:** Standard RISC-V CSRs (`mstatus.MIE`, `mie`, `mip`) determine whether a CPU interrupt triggers a trap or wakes a stalled `WFI`.


[ UART0 / GPIO / SYSTIMER ]
│ (Peripheral IRQ signals)
▼
[ Interrupt Matrix (INTERRUPT_CORE0) ] ── maps Source ID -> CPU IRQ Channel (1..31)
│
▼
[ CPU Interrupt Lines (mie / mip) ]
│
▼
[ Core Exec Loop: WFI Wake & Trap Vectoring ]

### 2.2 Interrupt Matrix Registers (`0x600C2000`)
Allocate MMIO block at `0x600C2000 - 0x600C21FC` on the D-Bus:
* **Source Allocation Registers:** `0x600C2000 + (source_id * 4)`
  * Each register holds a 5-bit value selecting the target CPU interrupt line ($1 \dots 31$). Writing `0` disables mapping for that source.
* **Target Peripheral Sources to wire in this ticket:**
  * Source 14: `UART0_INTR`
  * Source 15: `GPIO_INTR`
  * Source 35: `SYSTIMER_TARGET0_INTR`
* **Interrupt Type/Priority Registers (CLIC/PLIC hybrid controls):**
  * Implement read/write scratchpad behavior for `CPU_INTR_FROM_CPU_*` and type/level registers if accessed by standard ESP-IDF startup code.

### 2.3 SYSTIMER Peripheral (`0x60023000`)
Provide a lightweight 64-bit hardware timer module:
* **Counter:** 64-bit monotonic tick counter (incremented either by step count or wall clock ticks).
* **Target Comparator 0 (`SYSTIMER_TARGET0`):**
  * Registers: `TARGET0_HI` (`0x60023018`), `TARGET0_LO` (`0x6002301C`), and `TARGET0_CONF` (`0x60023020`).
  * When `counter >= target` and comparator is enabled, assert peripheral IRQ line 35.
* **Status & Clear:** Register write to `INT_CLR` clears the active interrupt signal.

### 2.4 Peripheral IRQ Signaling
Update existing peripherals to drive their respective interrupt lines:
* **UART0 (`0x60000000`):**
  * Set `UART0_INTR` when `UART_RXFIFO_CNT >= RX_FULL_THR` or transmission completes (if enabled in `UART_INT_ENA`).
  * Writing to `UART_INT_CLR` clears pending bits.
* **GPIO (`0x60004000`):**
  * Assert `GPIO_INTR` on pin level/edge events matching `GPIO_PINn_INT_TYPE`.
  * Writing to `GPIO_STATUS_W1TC` clears pin interrupt status.

### 2.5 CPU Core & WFI Wake Mechanics
* **Pending Evaluation (`EvaluateIRQs()`):**
  * For each active peripheral line, find mapped CPU line $N$ via the Interrupt Matrix.
  * If mapped, set bit $N$ in `mip` (`mip |= (1 << N)`).
  * If unmapped or cleared, clear bit $N$ in `mip`.
* **WFI Logic:**
  * If `core.isWaitingForInterrupt == true`:
    * Check if `(mip & mie) != 0`.
    * **Note:** Per RISC-V privileged spec, `WFI` wakes up if any enabled interrupt is pending `(mip & mie) != 0`, **regardless of the global `mstatus.MIE` bit**.
    * If condition met, set `core.isWaitingForInterrupt = false` and continue instruction execution.
  * If `mstatus.MIE == 1` and `(mip & mie) != 0`, execute standard trap vectoring via `mtvec`.

---

## 3. Implementation Steps

1. **`pkg/rv32vm/systimer.go`:**
   * Create `SysTimer` struct with 64-bit counter, target comparators, and interrupt clear/status registers.
2. **`pkg/rv32vm/intmatrix.go`:**
   * Implement the `InterruptMatrix` MMIO device.
   * Provide registration methods: `SetPeripheralIRQ(sourceID int, level bool)`.
   * Compute aggregated `cpuInterrupts uint32` mask on state changes.
3. **`pkg/rv32vm/esp32c3.go`:**
   * Instantiate `SysTimer` and `InterruptMatrix`.
   * Hook UART0 and GPIO interrupt outputs into `InterruptMatrix`.
   * Link matrix CPU outputs directly into core `mip`.
4. **`pkg/rv32vm/cpu.go`:**
   * Update step loop to inspect `(mip & mie) != 0` during `WFI` state.
   * Verify vectoring to `mtvec` when `mstatus.MIE` is enabled.

---

## 4. Verification & Acceptance Criteria

* **Go Test Coverage:**
  * `TestInterruptMatrix_RouteAndMask`: Validate that asserting source 14 with mapping 5 sets bit 5 in `mip`, and clearing or remapping to 0 drops it.
  * `TestSysTimer_AlarmMatch`: Set target comparator, advance ticks, verify peripheral line 35 fires and asserts core interrupt.
  * `TestWFI_WakeOnPending`: Execute `wfi` instruction with `mstatus.MIE = 0` and `mie.bit5 = 1`. Verify CPU stays halted until peripheral IRQ maps to bit 5, wakes up, and advances PC past `wfi` without taking an immediate trap.
  * `TestWFI_TrapOnGlobalEnable`: Same as above but with `mstatus.MIE = 1`; verify PC vectors to `mtvec`.
* **Build Verification:**
  ```bash
  go test ./pkg/rv32vm -count=1
  go test ./... -count=1
  go build ./pkg/rv32vm ./cmd/demo
  ```

* **Git Artifact:**
* Rename to `tickets/0041-esp32c3-interrupt-matrix-and-wfi.complete.md` upon clean push.



---

## 5. Completion Summary

Implemented the ESP32-C3 interrupt pipeline without adding engine or third-party dependencies to `pkg/rv32vm`:

- `intmatrix.go`: MMIO interrupt matrix at `0x600C2000` (512-byte window), 64 fixed source mappings, `SetPeripheralIRQ`, `Route`/`SetMapping`, source binding for UART0/GPIO/SYSTIMER, automatic refresh, and an aggregated CPU-line mask.
- `systimer.go`: 64-bit monotonic `SysTimer`, comparator 0 with ticket target offsets (`0x18`/`0x1C`/`0x20`), TRM interrupt block (`0x64`/`0x68`/`0x6C`/`0x70`), MMIO access, `Advance`/`Tick`/`Step`, and `INT_CLR` handling.
- `esp32c3.go`: instantiates the matrix and timer, maps both MMIO windows, binds UART0 source 14, GPIO source 15, and SYSTIMER target 0 source 35, and gives the core the matrix.
- `core.go`: `EvaluateIRQs()` clears stale mapped bits and applies the current matrix mask to `mip`; WFI now enters `isWaitingForInterrupt`, wakes on `(mip & mie) != 0` regardless of global `mstatus.MIE`, resumes without a trap when global enable is off, and vectors through `mtvec` when `mstatus.MIE` is set.
- `peripherals.go`: UART0 asserts its RX/TX interrupt source when enabled (with `UART_CONF1` RX threshold support), while GPIO implements pin interrupt types, status/W1TS/W1TC registers, and level/edge event latching.

Tests added: `TestInterruptMatrix_RouteAndMask`, `TestSysTimer_AlarmMatch`, `TestWFI_WakeOnPending`, `TestWFI_TrapOnGlobalEnable`, plus profile timer/UART/GPIO and MMIO coverage.

Verification:

```bash
go test ./pkg/rv32vm -count=1
go test ./... -count=1
go build ./pkg/rv32vm ./cmd/demo
```

Result: all tests pass (`TEST_EXIT:0`) and the build exits `0`.

---

## Clarification Log

- Prerequisite 0040 is complete; baseline `go test ./pkg/rv32vm` is green on branch `0041-esp32c3-interrupt-matrix-and-wfi`.
- The ticket does not name exact Go APIs for `SysTimer` and `InterruptMatrix`; implementation exposes `NewSysTimer`, `NewInterruptMatrix`, `SetPeripheralIRQ`, `Route`, and `CoreRV32VM.EvaluateIRQs`.
- UART0/GPIO interrupt sources retain their 0040 register models; their `IRQPending()` outputs are now fed into the matrix. GPIO interrupt-status programming is limited to the active register subset described here.
- WFI uses the RISC-V rule `(mip & mie) != 0`; global `mstatus.MIE` controls whether the wake takes a trap, not whether WFI wakes.

- `SYSTIMER` comparator register offsets in this ticket (`0x18`, `0x1C`, `0x20`) are kept as the public contract; the TRM's interrupt-control offsets (`INT_ENA 0x64`, `INT_RAW 0x68`, `INT_CLR 0x6C`, `INT_ST 0x70`) are implemented for status/clear.
- GPIO interrupt support adds the TRM status registers `0x44`/`0x48`/`0x4C` and pin configuration `0x74 + 4*n`; `GPIO_STATUS_W1TC` clears latched pin status.
- UART RX threshold uses `UART_CONF1` (`0x24`, RXFIFO full threshold bits 8:0); a zero threshold preserves the simple "any RX byte" behavior used by the 0040 FIFO tests.
- `CauseMachineExternalInterrupt` is the RISC-V external interrupt cause (11) used for all matrix-routed peripheral lines in this ticket.
