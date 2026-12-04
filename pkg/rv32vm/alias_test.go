package rv32vm

import "testing"

func TestMemoryBusAliasesShareBacking(t *testing.T) {
	flash := make([]byte, 64)
	sram := make([]byte, 64)
	bus := NewMemoryBus()
	bus.Flash = flash
	bus.FlashBase = 0x42000000
	bus.SRAM = sram
	bus.SRAMBase = 0x4037C000
	bus.Aliases = []MemoryAlias{
		{Base: 0x3C000000, Size: uint32(len(flash)), Backing: flash},
		{Base: 0x3FC7C000, Size: uint32(len(sram)), Backing: sram},
	}
	if err := bus.Write32(0x3C000010, 0x11223344); err != nil {
		t.Fatalf("D-bus flash write: %v", err)
	}
	if got, err := bus.Read32(0x42000010); err != nil || got != 0x11223344 {
		t.Fatalf("I-bus flash read = 0x%08x err=%v", got, err)
	}
	if err := bus.Write16(0x4037C020, 0xbeef); err != nil {
		t.Fatalf("I-bus SRAM write: %v", err)
	}
	if got, err := bus.Read16(0x3FC7C020); err != nil || got != 0xbeef {
		t.Fatalf("D-bus SRAM read = 0x%04x err=%v", got, err)
	}
	if &flash[0] != &bus.Aliases[0].Backing[0] {
		t.Fatal("flash alias copied the backing slice")
	}
}
