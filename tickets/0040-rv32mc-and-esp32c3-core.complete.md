# Ticket 0040: RV32MC Extensions & ESP32-C3 Core Profile

- **Slug:** `0040-rv32mc-and-esp32c3-core`
- **Branch:** `0040-rv32mc-and-esp32c3-core`
- **Status:** Complete
- **Dependencies:** `0039-core-rv32-vm-and-harness` (complete)

## Objective
Extend `CoreRV32VM` with the `RV32M` (integer multiply/divide) and `RV32C` (16-bit compressed) ISA extensions, add zero-copy alias mapping to `MemoryBus`, and implement the `ESP32C3` target profile with its real I-Bus/D-Bus memory map, `UART0`, `GPIO`, and non-essential setup scratchpads.

**Out of scope (deferred to Ticket 0041):** `LEDC`, `TWAI0`, `SYSTIMER`, and `INTMTX` IRQ routing. Ticket 0040 is strictly **polling-first**; document in code and tests that `WFI` only observes peripherals whose `IRQPending` is explicitly wired.

---

## Requirements

### 1. `RV32M` Extension (Gated by `ISAFlags`)
- Implement all 8 `RV32M` instructions (`MUL`, `MULH`, `MULHSU`, `MULHU`, `DIV`, `DIVU`, `REM`, `REMU`) when the `M` flag is enabled in `ISAFlags`. If disabled, executing an `M` opcode must raise an illegal instruction trap.
- Enforce exact RISC-V division edge cases (must never panic):
  - `DIV` / `DIVU` by `0` → result `0xFFFFFFFF` (`-1`).
  - `REM` / `REMU` by `0` → result equals the dividend (`rs1`).
  - Signed overflow `INT32_MIN / -1` (`0x80000000 / 0xFFFFFFFF`) → `DIV` returns `0x80000000`, `REM` returns `0`.

### 2. `RV32C` Compressed Extension (Gated by `ISAFlags`)
- When the `C` flag is enabled in `ISAFlags`:
  - Relax instruction fetch alignment to **2-byte boundaries** (`PC % 2 == 0`); misaligned fetch trap only triggers on odd PCs.
  - Fetch the low 16 bits at `PC`. If `insn & 0x3 != 0x3`, decode/decompress as a 16-bit `RV32C` instruction and advance `PC += 2` (unless modified by a branch/jump/trap).
  - If `insn & 0x3 == 0x3`, fetch the upper 16 bits at `PC + 2` (correctly handling 32-bit instructions straddling a 4-byte boundary) and advance `PC += 4`.
  - Implement standard `RV32C` quadrants (`Q0`, `Q1`, `Q2`), including `C.ADDI4SPN`, `C.LW`, `C.SW`, `C.NOP`/`C.ADDI`, `C.JAL`, `C.LI`, `C.ADDI16SP`/`C.LUI`, `C.SRLI`/`C.SRAI`/`C.ANDI`/`C.SUB`/`C.XOR`/`C.OR`/`C.AND`, `C.J`, `C.BEQZ`, `C.BNEZ`, `C.SLLI`, `C.LWSP`, `C.JR`/`C.MV`/`C.EBREAK`/`C.JALR`/`C.ADD`, `C.SWSP`.
  - Maintain 1 retired instruction = 1 cycle accounting for both 16-bit and 32-bit instructions.
- When the `C` flag is disabled, preserve strict 4-byte PC alignment.

### 3. Zero-Copy Alias Mapping in `MemoryBus`
- Add explicit alias mapping support to `MemoryBus` (flat slice/array-backed hot path—no maps in hot path).
- Aliases **must share the exact same backing `[]byte` slice** as their primary region—no copied windows or synchronized mirrors.
- Writes through one alias must be immediately visible when read through any other alias of the same backing slice.

### 4. `ESP32C3` Profile & Peripherals
Create the `ESP32C3` target profile (e.g. `pkg/rv32vm/esp32c3.go` or dedicated peripheral files in `pkg/rv32vm`):
- **ISA:** `RV32IMC` enabled by default.
- **Memory Map & Aliases (ESP32-C3 TRM):**
  - **Flash (4 MB default, configurable):** I-Bus `0x42000000` and D-Bus `0x3C000000` aliased to the same backing slice.
  - **SRAM (400 KB):** I-Bus `0x4037C000` and D-Bus `0x3FC7C000` aliased to the same backing slice.
- **Active Peripherals (Strict Offset Policy):**
  - **Unknown offsets inside active peripheral blocks MUST trap** (do not silently swallow unimplemented registers inside `UART0` or `GPIO`).
  - **`UART0` (`0x60000000`):**
    - `UART_FIFO_REG` (`0x00`): writes push bytes to `VirtualPinBus.UARTTx`; reads pop bytes from `VirtualPinBus.UARTRx`.
    - `UART_STATUS_REG` (`0x1C`): exposes `RXFIFO_CNT` (bits `7:0`) and `TXFIFO_CNT` (bits `23:16`).
    - `UART_INT_RAW_REG` (`0x04`), `UART_INT_ST_REG` (`0x08`), `UART_INT_ENA_REG` (`0x0C`), `UART_INT_CLR_REG` (`0x10`) for polling status.
  - **`GPIO` (`0x60004000`):**
    - `GPIO_OUT_REG` (`0x04`), `GPIO_OUT_W1TS_REG` (`0x08`), `GPIO_OUT_W1TC_REG` (`0x0C`).
    - `GPIO_ENABLE_REG` (`0x20`), `GPIO_ENABLE_W1TS_REG` (`0x24`), `GPIO_ENABLE_W1TC_REG` (`0x28`).
    - `GPIO_IN_REG` (`0x3C`).
    - Wire output/enable/input state directly to `VirtualPinBus` GPIO fields.
- **Non-Essential Setup Scratchpads (Read-As-Written):**
  - Map **only** the known non-essential setup windows as read-as-written scratchpad regions so bare-metal init code does not trap on clock/pin-mux setup:
    - `SYSTEM` (`0x600C0000`, 4 KB)
    - `IO_MUX` (`0x60009000`, 4 KB)
    - `RTC_CNTL` (`0x60008000`, 4 KB)
  - Any other unmapped MMIO address must continue to trap strictly.

---

## Verification & Tests
- **RV32M tests:** All 8 ops, plus divide-by-zero (`DIV`, `DIVU`, `REM`, `REMU`), signed overflow (`INT32_MIN / -1`), and illegal-instruction trap when `M` is disabled.
- **RV32C tests:** Compressed arithmetic/stack/branch/jump instructions, 2-byte PC increments, 32-bit instruction fetched at a halfword-aligned address (`PC % 4 == 2`), and 4-byte alignment trap when `C` is disabled.
- **Alias tests:** Write through ESP32-C3 D-Bus SRAM/Flash alias and verify immediate visibility via I-Bus alias (and vice versa).
- **ESP32-C3 peripheral tests:**
  - `UART0` TX/RX FIFO round-trip through `VirtualPinBus` + `UART_STATUS_REG` counts.
  - `GPIO` `OUT`, `W1TS`, `W1TC`, `ENABLE`, and `IN` reflected on `VirtualPinBus`.
  - `SYSTEM`, `IO_MUX`, and `RTC_CNTL` read-as-written scratchpad behavior.
  - Strict trap verification on unknown register offsets inside `UART0` and `GPIO`, and on unmapped MMIO addresses.
- Run `go test ./... -count=1` and `go build ./pkg/rv32vm ./cmd/demo` — all must pass.
- Rename ticket to `tickets/0040-rv32mc-and-esp32c3-core.complete.md` with a concise Completion Summary, commit, and push to branch `0040-rv32mc-and-esp32c3-core`.

---

## Clarification Log

- Starting from completed 0039 on branch `0040-rv32mc-and-esp32c3-core`; baseline `go test ./...` was green.
- Architecture decisions relayed by Sam/Gemini: 1A/RV32MC + C3 core, 2A/real dual-bus aliases, 3A/exact active registers with known setup scratchpads, 4A/polling-first with `WFI` seeing only explicitly wired `IRQPending`.
- `VirtualPinBus.UARTRx` is added alongside `UARTTx` so UART FIFO reads have a receive source.
- `CANFrame` queues remain per-controller slots from 0039; TWAI is deferred.

---

## Completion Summary

Implemented on `0040-rv32mc-and-esp32c3-core`:

- **RV32M:** all eight multiply/divide operations, gated by `ExtM`; divide-by-zero, `INT32_MIN / -1`, and signed/unsigned high-half edge cases are handled without panics. Disabled `M` raises an illegal-instruction trap.
- **RV32C:** compressed fetch/decode for Q0/Q1/Q2, 2-byte PC alignment and increments, 32-bit instructions at halfword-aligned PCs, relaxed branch/jump target alignment, and strict 4-byte alignment when `C` is disabled. All requested arithmetic, load/store, branch, jump, stack, and register instructions are covered.
- **Memory aliases:** `MemoryBus.Aliases` maps additional windows to the same backing slice by reference. Reads, writes, ELF image fitting/copying, and direct backing-slice mutation all use zero-copy aliases.
- **ESP32-C3 profile:** `NewESP32C3` creates an RV32IMC core at the real I-Bus addresses, a configurable 4 MB flash and 400 KB SRAM, D-Bus aliases, active `UART0`/`GPIO` registers, and read-as-written `SYSTEM`, `IO_MUX`, and `RTC_CNTL` setup windows. UART FIFO traffic is backed by `VirtualPinBus.UARTTx`/`UARTRx`; UART and GPIO unknown active offsets trap; unmapped MMIO traps. Per the agreed polling-first scope, all of these peripherals report `IRQPending() == false`, so `WFI` does not observe them until a later IRQ-routing ticket wires them.

Added tests cover RV32M operations and gating, RV32C arithmetic/ALU/stack/branch/jump/halfword-PC cases, zero-copy aliases, the ESP32-C3 memory map, UART FIFO/status/interrupt registers, GPIO output/enable/input registers, setup scratchpads, and strict MMIO traps.

Verification:

```text
go test ./pkg/rv32vm -count=1
ok  github.com/SamSoupSauce/project-engine/pkg/rv32vm

go test ./... -count=1
TEST_EXIT:0 (all packages ok)

go build ./pkg/rv32vm ./cmd/demo
BUILD:0
```
