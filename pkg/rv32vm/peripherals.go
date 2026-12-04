package rv32vm

import "fmt"

// ESP32-C3 UART0 register offsets.
const (
	UARTFIFOReg    = 0x00
	UARTIntRawReg  = 0x04
	UARTIntStReg   = 0x08
	UARTIntEnaReg  = 0x0c
	UARTIntClrReg  = 0x10
	UARTConf1Reg   = 0x24
	UARTStatusReg  = 0x1c
	UARTIntRxBit   = uint32(1 << 0)
	UARTIntTxBit   = uint32(1 << 1)
	UARTRegEnd     = 0x1000
	UARTStatusRX   = uint32(0xff)
	UARTStatusTX   = uint32(0xff << 16)
	UARTStatusMask = UARTStatusRX | UARTStatusTX

	// Ticket/TRM-style aliases.
	UART_FIFO_REG    = UARTFIFOReg
	UART_INT_RAW_REG = UARTIntRawReg
	UART_INT_ST_REG  = UARTIntStReg
	UART_INT_ENA_REG = UARTIntEnaReg
	UART_INT_CLR_REG = UARTIntClrReg
	UART_CONF1_REG   = UARTConf1Reg
	UART_STATUS_REG  = UARTStatusReg
)

// ESP32C3UART0 is the polling-first UART0 model backed by VirtualPinBus.
type ESP32C3UART0 struct {
	Pins   *VirtualPinBus
	intRaw uint32
	intEna uint32
	conf1  uint32
}

// UART0 is a short alias used by board code.
type UART0 = ESP32C3UART0

func NewESP32C3UART0(pins *VirtualPinBus) *ESP32C3UART0 {
	if pins == nil {
		pins = &VirtualPinBus{}
	}
	return &ESP32C3UART0{Pins: pins}
}

func (u *ESP32C3UART0) Name() string { return "UART0" }

func (u *ESP32C3UART0) Read(offset uint32, size int) (uint32, error) {
	if size < 1 || size > 4 {
		return 0, fmt.Errorf("uart0: invalid access size %d", size)
	}
	switch offset {
	case UARTFIFOReg:
		var v uint32
		for i := 0; i < size; i++ {
			if len(u.Pins.UARTRx) == 0 {
				break
			}
			v |= uint32(u.Pins.UARTRx[0]) << (8 * i)
			u.Pins.UARTRx = u.Pins.UARTRx[1:]
			u.intRaw |= UARTIntRxBit
		}
		return v, nil
	case UARTIntRawReg:
		return u.raw(), nil
	case UARTIntStReg:
		return u.raw() & u.intEna, nil
	case UARTIntEnaReg:
		return u.intEna, nil
	case UARTIntClrReg:
		return 0, nil
	case UARTConf1Reg:
		return u.conf1, nil
	case UARTStatusReg:
		return uint32(len(u.Pins.UARTRx))&UARTStatusRX |
			(uint32(len(u.Pins.UARTTx))&0xff)<<16, nil
	default:
		return 0, fmt.Errorf("uart0: unknown register 0x%03x", offset)
	}
}

func (u *ESP32C3UART0) Write(offset uint32, size int, value uint32) error {
	if size < 1 || size > 4 {
		return fmt.Errorf("uart0: invalid access size %d", size)
	}
	switch offset {
	case UARTFIFOReg:
		for i := 0; i < size; i++ {
			u.Pins.UARTTx = append(u.Pins.UARTTx, byte(value>>(8*i)))
		}
		u.intRaw |= UARTIntTxBit
	case UARTIntRawReg:
		u.intRaw = value
	case UARTIntEnaReg:
		u.intEna = value
	case UARTIntClrReg:
		u.intRaw &^= value
	case UARTConf1Reg:
		u.conf1 = value
	case UARTIntStReg:
		return fmt.Errorf("uart0: INT_ST is read-only")
	case UARTStatusReg:
		return fmt.Errorf("uart0: STATUS is read-only")
	default:
		return fmt.Errorf("uart0: unknown register 0x%03x", offset)
	}
	return nil
}

func (u *ESP32C3UART0) Step(dtSeconds float64) {}

func (u *ESP32C3UART0) rxFull() bool {
	threshold := int(u.conf1 & 0x1ff)
	if threshold == 0 {
		return len(u.Pins.UARTRx) > 0
	}
	return len(u.Pins.UARTRx) >= threshold
}

func (u *ESP32C3UART0) raw() uint32 {
	raw := u.intRaw
	if u.rxFull() {
		raw |= UARTIntRxBit
	}
	return raw
}

func (u *ESP32C3UART0) IRQPending() bool {
	return u.raw()&u.intEna != 0
}

// ESP32-C3 GPIO register offsets.
const (
	GPIOOutReg     = 0x04
	GPIOOutW1TSReg = 0x08
	GPIOOutW1TCReg = 0x0c
	GPIOEnableReg  = 0x20
	GPIOEnableW1TS = 0x24
	GPIOEnableW1TC = 0x28
	GPIOInReg      = 0x3c
	GPIOStatusReg  = 0x44
	GPIOStatusW1TS = 0x48
	GPIOStatusW1TC = 0x4c
	GPIOPCPUINTReg = 0x5c
	GPIOPinBase    = 0x74
	GPIORegEnd     = 0x1000

	GPIO_STATUS_REG      = GPIOStatusReg
	GPIO_STATUS_W1TS_REG = GPIOStatusW1TS
	GPIO_STATUS_W1TC_REG = GPIOStatusW1TC

	GPIO_OUT_REG         = GPIOOutReg
	GPIO_OUT_W1TS_REG    = GPIOOutW1TSReg
	GPIO_OUT_W1TC_REG    = GPIOOutW1TCReg
	GPIO_ENABLE_REG      = GPIOEnableReg
	GPIO_ENABLE_W1TS_REG = GPIOEnableW1TS
	GPIO_ENABLE_W1TC_REG = GPIOEnableW1TC
	GPIO_IN_REG          = GPIOInReg
)

// ESP32C3GPIO maps the active GPIO register subset onto VirtualPinBus.
type ESP32C3GPIO struct {
	Pins *VirtualPinBus

	intStatus uint32
	intType   [32]uint8
	lastInput uint32
}

// GPIO is a short alias used by board code.
type GPIO = ESP32C3GPIO

func NewESP32C3GPIO(pins *VirtualPinBus) *ESP32C3GPIO {
	if pins == nil {
		pins = &VirtualPinBus{}
	}
	return &ESP32C3GPIO{Pins: pins}
}

func (g *ESP32C3GPIO) Name() string { return "GPIO" }

func (g *ESP32C3GPIO) Read(offset uint32, size int) (uint32, error) {
	if size < 1 || size > 4 {
		return 0, fmt.Errorf("gpio: invalid access size %d", size)
	}
	switch offset {
	case GPIOOutReg, GPIOOutW1TSReg, GPIOOutW1TCReg:
		return g.Pins.GPIOOut, nil
	case GPIOEnableReg, GPIOEnableW1TS, GPIOEnableW1TC:
		return g.Pins.GPIODir, nil
	case GPIOInReg:
		return g.Pins.GPIOIn, nil
	case GPIOStatusReg:
		g.refreshInterrupts()
		return g.intStatus, nil
	case GPIOStatusW1TS, GPIOStatusW1TC:
		return 0, nil
	case GPIOPCPUINTReg:
		g.refreshInterrupts()
		return g.intStatus, nil
	}
	if offset >= GPIOPinBase && offset < GPIOPinBase+32*4 {
		pin := (offset - GPIOPinBase) / 4
		return uint32(g.intType[pin]) << 7, nil
	}
	return 0, fmt.Errorf("gpio: unknown register 0x%03x", offset)
}

func (g *ESP32C3GPIO) Write(offset uint32, size int, value uint32) error {
	if size < 1 || size > 4 {
		return fmt.Errorf("gpio: invalid access size %d", size)
	}
	switch offset {
	case GPIOOutReg:
		g.Pins.GPIOOut = value
	case GPIOOutW1TSReg:
		g.Pins.GPIOOut |= value
	case GPIOOutW1TCReg:
		g.Pins.GPIOOut &^= value
	case GPIOEnableReg:
		g.Pins.GPIODir = value
	case GPIOEnableW1TS:
		g.Pins.GPIODir |= value
	case GPIOEnableW1TC:
		g.Pins.GPIODir &^= value
	case GPIOInReg:
		return fmt.Errorf("gpio: IN is read-only")
	case GPIOStatusW1TS:
		g.intStatus |= value
	case GPIOStatusW1TC:
		g.intStatus &^= value
	case GPIOStatusReg:
		g.intStatus = value
	}
	if offset >= GPIOPinBase && offset < GPIOPinBase+32*4 {
		pin := (offset - GPIOPinBase) / 4
		t := uint8((value >> 7) & 7)
		if t == 0 && value != 0 {
			t = uint8(value & 7)
		}
		g.intType[pin] = t
		return nil
	}
	if offset != GPIOOutReg && offset != GPIOOutW1TSReg && offset != GPIOOutW1TCReg &&
		offset != GPIOEnableReg && offset != GPIOEnableW1TS && offset != GPIOEnableW1TC &&
		offset != GPIOStatusW1TS && offset != GPIOStatusW1TC && offset != GPIOStatusReg {
		return fmt.Errorf("gpio: unknown register 0x%03x", offset)
	}
	return nil
}

func (g *ESP32C3GPIO) Step(dtSeconds float64) { g.refreshInterrupts() }

func (g *ESP32C3GPIO) SetPinInterrupt(pin int, intType uint8) {
	if pin < 0 || pin >= len(g.intType) {
		return
	}
	g.intType[pin] = intType & 7
}

func (g *ESP32C3GPIO) SetPinLevel(pin int, level bool) {
	if pin < 0 || pin >= 32 {
		return
	}
	if level {
		g.Pins.GPIOIn |= 1 << uint(pin)
	} else {
		g.Pins.GPIOIn &^= 1 << uint(pin)
	}
	g.refreshInterrupts()
}

func (g *ESP32C3GPIO) ClearInterrupts(mask uint32) { g.intStatus &^= mask }

func (g *ESP32C3GPIO) refreshInterrupts() {
	in := g.Pins.GPIOIn
	changed := in ^ g.lastInput
	for pin := 0; pin < len(g.intType); pin++ {
		bit := uint32(1) << uint(pin)
		level := in&bit != 0
		trigger := false
		switch g.intType[pin] {
		case 1: // rising edge
			trigger = changed&bit != 0 && level
		case 2: // falling edge
			trigger = changed&bit != 0 && !level
		case 3: // any edge
			trigger = changed&bit != 0
		case 4: // low level
			trigger = !level
		case 5: // high level
			trigger = level
		}
		if trigger {
			g.intStatus |= bit
		}
	}
	g.lastInput = in
}

func (g *ESP32C3GPIO) IRQPending() bool {
	g.refreshInterrupts()
	return g.intStatus != 0
}

// ScratchpadPeripheral provides read-as-written setup storage for non-essential
// clock/pin-mux blocks.
type ScratchpadPeripheral struct {
	Label string
	Data  []byte
}

func NewScratchpad(label string, size int) *ScratchpadPeripheral {
	if size < 0 {
		size = 0
	}
	return &ScratchpadPeripheral{Label: label, Data: make([]byte, size)}
}

func (s *ScratchpadPeripheral) Name() string { return s.Label }

func (s *ScratchpadPeripheral) Read(offset uint32, size int) (uint32, error) {
	if size < 1 || size > 4 {
		return 0, fmt.Errorf("%s: invalid access size %d", s.Label, size)
	}
	end := uint64(offset) + uint64(size)
	if end > uint64(len(s.Data)) {
		return 0, fmt.Errorf("%s: offset 0x%x out of range", s.Label, offset)
	}
	return readLittle(s.Data[offset:], size), nil
}

func (s *ScratchpadPeripheral) Write(offset uint32, size int, value uint32) error {
	if size < 1 || size > 4 {
		return fmt.Errorf("%s: invalid access size %d", s.Label, size)
	}
	end := uint64(offset) + uint64(size)
	if end > uint64(len(s.Data)) {
		return fmt.Errorf("%s: offset 0x%x out of range", s.Label, offset)
	}
	writeLittle(s.Data[offset:], size, value)
	return nil
}

func (s *ScratchpadPeripheral) Step(dtSeconds float64) {}
func (s *ScratchpadPeripheral) IRQPending() bool       { return false }
