package rv32vm

import (
	"encoding/binary"
	"testing"
)

func TestLoadELFProgramAndSymbols(t *testing.T) {
	program := []uint32{
		encodeI(0x13, 1, 0, 0, 42), // addi x1, x0, 42
		encodeI(0x73, 0, 0, 0, 1),  // ebreak
	}
	imageData := buildRV32ELF(program, 0x80000000)
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	img, err := LoadELF(imageData, bus)
	if err != nil {
		t.Fatalf("LoadELF: %v", err)
	}
	if img.Entry != 0x80000000 {
		t.Fatalf("entry = 0x%08x, want 0x80000000", img.Entry)
	}
	if len(img.Symbols) == 0 || img.Symbols[0].Name != "main" {
		t.Fatalf("symbols = %+v, want main", img.Symbols)
	}
	core := NewCoreRV32VM(bus)
	core.PC = img.Entry
	core.Symbols = img.Symbols
	if err := core.StepCycles(2); err != nil {
		t.Fatalf("StepCycles: %v", err)
	}
	if core.Regs[1] != 42 || !core.Halted {
		t.Fatalf("loaded program did not execute: x1=%d halted=%v", core.Regs[1], core.Halted)
	}
}

// buildRV32ELF creates a minimal ELF32 little-endian RISC-V executable with one
// PT_LOAD segment and a .symtab containing a single "main" function symbol.
func buildRV32ELF(program []uint32, entry uint32) []byte {
	code := make([]byte, len(program)*4)
	for i, w := range program {
		binary.LittleEndian.PutUint32(code[i*4:], w)
	}
	strtab := []byte("\x00main\x00")
	shstr := []byte("\x00.symtab\x00.strtab\x00.shstrtab\x00")
	symtab := make([]byte, 32)
	binary.LittleEndian.PutUint32(symtab[16:], 1) // st_name = "main"
	binary.LittleEndian.PutUint32(symtab[20:], entry)
	binary.LittleEndian.PutUint32(symtab[24:], uint32(len(code)))
	symtab[28] = 0x12 // STB_GLOBAL | STT_FUNC

	codeOff := 84
	symOff := align4(codeOff + len(code))
	strOff := symOff + len(symtab)
	shstrOff := strOff + len(strtab)
	shOff := align4(shstrOff + len(shstr))
	shnum := 4
	out := make([]byte, shOff+shnum*40)
	copy(out[0:], []byte{0x7f, 'E', 'L', 'F', 1, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	binary.LittleEndian.PutUint16(out[16:], 2)     // ET_EXEC
	binary.LittleEndian.PutUint16(out[18:], 243)   // EM_RISCV
	binary.LittleEndian.PutUint32(out[20:], 1)     // version
	binary.LittleEndian.PutUint32(out[24:], entry) // e_entry
	binary.LittleEndian.PutUint32(out[28:], 52)    // e_phoff
	binary.LittleEndian.PutUint32(out[32:], uint32(shOff))
	binary.LittleEndian.PutUint16(out[40:], 52) // e_ehsize
	binary.LittleEndian.PutUint16(out[42:], 32) // e_phentsize
	binary.LittleEndian.PutUint16(out[44:], 1)  // e_phnum
	binary.LittleEndian.PutUint16(out[46:], 40) // e_shentsize
	binary.LittleEndian.PutUint16(out[48:], uint16(shnum))
	binary.LittleEndian.PutUint16(out[50:], 3) // e_shstrndx

	ph := out[52:84]
	binary.LittleEndian.PutUint32(ph[0:], 1) // PT_LOAD
	binary.LittleEndian.PutUint32(ph[4:], uint32(codeOff))
	binary.LittleEndian.PutUint32(ph[8:], entry)
	binary.LittleEndian.PutUint32(ph[12:], entry)
	binary.LittleEndian.PutUint32(ph[16:], uint32(len(code)))
	binary.LittleEndian.PutUint32(ph[20:], uint32(len(code)))
	binary.LittleEndian.PutUint32(ph[24:], 5) // R+X
	binary.LittleEndian.PutUint32(ph[28:], 4)

	copy(out[codeOff:], code)
	copy(out[symOff:], symtab)
	copy(out[strOff:], strtab)
	copy(out[shstrOff:], shstr)

	// Section 1: .symtab
	sh := out[shOff+40 : shOff+80]
	binary.LittleEndian.PutUint32(sh[0:], 1) // sh_name
	binary.LittleEndian.PutUint32(sh[4:], 2) // SHT_SYMTAB
	binary.LittleEndian.PutUint32(sh[16:], uint32(symOff))
	binary.LittleEndian.PutUint32(sh[20:], uint32(len(symtab)))
	binary.LittleEndian.PutUint32(sh[24:], 2) // sh_link strtab
	binary.LittleEndian.PutUint32(sh[28:], 1) // sh_info first global
	binary.LittleEndian.PutUint32(sh[32:], 4)
	binary.LittleEndian.PutUint32(sh[36:], 16)

	// Section 2: .strtab
	sh = out[shOff+80 : shOff+120]
	binary.LittleEndian.PutUint32(sh[0:], 9)
	binary.LittleEndian.PutUint32(sh[4:], 3) // SHT_STRTAB
	binary.LittleEndian.PutUint32(sh[16:], uint32(strOff))
	binary.LittleEndian.PutUint32(sh[20:], uint32(len(strtab)))
	binary.LittleEndian.PutUint32(sh[32:], 1)

	// Section 3: .shstrtab
	sh = out[shOff+120 : shOff+160]
	binary.LittleEndian.PutUint32(sh[0:], 17)
	binary.LittleEndian.PutUint32(sh[4:], 3)
	binary.LittleEndian.PutUint32(sh[16:], uint32(shstrOff))
	binary.LittleEndian.PutUint32(sh[20:], uint32(len(shstr)))
	binary.LittleEndian.PutUint32(sh[32:], 1)
	return out
}

func align4(n int) int { return (n + 3) &^ 3 }
