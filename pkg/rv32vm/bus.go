package rv32vm

import (
	"encoding/binary"
	"fmt"
)

// Default memory layout for the chip-agnostic test core. ESP32 profiles will
// override these bases when they provide their own board memory map.
const (
	DefaultFlashBase = uint32(0x80000000)
	DefaultSRAMBase  = uint32(0x81000000)
	DefaultFlashSize = 1 << 20
	DefaultSRAMSize  = 1 << 20
)

// Peripheral is the boundary between the RV32 core and board devices. Offsets
// are relative to the peripheral's MMIORegion.Base.
type Peripheral interface {
	Name() string
	Read(offset uint32, size int) (uint32, error)
	Write(offset uint32, size int, value uint32) error
	Step(dtSeconds float64)
	IRQPending() bool
}

// MMIORegion maps a flat window of physical addresses to a peripheral.
type MMIORegion struct {
	Base   uint32
	Size   uint32
	Device Peripheral
}

// MemoryAlias maps a second flat window onto an existing backing slice. The
// slice is deliberately shared by reference; no copy or mirror is made.
type MemoryAlias struct {
	Base    uint32
	Size    uint32
	Backing []byte
}

// MemoryBus is a flat, map-free address router for flash, SRAM, and MMIO.
type MemoryBus struct {
	Flash     []byte
	FlashBase uint32
	SRAM      []byte
	SRAMBase  uint32
	MMIO      []MMIORegion
	Aliases   []MemoryAlias
	// Strict makes unmapped accesses return a deterministic error instead of
	// silently reading zero / dropping a write.
	Strict bool

	// Cycle is stamped by CoreRV32VM before each access so an AccessHook can
	// produce a deterministic MMIO transaction log without allocating on the
	// instruction hot path.
	Cycle      uint64
	AccessHook func(Access)
}

// AccessKind distinguishes a bus read from a write.
type AccessKind uint8

const (
	AccessRead AccessKind = iota
	AccessWrite
)

// Access is the fixed-shape event passed to MemoryBus.AccessHook. Peripheral is
// empty for RAM accesses; Unmapped marks a trap-worthy MMIO miss.
type Access struct {
	Kind       AccessKind
	Addr       uint32
	Size       int
	Value      uint32
	Cycle      uint64
	Peripheral string
	Offset     uint32
	Unmapped   bool
}

func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		Flash:     make([]byte, DefaultFlashSize),
		FlashBase: DefaultFlashBase,
		SRAM:      make([]byte, DefaultSRAMSize),
		SRAMBase:  DefaultSRAMBase,
		Strict:    true,
	}
}

func (b *MemoryBus) Read8(addr uint32) (uint8, error) {
	v, err := b.read(addr, 1)
	return uint8(v), err
}

func (b *MemoryBus) Read16(addr uint32) (uint16, error) {
	v, err := b.read(addr, 2)
	return uint16(v), err
}

func (b *MemoryBus) Read32(addr uint32) (uint32, error) {
	return b.read(addr, 4)
}

func (b *MemoryBus) Write8(addr uint32, v uint8) error {
	return b.write(addr, 1, uint32(v))
}

func (b *MemoryBus) Write16(addr uint32, v uint16) error {
	return b.write(addr, 2, uint32(v))
}

func (b *MemoryBus) Write32(addr uint32, v uint32) error {
	return b.write(addr, 4, v)
}

func (b *MemoryBus) read(addr uint32, size int) (uint32, error) {
	if off, ok := inRange(addr, uint32(size), b.FlashBase, len(b.Flash)); ok {
		return readLittle(b.Flash[off:], size), nil
	}
	if off, ok := inRange(addr, uint32(size), b.SRAMBase, len(b.SRAM)); ok {
		return readLittle(b.SRAM[off:], size), nil
	}
	if backing, off, ok := b.aliasRange(addr, uint32(size)); ok {
		return readLittle(backing[off:], size), nil
	}
	for i := range b.MMIO {
		r := &b.MMIO[i]
		if off, ok := inRange(addr, uint32(size), r.Base, int(r.Size)); ok {
			v, err := r.Device.Read(uint32(off), size)
			b.notify(Access{Kind: AccessRead, Addr: addr, Size: size, Value: v, Cycle: b.Cycle, Peripheral: r.Device.Name(), Offset: uint32(off)})
			return v, err
		}
	}
	b.notify(Access{Kind: AccessRead, Addr: addr, Size: size, Cycle: b.Cycle, Unmapped: true})
	if b.Strict {
		return 0, &BusError{Address: addr, Size: size, Unmapped: true}
	}
	return 0, nil
}

func (b *MemoryBus) write(addr uint32, size int, v uint32) error {
	if off, ok := inRange(addr, uint32(size), b.FlashBase, len(b.Flash)); ok {
		writeLittle(b.Flash[off:], size, v)
		b.notify(Access{Kind: AccessWrite, Addr: addr, Size: size, Value: v, Cycle: b.Cycle})
		return nil
	}
	if off, ok := inRange(addr, uint32(size), b.SRAMBase, len(b.SRAM)); ok {
		writeLittle(b.SRAM[off:], size, v)
		b.notify(Access{Kind: AccessWrite, Addr: addr, Size: size, Value: v, Cycle: b.Cycle})
		return nil
	}
	if backing, off, ok := b.aliasRange(addr, uint32(size)); ok {
		writeLittle(backing[off:], size, v)
		b.notify(Access{Kind: AccessWrite, Addr: addr, Size: size, Value: v, Cycle: b.Cycle})
		return nil
	}
	for i := range b.MMIO {
		r := &b.MMIO[i]
		if off, ok := inRange(addr, uint32(size), r.Base, int(r.Size)); ok {
			err := r.Device.Write(uint32(off), size, v)
			b.notify(Access{Kind: AccessWrite, Addr: addr, Size: size, Value: v, Cycle: b.Cycle, Peripheral: r.Device.Name(), Offset: uint32(off)})
			return err
		}
	}
	b.notify(Access{Kind: AccessWrite, Addr: addr, Size: size, Value: v, Cycle: b.Cycle, Unmapped: true})
	if b.Strict {
		return &BusError{Address: addr, Size: size, Value: v, Write: true, Unmapped: true}
	}
	return nil
}

func inRange(addr, size, base uint32, length int) (int, bool) {
	if length <= 0 {
		return 0, false
	}
	start := uint64(addr) - uint64(base)
	end := start + uint64(size)
	if start > uint64(length) || end > uint64(length) {
		return 0, false
	}
	return int(start), true
}

func readLittle(buf []byte, size int) uint32 {
	switch size {
	case 1:
		return uint32(buf[0])
	case 2:
		return uint32(binary.LittleEndian.Uint16(buf))
	default:
		return binary.LittleEndian.Uint32(buf)
	}
}

func writeLittle(buf []byte, size int, v uint32) {
	switch size {
	case 1:
		buf[0] = byte(v)
	case 2:
		binary.LittleEndian.PutUint16(buf, uint16(v))
	default:
		binary.LittleEndian.PutUint32(buf, v)
	}
}

func (b *MemoryBus) aliasRange(addr, size uint32) ([]byte, int, bool) {
	for i := range b.Aliases {
		a := &b.Aliases[i]
		limit := a.Size
		if limit == 0 || int(limit) > len(a.Backing) {
			limit = uint32(len(a.Backing))
		}
		if off, ok := inRange(addr, size, a.Base, int(limit)); ok {
			return a.Backing, off, true
		}
	}
	return nil, 0, false
}

func (b *MemoryBus) notify(a Access) {
	if b.AccessHook != nil {
		b.AccessHook(a)
	}
}

// BusError describes an unmapped or misaligned flat-bus access.
type BusError struct {
	Address  uint32
	Size     int
	Value    uint32
	Write    bool
	Unmapped bool
}

func (e *BusError) Error() string {
	op := "read"
	if e.Write {
		op = "write"
	}
	if e.Unmapped {
		return fmt.Sprintf("unmapped %s%d at 0x%08x", op, e.Size*8, e.Address)
	}
	return fmt.Sprintf("bus %s%d at 0x%08x", op, e.Size*8, e.Address)
}
