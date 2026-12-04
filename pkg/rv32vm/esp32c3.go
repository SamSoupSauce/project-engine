package rv32vm

// ESP32-C3 bus addresses from the TRM. I-Bus and D-Bus windows are aliases of
// the same backing slices, not copies.
const (
	ESP32C3FlashIBusBase uint32 = 0x42000000
	ESP32C3FlashDBusBase uint32 = 0x3c000000
	ESP32C3SRAMIBusBase  uint32 = 0x4037c000
	ESP32C3SRAMDBusBase  uint32 = 0x3fc7c000
	ESP32C3UART0Base     uint32 = 0x60000000
	ESP32C3GPIOBase      uint32 = 0x60004000
	ESP32C3RTCCntlBase   uint32 = 0x60008000
	ESP32C3IOMuxBase     uint32 = 0x60009000
	ESP32C3SystemBase    uint32 = 0x600c0000

	ESP32C3FlashSizeDefault = 4 * 1024 * 1024
	ESP32C3SRAMSizeDefault  = 400 * 1024
	ESP32C3SetupSize        = 4096
	ESP32C3DefaultClockHz   = 160_000_000
)

// ESP32C3Options customizes the board profile. A provided Flash/SRAM slice is
// used by reference; otherwise a slice of the requested (or default) size is
// allocated.
type ESP32C3Options struct {
	Flash     []byte
	SRAM      []byte
	FlashSize int
	SRAMSize  int
	Pins      *VirtualPinBus
	ClockHz   uint64
}

// ESP32C3 is a deterministic ESP32-C3 RV32IMC profile with the active UART0 and
// GPIO registers plus read-as-written setup scratchpads.
type ESP32C3 struct {
	Bus        *MemoryBus
	Core       *CoreRV32VM
	Pins       *VirtualPinBus
	UART0      *ESP32C3UART0
	GPIO       *ESP32C3GPIO
	Interrupts *InterruptMatrix
	Matrix     *InterruptMatrix
	SysTimer   *SysTimer
}

// NewESP32C3 creates the profile. It accepts zero or one options value so
// callers can use either NewESP32C3() or NewESP32C3(ESP32C3Options{...}).
func NewESP32C3(options ...ESP32C3Options) *ESP32C3 {
	var opts ESP32C3Options
	if len(options) > 0 {
		opts = options[0]
	}

	flash := opts.Flash
	if flash == nil {
		size := opts.FlashSize
		if size <= 0 {
			size = ESP32C3FlashSizeDefault
		}
		flash = make([]byte, size)
	}
	sram := opts.SRAM
	if sram == nil {
		size := opts.SRAMSize
		if size <= 0 {
			size = ESP32C3SRAMSizeDefault
		}
		sram = make([]byte, size)
	}
	pins := opts.Pins
	if pins == nil {
		pins = &VirtualPinBus{}
	}

	uart := NewESP32C3UART0(pins)
	gpio := NewESP32C3GPIO(pins)
	matrix := NewInterruptMatrix()
	timer := NewSysTimer()
	matrix.BindSource(InterruptSourceUART0, uart)
	matrix.BindSource(InterruptSourceGPIO, gpio)
	matrix.BindSource(InterruptSourceSysTimerTarget0, timer)
	bus := &MemoryBus{
		Flash:     flash,
		FlashBase: ESP32C3FlashIBusBase,
		SRAM:      sram,
		SRAMBase:  ESP32C3SRAMIBusBase,
		Strict:    true,
		Aliases: []MemoryAlias{
			{Base: ESP32C3FlashDBusBase, Size: uint32(len(flash)), Backing: flash},
			{Base: ESP32C3SRAMDBusBase, Size: uint32(len(sram)), Backing: sram},
		},
		MMIO: []MMIORegion{
			{Base: ESP32C3UART0Base, Size: UARTRegEnd, Device: uart},
			{Base: ESP32C3GPIOBase, Size: GPIORegEnd, Device: gpio},
			{Base: ESP32C3SysTimerBase, Size: ESP32C3SysTimerSize, Device: timer},
			{Base: ESP32C3InterruptMatrixBase, Size: ESP32C3InterruptMatrixSize, Device: matrix},
			{Base: ESP32C3RTCCntlBase, Size: ESP32C3SetupSize, Device: NewScratchpad("RTC_CNTL", ESP32C3SetupSize)},
			{Base: ESP32C3IOMuxBase, Size: ESP32C3SetupSize, Device: NewScratchpad("IO_MUX", ESP32C3SetupSize)},
			{Base: ESP32C3SystemBase, Size: ESP32C3SetupSize, Device: NewScratchpad("SYSTEM", ESP32C3SetupSize)},
		},
	}
	core := NewCoreRV32VM(bus)
	core.ISAFlags = ISAFlags{ExtI: true, ExtM: true, ExtC: true}
	core.Interrupts = matrix
	core.ClockHz = opts.ClockHz
	if core.ClockHz == 0 {
		core.ClockHz = ESP32C3DefaultClockHz
	}
	core.PC = ESP32C3FlashIBusBase
	return &ESP32C3{Bus: bus, Core: core, Pins: pins, UART0: uart, GPIO: gpio, Interrupts: matrix, Matrix: matrix, SysTimer: timer}
}
