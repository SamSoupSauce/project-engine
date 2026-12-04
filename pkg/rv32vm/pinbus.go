package rv32vm

// VirtualPinBus is the flat, allocation-free boundary between board profiles
// and the generic core. Peripherals write the feedback fields; the host reads
// them without reflection or interface dispatch.
type VirtualPinBus struct {
	GPIODir uint32
	GPIOOut uint32
	GPIOIn  uint32

	LEDCDuty   [6]float32
	MCPWMDuty  [6]float32
	MCPWMFault bool
	ADCVolts   [7]float32

	EncoderDelta [4]int32

	// CANOut/CANIn are per-TWAI-controller queues: index 0 is TWAI0 and index
	// 1 is TWAI1. The C3 has one controller; the C6 exposes both slots.
	CANOut [2][]CANFrame
	CANIn  [2][]CANFrame

	UARTTx []byte
	UARTRx []byte
}

// CANFrame is the shared TWAI/classic-CAN frame contract used by both ESP32
// profiles.
type CANFrame struct {
	ID   uint32
	DLC  uint8
	Data [8]byte
}
