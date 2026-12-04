package rv32vm

import "fmt"

// decompressRV32C expands a 16-bit compressed instruction into its canonical
// 32-bit RV32I form. The caller advances PC by 2 bytes; branch/jump targets are
// still interpreted by the normal core execution path.
func decompressRV32C(raw uint16) (uint32, error) {
	inst := uint32(raw)
	switch inst & 3 {
	case 0:
		return decompressQ0(inst)
	case 1:
		return decompressQ1(inst)
	case 2:
		return decompressQ2(inst)
	default:
		return 0, fmt.Errorf("compressed word has 32-bit marker")
	}
}

func decompressQ0(inst uint32) (uint32, error) {
	funct3 := (inst >> 13) & 7
	rdp := int((inst>>2)&7) + 8
	rs1p := int((inst>>7)&7) + 8
	switch funct3 {
	case 0: // C.ADDI4SPN
		nz := ((inst>>11)&3)<<4 | ((inst>>7)&0xf)<<6 | ((inst>>6)&1)<<2 | ((inst>>5)&1)<<3
		if nz == 0 {
			return 0, fmt.Errorf("reserved C.ADDI4SPN zero immediate")
		}
		return encI(0x13, rdp, 2, 0, nz), nil
	case 2: // C.LW
		imm := ((inst>>10)&7)<<3 | ((inst>>6)&1)<<2 | ((inst>>5)&1)<<6
		return encI(0x03, rdp, rs1p, 2, imm), nil
	case 6: // C.SW
		imm := ((inst>>10)&7)<<3 | ((inst>>6)&1)<<2 | ((inst>>5)&1)<<6
		return encS(0x23, int((inst>>2)&7)+8, rs1p, 2, imm), nil
	default:
		return 0, fmt.Errorf("reserved C.Q0 funct3 %d", funct3)
	}
}

func decompressQ1(inst uint32) (uint32, error) {
	funct3 := (inst >> 13) & 7
	rd := int((inst >> 7) & 0x1f)
	switch funct3 {
	case 0: // C.NOP / C.ADDI
		imm := signExtend(((inst>>12)&1)<<5|((inst>>2)&0x1f), 6)
		return encI(0x13, rd, rd, 0, imm), nil
	case 1: // C.JAL (RV32)
		return encJ(0x6f, 1, cJImm(inst)), nil
	case 2: // C.LI
		imm := signExtend(((inst>>12)&1)<<5|((inst>>2)&0x1f), 6)
		return encI(0x13, rd, 0, 0, imm), nil
	case 3:
		if rd == 2 { // C.ADDI16SP
			imm := signExtend(((inst>>12)&1)<<9|
				((inst>>3)&3)<<7|
				((inst>>5)&1)<<6|
				((inst>>2)&1)<<5|
				((inst>>6)&1)<<4, 10)
			if imm == 0 {
				return 0, fmt.Errorf("reserved C.ADDI16SP zero immediate")
			}
			return encI(0x13, 2, 2, 0, imm), nil
		}
		if rd == 0 {
			return 0, fmt.Errorf("reserved C.LUI rd=0")
		}
		imm := signExtend(((inst>>12)&1)<<17|((inst>>2)&0x1f)<<12, 18)
		if imm == 0 {
			return 0, fmt.Errorf("reserved C.LUI zero immediate")
		}
		return encU(0x37, rd, imm), nil
	case 4:
		rdp := int((inst>>7)&7) + 8
		funct2 := (inst >> 10) & 3
		switch funct2 {
		case 0: // C.SRLI
			if inst&(1<<12) != 0 {
				return 0, fmt.Errorf("reserved C.SRLI shamt[5]")
			}
			shamt := (inst >> 2) & 0x1f
			return encI(0x13, rdp, rdp, 5, shamt), nil
		case 1: // C.SRAI
			if inst&(1<<12) != 0 {
				return 0, fmt.Errorf("reserved C.SRAI shamt[5]")
			}
			shamt := (inst >> 2) & 0x1f
			return encI(0x13, rdp, rdp, 5, 0x400|shamt), nil
		case 2: // C.ANDI
			imm := signExtend(((inst>>12)&1)<<5|((inst>>2)&0x1f), 6)
			return encI(0x13, rdp, rdp, 7, imm), nil
		default: // C.SUB/C.XOR/C.OR/C.AND
			rs2p := int((inst>>2)&7) + 8
			switch (inst >> 5) & 3 {
			case 0:
				return encR(0x33, rdp, rdp, rs2p, 0, 0x20), nil
			case 1:
				return encR(0x33, rdp, rdp, rs2p, 4, 0), nil
			case 2:
				return encR(0x33, rdp, rdp, rs2p, 6, 0), nil
			default:
				return encR(0x33, rdp, rdp, rs2p, 7, 0), nil
			}
		}
	case 5: // C.J
		return encJ(0x6f, 0, cJImm(inst)), nil
	case 6, 7: // C.BEQZ / C.BNEZ
		rs1p := int((inst>>7)&7) + 8
		funct := uint32(0)
		if funct3 == 7 {
			funct = 1
		}
		return encB(0x63, rs1p, 0, funct, cBImm(inst)), nil
	default:
		return 0, fmt.Errorf("reserved C.Q1 funct3 %d", funct3)
	}
}

func decompressQ2(inst uint32) (uint32, error) {
	funct3 := (inst >> 13) & 7
	rd := int((inst >> 7) & 0x1f)
	rs2 := int((inst >> 2) & 0x1f)
	switch funct3 {
	case 0: // C.SLLI
		if inst&(1<<12) != 0 {
			return 0, fmt.Errorf("reserved C.SLLI shamt[5]")
		}
		shamt := (inst >> 2) & 0x1f
		return encI(0x13, rd, rd, 1, shamt), nil
	case 1: // C.FLDSP (not RV32C)
		return 0, fmt.Errorf("C.FLDSP is not an RV32C instruction")
	case 2: // C.LWSP
		if rd == 0 {
			return 0, fmt.Errorf("reserved C.LWSP rd=0")
		}
		imm := ((inst>>12)&1)<<5 | ((inst>>4)&7)<<2 | ((inst>>2)&3)<<6
		return encI(0x03, rd, 2, 2, imm), nil
	case 3: // C.FLWSP
		return 0, fmt.Errorf("C.FLWSP is not an RV32C instruction")
	case 4:
		bit12 := (inst >> 12) & 1
		rs1 := int((inst >> 7) & 0x1f)
		if bit12 == 0 {
			if rs2 == 0 {
				if rs1 == 0 {
					return 0, fmt.Errorf("reserved C.JR x0")
				}
				return encI(0x67, 0, rs1, 0, 0), nil
			}
			return encR(0x33, rs1, 0, rs2, 0, 0), nil // C.MV
		}
		if rs1 == 0 && rs2 == 0 {
			return 0x00100073, nil // C.EBREAK
		}
		if rs2 == 0 {
			if rs1 == 0 {
				return 0, fmt.Errorf("reserved C.JALR x0")
			}
			return encI(0x67, 1, rs1, 0, 0), nil
		}
		return encR(0x33, rs1, rs1, rs2, 0, 0), nil // C.ADD
	case 5: // C.FSDSP
		return 0, fmt.Errorf("C.FSDSP is not an RV32C instruction")
	case 6: // C.SWSP
		imm := ((inst>>9)&0xf)<<2 | ((inst>>7)&3)<<6
		return encS(0x23, rs2, 2, 2, imm), nil
	default:
		return 0, fmt.Errorf("C.FSWSP is not an RV32C instruction")
	}
}

func cJImm(inst uint32) uint32 {
	imm := ((inst>>12)&1)<<11 |
		((inst>>11)&1)<<4 |
		((inst>>9)&3)<<8 |
		((inst>>8)&1)<<10 |
		((inst>>7)&1)<<6 |
		((inst>>6)&1)<<7 |
		((inst>>3)&7)<<1 |
		((inst>>2)&1)<<5
	return signExtend(imm, 12)
}

func cBImm(inst uint32) uint32 {
	imm := ((inst>>12)&1)<<8 |
		((inst>>10)&3)<<3 |
		((inst>>5)&3)<<6 |
		((inst>>3)&3)<<1 |
		((inst>>2)&1)<<5
	return signExtend(imm, 9)
}

func encI(opcode uint32, rd, rs1, funct3 int, imm uint32) uint32 {
	return opcode&0x7f |
		uint32(rd&0x1f)<<7 |
		uint32(funct3&7)<<12 |
		uint32(rs1&0x1f)<<15 |
		(imm&0xfff)<<20
}

func encR(opcode uint32, rd, rs1, rs2, funct3 int, funct7 uint32) uint32 {
	return opcode&0x7f |
		uint32(rd&0x1f)<<7 |
		uint32(funct3&7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		(funct7&0x7f)<<25
}

func encS(opcode uint32, rs2, rs1, funct3 int, imm uint32) uint32 {
	return opcode&0x7f |
		(imm&0x1f)<<7 |
		uint32(funct3&7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		((imm>>5)&0x7f)<<25
}

func encB(opcode uint32, rs1, rs2 int, funct3 uint32, imm uint32) uint32 {
	return opcode&0x7f |
		((imm>>11)&1)<<7 |
		((imm>>1)&0xf)<<8 |
		(funct3&7)<<12 |
		uint32(rs1&0x1f)<<15 |
		uint32(rs2&0x1f)<<20 |
		((imm>>5)&0x3f)<<25 |
		((imm>>12)&1)<<31
}

func encJ(opcode uint32, rd int, imm uint32) uint32 {
	return opcode&0x7f |
		uint32(rd&0x1f)<<7 |
		((imm>>12)&0xff)<<12 |
		((imm>>11)&1)<<20 |
		((imm>>1)&0x3ff)<<21 |
		((imm>>20)&1)<<31
}

func encU(opcode uint32, rd int, imm uint32) uint32 {
	return opcode&0x7f | uint32(rd&0x1f)<<7 | (imm & 0xfffff000)
}
