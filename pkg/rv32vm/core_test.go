package rv32vm

import (
	"strings"
	"testing"
)

func TestCoreExecutesAddiAndEbreak(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 32)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase

	program := []uint32{
		encodeI(0x13, 1, 0, 0, 5), // addi x1, x0, 5
		encodeI(0x13, 2, 1, 0, 7), // addi x2, x1, 7
		encodeI(0x73, 0, 0, 0, 1), // ebreak
	}
	writeWords(bus.Flash, 0, program)

	if err := core.StepCycles(3); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if got, want := core.Regs[1], uint32(5); got != want {
		t.Errorf("x1 = %d, want %d", got, want)
	}
	if got, want := core.Regs[2], uint32(12); got != want {
		t.Errorf("x2 = %d, want %d", got, want)
	}
	if !core.Halted {
		t.Fatal("core should halt after EBREAK")
	}
}

func TestCoreRV32IArithmetic(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeI(0x13, 1, 0, 0, 5),       // addi x1, x0, 5
		encodeI(0x13, 2, 0, 0, -3),      // addi x2, x0, -3
		encodeR(0x33, 3, 1, 2, 0, 0x00), // add x3, x1, x2
		encodeR(0x33, 4, 1, 2, 0, 0x20), // sub x4, x1, x2
		encodeR(0x33, 5, 1, 2, 2, 0x00), // slt x5, x1, x2
		encodeR(0x33, 6, 1, 2, 3, 0x00), // sltu x6, x1, x2
		encodeR(0x33, 7, 1, 2, 4, 0x00), // xor x7, x1, x2
		encodeR(0x33, 8, 1, 2, 6, 0x00), // or x8, x1, x2
		encodeR(0x33, 9, 1, 2, 7, 0x00), // and x9, x1, x2
		encodeI(0x13, 10, 1, 1, 5),      // slli x10, x1, 5
		encodeI(0x13, 11, 2, 5, 0x41c),  // srai x11, x2, 28
		encodeI(0x13, 12, 1, 0, -1),     // addi x12, x1, -1
		encodeI(0x73, 0, 0, 0, 1),       // ebreak
	}, 13)

	want := map[int]uint32{
		1:  5,
		2:  0xfffffffd,
		3:  2,
		4:  8,
		5:  0,
		6:  1,
		7:  0xfffffff8,
		8:  0xfffffffd,
		9:  5,
		10: 160,
		11: 0xffffffff,
		12: 4,
	}
	for reg, value := range want {
		if core.Regs[reg] != value {
			t.Errorf("x%d = 0x%08x, want 0x%08x", reg, core.Regs[reg], value)
		}
	}
}

func TestCoreLoadsAndStores(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeU(0x37, 1, 0x81000000),  // lui x1, 0x81000 (SRAM base)
		encodeU(0x37, 2, 0xdeadb000),  // lui x2, 0xdeadb
		encodeI(0x13, 2, 2, 0, 0xeef), // addi x2, x2, 0xeef => 0xdeadbeef
		encodeS(0x23, 2, 1, 2, 0),     // sw x2, 0(x1)
		encodeI(0x03, 3, 1, 4, 0),     // lbu x3, 0(x1)
		encodeI(0x03, 4, 1, 0, 0),     // lb x4, 0(x1)
		encodeI(0x03, 5, 1, 5, 0),     // lhu x5, 0(x1)
		encodeI(0x03, 6, 1, 1, 0),     // lh x6, 0(x1)
		encodeI(0x03, 7, 1, 2, 0),     // lw x7, 0(x1)
		encodeI(0x73, 0, 0, 0, 1),     // ebreak
	}, 10)

	want := map[int]uint32{3: 0xef, 4: 0xffffffef, 5: 0xaeef, 6: 0xffffaeef, 7: 0xdeadaeef}
	for reg, value := range want {
		if core.Regs[reg] != value {
			t.Errorf("x%d = 0x%08x, want 0x%08x", reg, core.Regs[reg], value)
		}
	}
}

func TestCoreBranchesAndJumps(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeI(0x13, 1, 0, 0, 1),  // addi x1, x0, 1
		encodeI(0x13, 2, 0, 0, 1),  // addi x2, x0, 1
		encodeB(0x63, 1, 2, 0, 8),  // beq x1, x2, +8
		encodeI(0x13, 3, 0, 0, 99), // skipped
		encodeI(0x13, 4, 0, 0, 7),  // addi x4, x0, 7
		encodeJ(0x6f, 5, 8),        // jal x5, +8
		encodeI(0x13, 6, 0, 0, 99), // skipped
		encodeI(0x13, 7, 0, 0, 3),  // addi x7, x0, 3
		encodeI(0x73, 0, 0, 0, 1),  // ebreak
	}, 10)

	if core.Regs[3] != 0 || core.Regs[6] != 0 {
		t.Fatalf("branch/jump landed on skipped instructions: x3=%d x6=%d", core.Regs[3], core.Regs[6])
	}
	if core.Regs[4] != 7 || core.Regs[7] != 3 {
		t.Fatalf("branch/jump targets wrong: x4=%d x7=%d", core.Regs[4], core.Regs[7])
	}
	if core.Regs[5] != 0x80000018 {
		t.Fatalf("jal link x5 = 0x%08x, want 0x80000018", core.Regs[5])
	}
}

func TestCoreWFISkipsRemainingBudget(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 64)
	writeWords(bus.Flash, 0, []uint32{
		encodeI(0x73, 0, 0, 0, 0x105), // wfi
		encodeI(0x13, 1, 0, 0, 9),     // addi x1, x0, 9
		encodeI(0x73, 0, 0, 0, 1),     // ebreak
	})
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	if err := core.StepCycles(10); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[1] != 0 {
		t.Fatalf("instruction after WFI executed; x1=%d", core.Regs[1])
	}
	if core.PC != bus.FlashBase+4 {
		t.Fatalf("PC after WFI = 0x%08x, want 0x%08x", core.PC, bus.FlashBase+4)
	}
	if core.MCycle != 10 {
		t.Fatalf("mcycle = %d, want 10 consumed cycles", core.MCycle)
	}
}

func TestCoreUnmappedStoreTraps(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 64)
	core := runProgramExpectError(t, bus, []uint32{
		encodeI(0x13, 1, 0, 0, 7),
		encodeS(0x23, 1, 0, 2, 0x100), // strict unmapped write
	})
	if core.Trap == nil || core.Trap.Cause != CauseStoreAccessFault {
		t.Fatalf("trap = %+v, want store access fault", core.Trap)
	}
	if !core.Halted || core.MEPC != bus.FlashBase+4 {
		t.Fatalf("halted=%v mepc=0x%08x", core.Halted, core.MEPC)
	}
}

func TestMemoryBusStrictAndMMIO(t *testing.T) {
	bus := NewMemoryBus()
	uart := &testUART{}
	bus.MMIO = []MMIORegion{{Base: 0x40000000, Size: 16, Device: uart}}
	if err := bus.Write8(0x40000000, 'A'); err != nil {
		t.Fatalf("UART write: %v", err)
	}
	if got := string(uart.Tx); got != "A" {
		t.Fatalf("UART tx = %q, want A", got)
	}
	if _, err := bus.Read32(0x50000000); err == nil {
		t.Fatal("strict unmapped read succeeded")
	}
}

func TestCoreDumpStateIncludesABIStackAndSymbol(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeI(0x13, 2, 0, 0, 0x20), // sp = 0x20
		encodeI(0x13, 1, 0, 0, 7),
		encodeI(0x73, 0, 0, 0, 1),
	}, 3)
	core.Symbols = []ELFSymbol{{Name: "main", Addr: bus.FlashBase, Size: 16}}
	var out strings.Builder
	core.DumpState(&out)
	for _, want := range []string{"ra", "sp", "a0", "PC=", "main+", "[sp+0x00]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("DumpState missing %q:\n%s", want, out.String())
		}
	}
}

func runProgram(t *testing.T, bus *MemoryBus, words []uint32, cycles uint64) *CoreRV32VM {
	t.Helper()
	writeWords(bus.Flash, 0, words)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	if err := core.StepCycles(cycles); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	return core
}

func runProgramExpectError(t *testing.T, bus *MemoryBus, words []uint32) *CoreRV32VM {
	t.Helper()
	writeWords(bus.Flash, 0, words)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	if err := core.StepCycles(uint64(len(words))); err == nil {
		t.Fatal("StepCycles succeeded, want trap")
	}
	return core
}

func encodeI(opcode, rd, rs1, funct3 int, imm int32) uint32 {
	return uint32(opcode&0x7f) |
		uint32(rd&0x1f)<<7 |
		uint32(funct3&0x7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(imm&0xfff)<<20
}

func encodeR(opcode, rd, rs1, rs2, funct3, funct7 int) uint32 {
	return uint32(opcode&0x7f) |
		uint32(rd&0x1f)<<7 |
		uint32(funct3&0x7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		uint32(funct7&0x7f)<<25
}

func encodeS(opcode, rs2, rs1, funct3 int, imm int32) uint32 {
	u := uint32(imm) & 0xfff
	return uint32(opcode&0x7f) |
		uint32(u&0x1f)<<7 |
		uint32(funct3&0x7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		uint32((u>>5)&0x7f)<<25
}

func encodeB(opcode, rs1, rs2, funct3 int, imm int32) uint32 {
	u := uint32(imm) & 0x1fff
	return uint32(opcode&0x7f) |
		uint32((u>>11)&1)<<7 |
		uint32((u>>1)&0xf)<<8 |
		uint32(funct3&0x7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		uint32((u>>5)&0x3f)<<25 |
		uint32((u>>12)&1)<<31
}

func encodeU(opcode, rd int, imm uint32) uint32 {
	return uint32(opcode&0x7f) | uint32(rd&0x1f)<<7 | (imm & 0xfffff000)
}

func encodeJ(opcode, rd int, imm int32) uint32 {
	u := uint32(imm) & 0x1fffff
	return uint32(opcode&0x7f) |
		uint32(rd&0x1f)<<7 |
		uint32((u>>12)&0xff)<<12 |
		uint32((u>>11)&1)<<20 |
		uint32((u>>1)&0x3ff)<<21 |
		uint32((u>>20)&1)<<31
}

func writeWords(dst []byte, offset int, words []uint32) {
	for i, w := range words {
		dst[offset+i*4] = byte(w)
		dst[offset+i*4+1] = byte(w >> 8)
		dst[offset+i*4+2] = byte(w >> 16)
		dst[offset+i*4+3] = byte(w >> 24)
	}
}

type testUART struct {
	Tx   []byte
	Pins *VirtualPinBus
}

func (u *testUART) Name() string { return "UART0" }
func (u *testUART) Read(offset uint32, size int) (uint32, error) {
	return 0, nil
}
func (u *testUART) Write(offset uint32, size int, value uint32) error {
	u.Tx = append(u.Tx, byte(value))
	if u.Pins != nil {
		u.Pins.UARTTx = append(u.Pins.UARTTx, byte(value))
	}
	return nil
}
func (u *testUART) Step(dtSeconds float64) {}
func (u *testUART) IRQPending() bool       { return false }

func TestCoreImmediateOpsAndCSRs(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeI(0x13, 1, 0, 0, 3),           // addi x1, x0, 3
		encodeI(0x13, 2, 1, 2, 4),           // slti x2, x1, 4
		encodeI(0x13, 3, 1, 3, 2),           // sltiu x3, x1, 2
		encodeI(0x13, 4, 1, 4, 5),           // xori x4, x1, 5
		encodeI(0x13, 5, 1, 6, 8),           // ori x5, x1, 8
		encodeI(0x13, 6, 1, 7, 1),           // andi x6, x1, 1
		encodeI(0x13, 7, 1, 1, 4),           // slli x7, x1, 4
		encodeI(0x13, 8, 1, 5, 1),           // srli x8, x1, 1
		encodeCSR(0x73, 9, 0, 5, 0x300, 8),  // csrrwi x9, mstatus, 8
		encodeCSR(0x73, 10, 0, 2, 0x300, 0), // csrrs x10, mstatus, x0
		encodeCSR(0x73, 11, 0, 3, 0x300, 8), // csrrci x11, mstatus, 8
		encodeI(0x73, 0, 0, 0, 1),           // ebreak
	}, 13)
	want := map[int]uint32{2: 1, 3: 0, 4: 6, 5: 11, 6: 1, 7: 48, 8: 1, 9: 0, 10: 8, 11: 8}
	for reg, value := range want {
		if core.Regs[reg] != value {
			t.Errorf("x%d = 0x%08x, want 0x%08x", reg, core.Regs[reg], value)
		}
	}
	if core.MStatus != 8 {
		t.Errorf("mstatus = 0x%x, want 8", core.MStatus)
	}
}

func TestCoreJALRAndMisalignedLoadTrap(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := runProgram(t, bus, []uint32{
		encodeU(0x17, 1, 0),        // auipc x1, 0
		encodeI(0x13, 1, 1, 0, 16), // addi x1, x1, 16
		encodeI(0x67, 2, 1, 0, 0),  // jalr x2, x1, 0
		encodeI(0x13, 3, 0, 0, 99), // skipped
		encodeI(0x13, 4, 0, 0, 5),  // reached
		encodeI(0x73, 0, 0, 0, 1),  // ebreak
	}, 7)
	if core.Regs[2] != bus.FlashBase+12 || core.Regs[3] != 0 || core.Regs[4] != 5 {
		t.Fatalf("jalr: x2=%d x3=%d x4=%d", core.Regs[2], core.Regs[3], core.Regs[4])
	}

	bus = NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core = runProgramExpectError(t, bus, []uint32{
		encodeU(0x37, 1, 0x81000000),
		encodeI(0x13, 1, 1, 0, 1),
		encodeI(0x03, 2, 1, 2, 0), // lw at unaligned address
	})
	if core.Trap == nil || core.Trap.Cause != CauseLoadAddressMisaligned {
		t.Fatalf("trap = %+v, want load address misaligned", core.Trap)
	}
}

func encodeCSR(opcode, rd, rs1, funct3 int, csr uint32, zimm uint32) uint32 {
	src := uint32(rs1 & 0x1f)
	if funct3 >= 5 {
		src = zimm & 0x1f
	}
	return uint32(opcode&0x7f) |
		uint32(rd&0x1f)<<7 |
		uint32(funct3&0x7)<<12 |
		src<<15 |
		(csr&0xfff)<<20
}

func TestHaltOnTrapFalseVectorsECALLAndMRETReturns(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	writeWords(bus.Flash, 0, []uint32{
		0x00000073,                // ecall
		encodeI(0x13, 1, 0, 0, 7), // addi x1, x0, 7 (returned-to instruction)
		encodeI(0x73, 0, 0, 0, 1), // ebreak
	})
	writeWords(bus.Flash, 0x20, []uint32{
		encodeCSR(0x73, 5, 0, 2, 0x341, 0), // csrrs t0, mepc, x0
		encodeI(0x13, 5, 5, 0, 4),          // addi t0, t0, 4
		encodeCSR(0x73, 0, 5, 1, 0x341, 0), // csrrw x0, mepc, t0
		0x30200073,                         // mret
	})
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	core.HaltOnTrap = false
	core.MTVec = bus.FlashBase + 0x20
	if err := core.StepCycles(12); err != nil {
		t.Fatalf("vectored ECALL returned an error: %v", err)
	}
	if !core.Halted {
		t.Fatal("handler did not reach EBREAK")
	}
	if core.Regs[1] != 7 {
		t.Fatalf("MRET did not resume after ECALL: x1=%d PC=0x%08x", core.Regs[1], core.PC)
	}
	if core.MEPC != bus.FlashBase+4 || core.MCause != CauseECALLFromMMode {
		t.Fatalf("mepc=0x%08x mcause=%d, want mepc=0x%08x mcause=%d", core.MEPC, core.MCause, bus.FlashBase+4, CauseECALLFromMMode)
	}
}

func TestRV32MInstructions(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	core := runProgramWithISA(t, bus, ISAFlags{ExtI: true, ExtM: true}, []uint32{
		encodeI(0x13, 1, 0, 0, 6),      // x1 = 6
		encodeI(0x13, 2, 0, 0, 7),      // x2 = 7
		encodeR(0x33, 3, 1, 2, 0, 1),   // mul x3 = 42
		encodeI(0x13, 4, 0, 0, -7),     // x4 = -7
		encodeI(0x13, 5, 0, 0, 2),      // x5 = 2
		encodeR(0x33, 6, 4, 5, 4, 1),   // div x6 = -3
		encodeR(0x33, 7, 4, 5, 5, 1),   // divu x7 = 0x7ffffffc
		encodeR(0x33, 8, 4, 5, 6, 1),   // rem x8 = -1
		encodeR(0x33, 9, 4, 5, 7, 1),   // remu x9 = 1
		encodeI(0x13, 10, 0, 0, -1),    // x10 = -1
		encodeR(0x33, 11, 10, 5, 0, 1), // mul x11 = -2
		encodeR(0x33, 12, 10, 5, 1, 1), // mulh x12 = -1
		encodeR(0x33, 13, 10, 5, 2, 1), // mulhsu x13 = -1
		encodeR(0x33, 14, 10, 5, 3, 1), // mulhu x14 = 1
		encodeI(0x73, 0, 0, 0, 1),      // ebreak
	}, 20)
	want := map[int]uint32{
		3: 42, 6: 0xfffffffd, 7: 0x7ffffffc, 8: 0xffffffff, 9: 1,
		11: 0xfffffffe, 12: 0xffffffff, 13: 0xffffffff, 14: 1,
	}
	for reg, value := range want {
		if core.Regs[reg] != value {
			t.Errorf("x%d = 0x%08x, want 0x%08x", reg, core.Regs[reg], value)
		}
	}
}

func TestRV32MDivisionEdgeCases(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	core := runProgramWithISA(t, bus, ISAFlags{ExtI: true, ExtM: true}, []uint32{
		encodeI(0x13, 1, 0, 0, -7),
		encodeI(0x13, 2, 0, 0, 0),
		encodeR(0x33, 3, 1, 2, 4, 1), // div by zero -> -1
		encodeR(0x33, 4, 1, 2, 5, 1), // divu by zero -> -1
		encodeR(0x33, 5, 1, 2, 6, 1), // rem by zero -> -7
		encodeR(0x33, 6, 1, 2, 7, 1), // remu by zero -> 0xfffffff9
		encodeU(0x37, 7, 0x80000000), // INT32_MIN
		encodeI(0x13, 8, 0, 0, -1),
		encodeR(0x33, 9, 7, 8, 4, 1),  // overflow div
		encodeR(0x33, 10, 7, 8, 6, 1), // overflow rem
		encodeI(0x73, 0, 0, 0, 1),
	}, 11)
	want := map[int]uint32{3: 0xffffffff, 4: 0xffffffff, 5: 0xfffffff9, 6: 0xfffffff9, 9: 0x80000000, 10: 0}
	for reg, value := range want {
		if core.Regs[reg] != value {
			t.Errorf("x%d = 0x%08x, want 0x%08x", reg, core.Regs[reg], value)
		}
	}
}

func TestRV32MDisabledTraps(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 64)
	core := runProgramExpectError(t, bus, []uint32{
		encodeI(0x13, 1, 0, 0, 2),
		encodeI(0x13, 2, 0, 0, 3),
		encodeR(0x33, 3, 1, 2, 0, 1), // mul with M disabled
	})
	if core.Trap == nil || core.Trap.Cause != CauseIllegalInstruction {
		t.Fatalf("trap = %+v, want illegal instruction", core.Trap)
	}
}

func runProgramWithISA(t *testing.T, bus *MemoryBus, flags ISAFlags, words []uint32, cycles uint64) *CoreRV32VM {
	t.Helper()
	writeWords(bus.Flash, 0, words)
	core := NewCoreRV32VM(bus)
	core.ISAFlags = flags
	core.PC = bus.FlashBase
	if err := core.StepCycles(cycles); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	return core
}

func TestHaltOnTrapFalseVectorsFetchFault(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	writeWords(bus.Flash, 0x20, []uint32{0x00100073})
	core := NewCoreRV32VM(bus)
	core.HaltOnTrap = false
	core.MTVec = bus.FlashBase + 0x20
	core.PC = bus.FlashBase + 2
	if err := core.StepCycles(1); err != nil {
		t.Fatalf("fetch trap should vector without error: %v", err)
	}
	if core.PC != core.MTVec || core.MEPC != bus.FlashBase+2 || core.MCause != CauseInstructionAddressMisaligned {
		t.Fatalf("PC=0x%08x MEPC=0x%08x MCause=%d", core.PC, core.MEPC, core.MCause)
	}
}
