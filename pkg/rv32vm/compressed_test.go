package rv32vm

import "testing"

func TestRV32CArithmeticAndPCAdvance(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	writeHalfwords(bus.Flash, 0, []uint16{
		cAddi(1, 5), // c.addi x1, 5
		cAddi(2, 3), // c.addi x2, 3
		cAdd(1, 2),  // c.add x1, x2 => 8
		cSlli(1, 1), // c.slli x1, 1 => 16
		cLi(3, -1),  // c.li x3, -1
		cEbreak(),   // c.ebreak
	})
	if err := core.StepCycles(6); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[1] != 16 || core.Regs[3] != 0xffffffff {
		t.Fatalf("regs: x1=%d x3=0x%08x", core.Regs[1], core.Regs[3])
	}
	if core.PC != bus.FlashBase+12 || !core.Halted {
		t.Fatalf("PC=0x%08x halted=%v, want 0x%08x true", core.PC, core.Halted, bus.FlashBase+12)
	}
}

func TestRV32CJumpAndBranch(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	writeHalfwords(bus.Flash, 0, []uint16{
		cAddi(8, 0),  // c.addi x8, 0
		cBeqz(8, 6),  // c.beqz x8, +6 => base+6
		cAddi(1, 99), // skipped
		cJ(4),        // c.j +4 => base+8
		cAddi(2, 7),  // skipped
		cEbreak(),
	})
	if err := core.StepCycles(10); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[1] != 0 || core.Regs[2] != 7 || !core.Halted {
		t.Fatalf("branch/jump regs: x1=%d x2=%d halted=%v", core.Regs[1], core.Regs[2], core.Halted)
	}
}

func TestRV32C32BitInstructionAtHalfwordPC(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase + 2
	inst := encodeI(0x13, 1, 0, 0, 9)
	writeHalfwords(bus.Flash, 2, []uint16{uint16(inst), uint16(inst >> 16)})
	writeHalfwords(bus.Flash, 6, []uint16{cEbreak()})
	if err := core.StepCycles(2); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[1] != 9 || !core.Halted {
		t.Fatalf("x1=%d halted=%v", core.Regs[1], core.Halted)
	}
	if core.PC != bus.FlashBase+8 {
		t.Fatalf("PC = 0x%08x, want 0x%08x", core.PC, bus.FlashBase+8)
	}
}

func TestRV32CDisabledRejectsHalfwordPC(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 64)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase + 2
	err := core.StepCycles(1)
	if err == nil {
		t.Fatal("halfword-aligned PC did not trap with C disabled")
	}
	if core.Trap == nil || core.Trap.Cause != CauseInstructionAddressMisaligned {
		t.Fatalf("trap = %+v, want instruction address misaligned", core.Trap)
	}
}

func writeHalfwords(dst []byte, offset int, words []uint16) {
	for i, w := range words {
		dst[offset+i*2] = byte(w)
		dst[offset+i*2+1] = byte(w >> 8)
	}
}

func cAddi(rd int, imm int32) uint16 {
	u := uint16(imm) & 0x3f
	return 0x0001 | uint16(rd&0x1f)<<7 | (u&0x1f)<<2 | ((u>>5)&1)<<12
}

func cLi(rd int, imm int32) uint16 {
	u := uint16(imm) & 0x3f
	return 0x4001 | uint16(rd&0x1f)<<7 | (u&0x1f)<<2 | ((u>>5)&1)<<12
}

func cSlli(rd int, shamt int) uint16 {
	return 0x0002 | uint16(rd&0x1f)<<7 | uint16(shamt&0x1f)<<2
}

func cAdd(rd, rs2 int) uint16 {
	return 0x9002 | uint16(rd&0x1f)<<7 | uint16(rs2&0x1f)<<2
}

func cEbreak() uint16 { return 0x9002 }

func cJ(imm int32) uint16 {
	u := uint16(imm) & 0x1fff
	return 0xa001 |
		(u>>11&1)<<12 | (u>>4&1)<<11 | (u>>8&3)<<9 | (u>>10&1)<<8 |
		(u>>6&1)<<7 | (u>>7&1)<<6 | (u>>1&7)<<3 | (u>>5&1)<<2
}

func cBeqz(rs1p int, imm int32) uint16 {
	u := uint16(imm) & 0x1ff
	return 0xc001 | uint16(rs1p&7)<<7 |
		(u>>8&1)<<12 | (u>>3&3)<<10 | (u>>6&3)<<5 | (u>>1&3)<<3 | (u>>5&1)<<2
}

func TestRV32CJAndJAL(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	writeHalfwords(bus.Flash, 0, []uint16{
		cJ(4),        // jump to base+4
		cAddi(1, 99), // skipped
		cEbreak(),
	})
	if err := core.StepCycles(2); err != nil {
		t.Fatalf("C.J: %v", err)
	}
	if core.Regs[1] != 0 || !core.Halted {
		t.Fatalf("C.J x1=%d halted=%v", core.Regs[1], core.Halted)
	}

	bus2 := NewMemoryBus()
	bus2.Flash = make([]byte, 128)
	core2 := NewCoreRV32VM(bus2)
	core2.ISAFlags.ExtC = true
	core2.PC = bus2.FlashBase
	writeHalfwords(bus2.Flash, 0, []uint16{
		cJal(4),      // call base+4, link base+2
		cAddi(1, 99), // skipped
		cAddi(2, 7),
		cEbreak(),
	})
	if err := core2.StepCycles(3); err != nil {
		t.Fatalf("C.JAL: %v", err)
	}
	if core2.Regs[1] != bus2.FlashBase+2 || core2.Regs[2] != 7 || !core2.Halted {
		t.Fatalf("C.JAL link=%x x2=%d halted=%v", core2.Regs[1], core2.Regs[2], core2.Halted)
	}
}

func TestRV32CStackAndJumpRegister(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	bus.SRAM = make([]byte, 128)
	bus.SRAMBase = 0x81000000
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	core.Regs[2] = bus.SRAMBase + 0x20
	core.Regs[1] = 0x11223344
	writeHalfwords(bus.Flash, 0, []uint16{
		cSwsp(1, 8),
		cLwsp(3, 8),
		cEbreak(),
	})
	if err := core.StepCycles(3); err != nil {
		t.Fatalf("stack: %v", err)
	}
	if core.Regs[3] != 0x11223344 {
		t.Fatalf("C.LWSP = 0x%08x", core.Regs[3])
	}
	if got, _ := bus.Read32(bus.SRAMBase + 0x20 + 8); got != 0x11223344 {
		t.Fatalf("C.SWSP memory = 0x%08x", got)
	}

	bus2 := NewMemoryBus()
	bus2.Flash = make([]byte, 128)
	core2 := NewCoreRV32VM(bus2)
	core2.ISAFlags.ExtC = true
	core2.PC = bus2.FlashBase
	core2.Regs[5] = bus2.FlashBase + 4
	writeHalfwords(bus2.Flash, 0, []uint16{
		cJr(5),
		cAddi(1, 99),
		cEbreak(),
	})
	if err := core2.StepCycles(2); err != nil {
		t.Fatalf("C.JR: %v", err)
	}
	if core2.Regs[1] != 0 || !core2.Halted {
		t.Fatalf("C.JR x1=%d halted=%v", core2.Regs[1], core2.Halted)
	}
}

func cJal(imm int32) uint16 {
	u := uint16(imm) & 0x1fff
	return 0x2001 |
		(u>>11&1)<<12 | (u>>4&1)<<11 | (u>>8&3)<<9 | (u>>10&1)<<8 |
		(u>>6&1)<<7 | (u>>7&1)<<6 | (u>>1&7)<<3 | (u>>5&1)<<2
}

func cJr(rs1 int) uint16 {
	return 0x8002 | uint16(rs1&0x1f)<<7
}

func cSwsp(rs2 int, imm int32) uint16 {
	u := uint16(imm)
	return 0xc002 | uint16(rs2&0x1f)<<2 |
		(u>>2&0xf)<<9 | (u>>6&3)<<7
}

func cLwsp(rd int, imm int32) uint16 {
	u := uint16(imm)
	return 0x4002 | uint16(rd&0x1f)<<7 |
		(u>>5&1)<<12 | (u>>2&7)<<4 | (u>>6&3)<<2
}

func TestRV32CMiscRegistersAndJALR(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	core.Regs[8] = 1
	extern := uint32(0x55)
	core.Regs[10] = extern
	writeHalfwords(bus.Flash, 0, []uint16{
		0x0001,       // c.nop
		cMv(9, 10),   // x9 = x10
		cBnez(8, 4),  // branch over next instruction
		cAddi(9, 99), // skipped
		cEbreak(),
	})
	if err := core.StepCycles(5); err != nil {
		t.Fatalf("misc: %v", err)
	}
	if core.Regs[9] != extern || !core.Halted {
		t.Fatalf("C.MV/BNEZ x9=0x%x halted=%v", core.Regs[9], core.Halted)
	}

	target := bus.FlashBase + 4
	bus2 := NewMemoryBus()
	bus2.Flash = make([]byte, 128)
	core2 := NewCoreRV32VM(bus2)
	core2.ISAFlags.ExtC = true
	core2.PC = bus2.FlashBase
	core2.Regs[5] = target
	writeHalfwords(bus2.Flash, 0, []uint16{
		cJalr(5),
		cAddi(1, 99),
		cEbreak(),
	})
	if err := core2.StepCycles(2); err != nil {
		t.Fatalf("C.JALR: %v", err)
	}
	if core2.Regs[1] != bus2.FlashBase+2 || !core2.Halted {
		t.Fatalf("C.JALR link=0x%x halted=%v", core2.Regs[1], core2.Halted)
	}
}

func cMv(rd, rs2 int) uint16 {
	return 0x8002 | uint16(rd&0x1f)<<7 | uint16(rs2&0x1f)<<2
}

func cJalr(rs1 int) uint16 {
	return 0x9002 | uint16(rs1&0x1f)<<7
}

func cBnez(rs1p int, imm int32) uint16 {
	u := uint16(imm) & 0x1ff
	return 0xe001 | uint16(rs1p&7)<<7 |
		(u>>8&1)<<12 | (u>>3&3)<<10 | (u>>6&3)<<5 | (u>>1&3)<<3 | (u>>5&1)<<2
}
