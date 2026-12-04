package rv32vm

import "testing"

func TestESP32C3ProfileAndAliases(t *testing.T) {
	p := NewESP32C3(ESP32C3Options{FlashSize: 4096, SRAMSize: 4096})
	if p.Core == nil || p.Bus == nil || p.Pins == nil {
		t.Fatal("ESP32C3 profile is incomplete")
	}
	if !p.Core.ISAFlags.ExtI || !p.Core.ISAFlags.ExtM || !p.Core.ISAFlags.ExtC {
		t.Fatalf("ESP32C3 ISA flags = %+v, want I/M/C", p.Core.ISAFlags)
	}
	if p.Bus.FlashBase != ESP32C3FlashIBusBase || p.Bus.SRAMBase != ESP32C3SRAMIBusBase {
		t.Fatalf("bases = 0x%08x/0x%08x", p.Bus.FlashBase, p.Bus.SRAMBase)
	}
	if err := p.Bus.Write8(ESP32C3FlashDBusBase, 0xaa); err != nil {
		t.Fatalf("D-bus flash write: %v", err)
	}
	if v, err := p.Bus.Read8(ESP32C3FlashIBusBase); err != nil || v != 0xaa {
		t.Fatalf("I-bus flash read = 0x%02x err=%v", v, err)
	}
	if err := p.Bus.Write16(ESP32C3SRAMIBusBase+2, 0xbeef); err != nil {
		t.Fatalf("I-bus SRAM write: %v", err)
	}
	if v, err := p.Bus.Read16(ESP32C3SRAMDBusBase + 2); err != nil || v != 0xbeef {
		t.Fatalf("D-bus SRAM read = 0x%04x err=%v", v, err)
	}
}

func TestESP32C3UART0FIFOAndRegisters(t *testing.T) {
	p := NewESP32C3(ESP32C3Options{FlashSize: 256, SRAMSize: 256})
	p.Pins.UARTRx = []byte("rx")
	if err := p.Bus.Write8(ESP32C3UART0Base, 'A'); err != nil {
		t.Fatalf("UART write: %v", err)
	}
	if string(p.Pins.UARTTx) != "A" {
		t.Fatalf("UARTTx = %q", p.Pins.UARTTx)
	}
	status, err := p.Bus.Read32(ESP32C3UART0Base + 0x1C)
	if err != nil {
		t.Fatalf("UART status: %v", err)
	}
	if status&0xff != 2 || (status>>16)&0xff != 1 {
		t.Fatalf("UART status = 0x%08x, want RX=2 TX=1", status)
	}
	if v, err := p.Bus.Read8(ESP32C3UART0Base); err != nil || v != 'r' {
		t.Fatalf("UART RX first = %q err=%v", v, err)
	}
	if v, err := p.Bus.Read8(ESP32C3UART0Base); err != nil || v != 'x' {
		t.Fatalf("UART RX second = %q err=%v", v, err)
	}
	// INT_ENA / INT_RAW / INT_ST / INT_CLR are polling-visible registers.
	if err := p.Bus.Write32(ESP32C3UART0Base+0x0C, 0x3); err != nil {
		t.Fatalf("UART INT_ENA: %v", err)
	}
	st, _ := p.Bus.Read32(ESP32C3UART0Base + 0x08)
	if st == 0 {
		t.Fatal("UART INT_ST is zero after enabling status bits")
	}
	if err := p.Bus.Write32(ESP32C3UART0Base+0x10, st); err != nil {
		t.Fatalf("UART INT_CLR: %v", err)
	}
	if raw, _ := p.Bus.Read32(ESP32C3UART0Base + 0x04); raw != 0 {
		t.Fatalf("UART INT_RAW after clear = 0x%x", raw)
	}
	if _, err := p.Bus.Read32(ESP32C3UART0Base + 0x100); err == nil {
		t.Fatal("unknown UART0 offset did not trap")
	}
}

func TestESP32C3GPIORegisters(t *testing.T) {
	p := NewESP32C3(ESP32C3Options{FlashSize: 256, SRAMSize: 256})
	if err := p.Bus.Write32(ESP32C3GPIOBase+0x04, 0x5); err != nil {
		t.Fatal(err)
	}
	if p.Pins.GPIOOut != 0x5 {
		t.Fatalf("GPIOOut = 0x%x", p.Pins.GPIOOut)
	}
	if err := p.Bus.Write32(ESP32C3GPIOBase+0x08, 0x2); err != nil {
		t.Fatal(err)
	}
	if p.Pins.GPIOOut != 0x7 {
		t.Fatalf("GPIOOut after W1TS = 0x%x", p.Pins.GPIOOut)
	}
	if err := p.Bus.Write32(ESP32C3GPIOBase+0x0C, 0x2); err != nil {
		t.Fatal(err)
	}
	if p.Pins.GPIOOut != 0x5 {
		t.Fatalf("GPIOOut after W1TC = 0x%x", p.Pins.GPIOOut)
	}
	if err := p.Bus.Write32(ESP32C3GPIOBase+0x20, 0xf0); err != nil {
		t.Fatal(err)
	}
	if p.Pins.GPIODir != 0xf0 {
		t.Fatalf("GPIODir = 0x%x", p.Pins.GPIODir)
	}
	if err := p.Bus.Write32(ESP32C3GPIOBase+0x24, 0x0f); err != nil {
		t.Fatal(err)
	}
	if p.Pins.GPIODir != 0xff {
		t.Fatalf("GPIODir after W1TS = 0x%x", p.Pins.GPIODir)
	}
	p.Pins.GPIOIn = 0x55
	if v, err := p.Bus.Read32(ESP32C3GPIOBase + 0x3C); err != nil || v != 0x55 {
		t.Fatalf("GPIO IN = 0x%x err=%v", v, err)
	}
	if _, err := p.Bus.Read32(ESP32C3GPIOBase + 0x100); err == nil {
		t.Fatal("unknown GPIO offset did not trap")
	}
}

func TestESP32C3SetupScratchpads(t *testing.T) {
	p := NewESP32C3(ESP32C3Options{FlashSize: 256, SRAMSize: 256})
	for _, base := range []uint32{ESP32C3SystemBase, ESP32C3IOMuxBase, ESP32C3RTCCntlBase} {
		if err := p.Bus.Write32(base+0x10, base^0xa5a5a5a5); err != nil {
			t.Fatalf("scratchpad 0x%08x write: %v", base, err)
		}
		if v, err := p.Bus.Read32(base + 0x10); err != nil || v != (base^0xa5a5a5a5) {
			t.Fatalf("scratchpad 0x%08x read = 0x%08x err=%v", base, v, err)
		}
	}
	if _, err := p.Bus.Read32(0x60007000); err == nil {
		t.Fatal("unmapped MMIO did not trap")
	}
}
