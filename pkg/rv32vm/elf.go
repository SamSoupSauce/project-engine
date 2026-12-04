package rv32vm

import (
	"bytes"
	"debug/elf"
	"fmt"
	"io"
	"os"
	"sort"
)

// ELFSymbol is a symbol indexed from a loaded ELF's .symtab.
type ELFSymbol struct {
	Name string
	Addr uint32
	Size uint32
	Info uint8
}

// ELFImage is the result of loading a 32-bit RISC-V ELF into a MemoryBus.
type ELFImage struct {
	Entry       uint32
	Symbols     []ELFSymbol
	ToHost      uint32
	ToHostFound bool
}

// LoadELFFile loads an ELF from disk into bus.
func LoadELFFile(path string, bus *MemoryBus) (*ELFImage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadELF(data, bus)
}

// LoadELF loads a 32-bit little-endian RISC-V ELF using only debug/elf. Every
// PT_LOAD segment is copied at its virtual address (falling back to p_paddr),
// then the symbol table is indexed for stack/PC resolution and the tohost
// protocol.
func LoadELF(data []byte, bus *MemoryBus) (*ELFImage, error) {
	if bus == nil {
		return nil, fmt.Errorf("rv32: LoadELF needs a MemoryBus")
	}
	f, err := elf.NewFile(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("rv32: parse ELF: %w", err)
	}
	defer f.Close()
	if f.Class != elf.ELFCLASS32 {
		return nil, fmt.Errorf("rv32: ELF class %v, want ELFCLASS32", f.Class)
	}
	if f.Machine != elf.EM_RISCV {
		return nil, fmt.Errorf("rv32: ELF machine %v, want EM_RISCV", f.Machine)
	}
	if f.Data != elf.ELFDATA2LSB {
		return nil, fmt.Errorf("rv32: ELF data %v, want little-endian", f.Data)
	}

	img := &ELFImage{Entry: uint32(f.Entry)}
	for _, p := range f.Progs {
		if p.Type != elf.PT_LOAD {
			continue
		}
		if p.Filesz > p.Memsz {
			return nil, fmt.Errorf("rv32: PT_LOAD filesz %d > memsz %d", p.Filesz, p.Memsz)
		}
		raw, err := io.ReadAll(p.Open())
		if err != nil {
			return nil, fmt.Errorf("rv32: read PT_LOAD: %w", err)
		}
		if uint64(len(raw)) > p.Filesz {
			raw = raw[:p.Filesz]
		}
		addr := uint32(p.Vaddr)
		if !bus.imageFits(addr, int(p.Memsz)) {
			if bus.imageFits(uint32(p.Paddr), int(p.Memsz)) {
				addr = uint32(p.Paddr)
			} else {
				return nil, fmt.Errorf("rv32: PT_LOAD at 0x%08x (%d bytes) does not fit flash or SRAM", addr, p.Memsz)
			}
		}
		if err := bus.copyImage(addr, raw, int(p.Memsz)); err != nil {
			return nil, err
		}
	}

	syms, err := f.Symbols()
	if err == nil {
		img.Symbols = make([]ELFSymbol, 0, len(syms))
		for _, s := range syms {
			if s.Name == "" {
				continue
			}
			img.Symbols = append(img.Symbols, ELFSymbol{
				Name: s.Name,
				Addr: uint32(s.Value),
				Size: uint32(s.Size),
				Info: s.Info,
			})
		}
		sort.SliceStable(img.Symbols, func(i, j int) bool {
			if img.Symbols[i].Addr == img.Symbols[j].Addr {
				return img.Symbols[i].Name < img.Symbols[j].Name
			}
			return img.Symbols[i].Addr < img.Symbols[j].Addr
		})
		for _, s := range img.Symbols {
			if s.Name == "tohost" {
				img.ToHost = s.Addr
				img.ToHostFound = true
				break
			}
		}
	}
	return img, nil
}

func (b *MemoryBus) imageFits(addr uint32, size int) bool {
	if size < 0 {
		return false
	}
	if _, ok := inRange(addr, uint32(size), b.FlashBase, len(b.Flash)); ok {
		return true
	}
	if _, ok := inRange(addr, uint32(size), b.SRAMBase, len(b.SRAM)); ok {
		return true
	}
	return false
}

func (b *MemoryBus) copyImage(addr uint32, data []byte, memsz int) error {
	if memsz < len(data) {
		return fmt.Errorf("rv32: image memory size %d < file size %d", memsz, len(data))
	}
	if off, ok := inRange(addr, uint32(memsz), b.FlashBase, len(b.Flash)); ok {
		copy(b.Flash[off:], data)
		for i := len(data); i < memsz; i++ {
			b.Flash[off+i] = 0
		}
		return nil
	}
	if off, ok := inRange(addr, uint32(memsz), b.SRAMBase, len(b.SRAM)); ok {
		copy(b.SRAM[off:], data)
		for i := len(data); i < memsz; i++ {
			b.SRAM[off+i] = 0
		}
		return nil
	}
	return fmt.Errorf("rv32: image at 0x%08x (%d bytes) outside flash/SRAM", addr, memsz)
}

// LoadELF loads an ELF into the core's bus and initializes PC and symbols.
func (c *CoreRV32VM) LoadELF(path string) (*ELFImage, error) {
	img, err := LoadELFFile(path, c.Bus)
	if err != nil {
		return nil, err
	}
	c.PC = img.Entry
	c.Symbols = img.Symbols
	return img, nil
}
