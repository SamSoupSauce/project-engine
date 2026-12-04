# 0039: Core 32-Bit RISC-V VM (RV32I) and Native Go Test Harness

**Branch:** `0039-core-rv32-vm-and-harness`

**Status:** COMPLETE — standalone `pkg/rv32vm` implementation with stdlib-only tests.

## Summary
Implement the chip-agnostic `CoreRV32VM` execution core (`RV32I` base integer ISA), flat `MemoryBus`, `VirtualPinBus` boundary, stdlib `debug/elf` binary loader, and a zero-dependency Go test harness inside `pkg/rv32vm/`. This establishes deterministic, cycle-bounded CPU execution and structured failure diagnostics before adding `ESP32C3` and `ESP32C6` peripheral subtypes.

## Requirements

### 1. Core VM & Memory Bus (`pkg/rv32vm/`)
* **`CoreRV32VM` (`core.go`):**
  * 32 general-purpose 32-bit registers (`Regs [32]uint32`, `Regs[0]` hardwired to `0`), `PC uint32`, `Halted bool`, `ClockHz uint64`, and `ISAFlags` (`ExtI`, `ExtM`, `ExtA`, `ExtC`).
  * Minimal Machine-mode CSRs: `mstatus`, `mtvec`, `mepc`, `mcause`, `mie`, `mip`, `mcycle`.
  * Full `RV32I` instruction decoder and executor (arithmetic, shifts, branches, jumps, loads/stores 8/16/32-bit with sign/zero extension, `LUI`, `AUIPC`, `ECALL`, `EBREAK`, `FENCE`, basic CSR ops).
  * `WFI` (Wait For Interrupt) fast-forward: when executed, skip remaining cycles in the current `StepCycles` / `StepPhysicsTick` call until the next pending peripheral IRQ or end of tick.
  * Deterministic stepping via `StepCycles(n uint64) error` and `StepPhysicsTick(dtSeconds float64) error`.
* **`MemoryBus` (`bus.go`):**
  * Flat `Flash []byte` and `SRAM []byte` slices with configurable base addresses.
  * Flat `MMIO []MMIORegion` slice (no Go maps on the hot path) routing 8/16/32-bit reads and writes to `Peripheral` implementations (`Name`, `Read`, `Write`, `Step`, `IRQPending`).
  * Unmapped MMIO accesses must return a deterministic trap/error instead of silently failing when strict mode is enabled in tests.
* **`VirtualPinBus` (`pinbus.go`):**
  * Flat, zero-allocation struct holding `GPIODir`, `GPIOOut`, `GPIOIn`, `LEDCDuty [6]float32`, `MCPWMDuty [6]float32`, `MCPWMFault bool`, `ADCVolts [7]float32`, `EncoderDelta [4]int32`, `CANOut/CANIn`, and `UARTTx []byte`.
* **ELF Loader (`elf.go`):**
  * Load 32-bit RISC-V ELF binaries using Go standard library `debug/elf` (zero external dependencies).
  * Copy `PT_LOAD` segments into `Flash` or `SRAM` by physical/virtual address, set initial `PC` to ELF entry point, and index `.symtab` symbols for stack/PC resolution.

### 2. Native Go Test Harness (`pkg/rv32vm/harness_test.go`)
* **Cycle-Bounded Runner (`RunUntil`):** Accepts a hard `maxCycles` limit and halts cleanly on `EBREAK`, `tohost` write, trap, or cycle timeout.
* **Ring-Buffer Instruction Trace:** Zero-allocation `[32]TraceEntry` ring buffer recording the last 32 `(PC, rawWord, rd, newVal)` entries; printed automatically on failure.
* **Live Register & Stack Dump (`DumpState()`):** Prints all 32 registers with RISC-V ABI names (`ra`, `sp`, `a0`–`a7`, `t0`–`t6`), the top 16 words of SRAM stack (`[sp+0x00]`–`[sp+0x3C]`), and resolved ELF function names (e.g., `PC=0x4080014c (main+0x28)`).
* **MMIO Transaction Log:** Records peripheral reads/writes with cycle timestamp, peripheral name, offset, value, and explicit `UNMAPPED <-- TRAP` markers.
* **ISA Compliance Runner:** Discovers and runs `rv32ui-p-*` ELF binaries from `testdata/isa/` using the `tohost` protocol (`1` = pass, `(case << 1) | 1` = fail).

### 3. Out of Scope (Deferred to Tickets 2–4)
* `RV32M`, `RV32C`, and `RV32A` extensions.
* `ESP32C3` / `ESP32C6` board profiles and motor peripherals (`LEDC`, `MCPWM`, `PCNT`, `TWAI`, `ADC`).
* Jolt Physics, LuaJIT FFI, and Dear ImGui bindings.

## Acceptance Criteria
1. `go test ./pkg/rv32vm/...` compiles and passes with zero external dependencies beyond the Go standard library.
2. All `rv32ui-p-*` compliance ELFs present in `testdata/isa/` pass within `maxCycles` (under 100ms total).
3. A minimal unit test writing to a mock `UART0` peripheral prints `"HELLO RV32\n"` to `VirtualPinBus.UARTTx` and halts cleanly on `EBREAK`.
4. An intentional fault test (invalid branch / unmapped MMIO write) triggers `DumpState()` and outputs the 32-entry ring trace, ABI registers, resolved ELF symbol name, top 16 stack words, and MMIO trap line.
5. `StepPhysicsTick` with identical inputs produces bit-identical register and SRAM states across repeated runs.

---

## Clarification Log

- **Slug:** `core-rv32-vm-and-harness`; ticket file is `tickets/0039-core-rv32-vm-and-harness.md` (renamed from `0039.md`).
- **Memory defaults (answered):** `FlashBase=0x80000000`, `SRAMBase=0x81000000`, both configurable. Flash and SRAM default to 1 MiB each. The test-oriented layout intentionally leaves ESP32-C3/C6 board maps to later tickets.
- **Cycle accounting (unanswered, recommended default):** one retired instruction is one cycle; `mcycle` counts consumed cycles including WFI fast-forward time. `StepPhysicsTick` converts `ClockHz * dtSeconds` with a fractional accumulator, steps peripherals first, then advances the core.
- **Trap behavior (unanswered, recommended default):** `HaltOnTrap` defaults to `true`; traps set `mepc`/`mcause`, set `Halted=true`, and return a typed `*TrapError`. With `HaltOnTrap=false` and a non-zero `MTVec`, synchronous traps vector to `PC=MTVec` and continue; `MRET` restores `PC=mepc`. Strict unmapped MMIO reads/writes are deterministic store/load access faults. `EBREAK` is a clean halt (no error); `ECALL` and illegal instructions trap.
- **Compliance fixtures (unanswered, recommended default):** this checkout has no `testdata/isa/rv32ui-p-*` ELFs, so the compliance test skips with an explicit message. It discovers any binaries added later and never downloads or generates them implicitly.
- **`VirtualPinBus.CANOut`/`CANIn` type:** replaced the placeholder `uint32` with shared `CANFrame` queues (`[2][]CANFrame`), one slot per TWAI controller.
- **Clock default:** `ClockHz=1_000_000` for deterministic unit tests; callers/board profiles override it.
- **Debug API:** `DumpState()` prints to stdout; `DumpState(w)` accepts a writer so the harness can capture the same output on failure.
- **Scope:** only `ExtI` executes. `ExtM`, `ExtA`, `ExtC` remain false; those encodings trap rather than silently mis-execute.

---

## Completion Summary

Implemented in `pkg/rv32vm/`:

- `core.go` — `CoreRV32VM` with 32 registers, hardwired `x0`, PC, halted state, clock, ISA flags, machine CSRs (`mstatus`, `mtvec`, `mepc`, `mcause`, `mie`, `mip`, `mcycle`/`mcycleh`), full RV32I integer decoding/execution, sign-extending loads, 8/16/32-bit stores, branches/jumps, `LUI`, `AUIPC`, `ECALL`, `EBREAK`, `FENCE`, `WFI`, CSR ops, `HaltOnTrap` trap vectoring, `MRET`, `StepCycles`, and `StepPhysicsTick`. WFI consumes the remaining current budget unless a peripheral IRQ is already pending.
- `bus.go` — flat flash/SRAM/MMIO router with configurable bases, 8/16/32-bit little-endian accesses, `Peripheral` interface, strict unmapped traps, and an `AccessHook` feed for the harness's MMIO log.
- `pinbus.go` — flat `VirtualPinBus` boundary with GPIO, LEDC/MCPWM duties/fault, ADC volts, encoder deltas, `CANFrame` TWAI queues (`CANOut`/`CANIn`), and `UARTTx`.
- `elf.go` — `debug/elf`-only ELF32 little-endian RISC-V loader; maps `PT_LOAD` segments by virtual/physical address, zeros BSS, sets entry PC, indexes `.symtab`, and locates `tohost`.
- `debug.go` — ABI register/stack/PC-symbol dump; `DumpState()` writes to stdout, `DumpState(w)` captures to a harness buffer.
- `harness_test.go` — cycle-bounded `runUntil`, fixed `[32]TraceEntry` ring, MMIO transaction dump with `UNMAPPED <-- TRAP`, fault diagnostics, mock UART → `VirtualPinBus.UARTTx`, deterministic physics-tick test, and optional `rv32ui-p-*` compliance discovery.
- `core_test.go`, `elf_test.go`, `pinbus_test.go` — arithmetic/immediate/load-store/branch/jump/CSR/trap/WFI, synthetic ELF loader, flat pin bus, ABI dump, UART, MMIO, tohost, timeout, and determinism coverage.
- `testdata/isa/README.md` — documents the compliance fixture drop point.

Verification:

```text
go test ./pkg/rv32vm -count=1
ok  github.com/SamSoupSauce/project-engine/pkg/rv32vm

go test ./... -count=1
ok  ... all existing packages including pkg/rv32vm

go build ./pkg/rv32vm ./cmd/demo
BUILD:0
```

The compliance test reports `SKIP: no rv32ui-p ELF binaries in testdata/isa; compliance runner is ready`; no binaries were present to execute. All other acceptance paths are covered by the package tests. The package imports only the Go standard library.


### Runtime follow-up addendum — trap vectoring and CAN frames

- Added `CoreRV32VM.HaltOnTrap` (default `true`). With `HaltOnTrap=false` and `MTVec != 0`, synchronous traps set `MEPC`/`MCAUSE`, update the machine-status interrupt bits, and jump to `MTVec` without setting `Halted`.
- Completed `MRET` restoration of `PC = MEPC` and the MIE/MPIE state transition. `TestHaltOnTrapFalseVectorsECALLAndMRETReturns` executes an `ECALL`, vectors to a handler, advances `mepc`, returns via `MRET`, and reaches a clean `EBREAK`.
- Replaced `VirtualPinBus.CANOut/CANIn` placeholders with shared `CANFrame` (`ID uint32`, `DLC uint8`, `Data [8]byte`) queues: `CANOut [2][]CANFrame` and `CANIn [2][]CANFrame`, one slot per TWAI controller. Updated the pinbus test to verify both queue slots and frame fields.

Verification after the follow-up:

```text
go test ./pkg/rv32vm -count=1
ok  github.com/SamSoupSauce/project-engine/pkg/rv32vm

go test ./... -count=1
ok  ... all existing packages including pkg/rv32vm

go build ./pkg/rv32vm ./cmd/demo
BUILD:0
```
