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
	CANOut       uint32
	CANIn        uint32
	UARTTx       []byte
}
