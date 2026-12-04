package rv32vm

import "testing"

func TestVirtualPinBusZeroValue(t *testing.T) {
	var pins VirtualPinBus
	if pins.GPIODir != 0 || pins.MCPWMFault || len(pins.LEDCDuty) != 6 || len(pins.ADCVolts) != 7 {
		t.Fatalf("unexpected VirtualPinBus zero value: %+v", pins)
	}
	pins.CANOut = 0x1234
	pins.EncoderDelta[0] = -1
	pins.UARTTx = append(pins.UARTTx, 'A')
	if pins.CANOut != 0x1234 || pins.EncoderDelta[0] != -1 || string(pins.UARTTx) != "A" {
		t.Fatalf("VirtualPinBus fields not addressable: %+v", pins)
	}
}
