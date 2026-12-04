package rv32vm

import "testing"

func TestRV32CStackRelativeAndSP(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	bus.SRAM = make([]byte, 128)
	bus.SRAMBase = 0x81000000
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	core.Regs[2] = bus.SRAMBase + 0x40
	core.Regs[9] = 0x11223344
	writeHalfwords(bus.Flash, 0, []uint16{
		cAddi4spn(0, 16), // x8 = sp + 16
		cSw(1, 0, 0),     // sw x9, 0(x8)
		cLw(2, 0, 0),     // lw x10, 0(x8)
		cAddi16sp(-16),   // sp -= 16
		cEbreak(),
	})
	if err := core.StepCycles(5); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[8] != bus.SRAMBase+0x50 {
		t.Fatalf("C.ADDI4SPN x8 = 0x%08x", core.Regs[8])
	}
	if core.Regs[10] != 0x11223344 {
		t.Fatalf("C.LW x10 = 0x%08x", core.Regs[10])
	}
	if core.Regs[2] != bus.SRAMBase+0x30 {
		t.Fatalf("C.ADDI16SP sp = 0x%08x", core.Regs[2])
	}
}

func TestRV32CShiftALUAndLUI(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 128)
	core := NewCoreRV32VM(bus)
	core.ISAFlags.ExtC = true
	core.PC = bus.FlashBase
	core.Regs[9] = 0x12345678
	writeHalfwords(bus.Flash, 0, []uint16{
		cLui(8, 0x10000),
		cSrli(0, 4),
		cSrai(0, 4),
		cAndi(0, -1),
		cEbreak(),
	})
	if err := core.StepCycles(5); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[8] != 0x00000100 {
		t.Fatalf("C.LUI/shift result = 0x%08x", core.Regs[8])
	}

	bus2 := NewMemoryBus()
	bus2.Flash = make([]byte, 128)
	core2 := NewCoreRV32VM(bus2)
	core2.ISAFlags.ExtC = true
	core2.PC = bus2.FlashBase
	core2.Regs[8] = 0x30
	core2.Regs[9] = 0x12
	core2.Regs[11] = 0x30
	writeHalfwords(bus2.Flash, 0, []uint16{
		cOp(0, 1, 0), // sub x8, x9
		cOp(1, 0, 1), // xor x9, x8
		cOp(2, 0, 2), // or x10, x8
		cOp(3, 0, 3), // and x11, x8
		cEbreak(),
	})
	if err := core2.StepCycles(5); err != nil {
		t.Fatalf("StepCycles ALU: %v", err)
	}
	if core2.Regs[8] != 0x1e || core2.Regs[9] != 0x0c ||
		core2.Regs[10] != 0x1e || core2.Regs[11] != 0x10 {
		t.Fatalf("C ALU regs: x8=%x x9=%x x10=%x x11=%x",
			core2.Regs[8], core2.Regs[9], core2.Regs[10], core2.Regs[11])
	}
}

func cAddi4spn(rdp int, imm int32) uint16 {
	u := uint16(imm)
	return uint16(rdp&7)<<2 |
		(u>>4&3)<<11 | (u>>6&0xf)<<7 | (u>>2&1)<<6 | (u>>3&1)<<5
}

func cLw(rdp, rs1p int, imm int32) uint16 {
	u := uint16(imm)
	return 0x4000 | uint16(rdp&7)<<2 | uint16(rs1p&7)<<7 |
		(u>>3&7)<<10 | (u>>2&1)<<6 | (u>>6&1)<<5
}

func cSw(rs2p, rs1p int, imm int32) uint16 {
	u := uint16(imm)
	return 0xc000 | uint16(rs2p&7)<<2 | uint16(rs1p&7)<<7 |
		(u>>3&7)<<10 | (u>>2&1)<<6 | (u>>6&1)<<5
}

func cAddi16sp(imm int32) uint16 {
	u := uint16(imm)
	return 0x6101 |
		(u>>9&1)<<12 | (u>>4&1)<<6 | (u>>6&1)<<5 | (u>>7&3)<<3 | (u>>5&1)<<2
}

func cLui(rd int, imm int32) uint16 {
	u := uint16(uint32(imm)>>12) & 0x3f
	return 0x6001 | uint16(rd&0x1f)<<7 | (u>>5)<<12 | (u&0x1f)<<2
}

func cSrli(rdp int, shamt int) uint16 {
	return 0x8001 | uint16(rdp&7)<<7 | uint16(shamt&0x1f)<<2
}

func cSrai(rdp int, shamt int) uint16 {
	return 0x8401 | uint16(rdp&7)<<7 | uint16(shamt&0x1f)<<2
}

func cAndi(rdp int, imm int32) uint16 {
	u := uint16(imm) & 0x3f
	return 0x8801 | uint16(rdp&7)<<7 | (u&0x1f)<<2 | ((u>>5)&1)<<12
}

func cOp(rdp, rs2p, funct int) uint16 {
	return 0x8c01 | uint16(rdp&7)<<7 | uint16(rs2p&7)<<2 | uint16(funct&3)<<5
}
