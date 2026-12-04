package rv32vm

import "testing"

func TestVirtualPinBusZeroValue(t *testing.T) {
	var pins VirtualPinBus
	if pins.GPIODir != 0 || pins.MCPWMFault || len(pins.LEDCDuty) != 6 || len(pins.ADCVolts) != 7 {
		t.Fatalf("unexpected VirtualPinBus zero value: %+v", pins)
	}
	if len(pins.CANOut) != 2 || len(pins.CANIn) != 2 {
		t.Fatalf("CAN arrays = %d/%d, want per-controller slots", len(pins.CANOut), len(pins.CANIn))
	}
	pins.CANOut[0] = append(pins.CANOut[0], CANFrame{ID: 0x123, DLC: 2, Data: [8]byte{0xAA, 0xBB}})
	pins.CANIn[1] = append(pins.CANIn[1], CANFrame{ID: 0x456, DLC: 1, Data: [8]byte{0xCC}})
	pins.EncoderDelta[0] = -1
	pins.UARTTx = append(pins.UARTTx, 'A')
	if pins.CANOut[0][0].ID != 0x123 || pins.CANIn[1][0].DLC != 1 ||
		pins.EncoderDelta[0] != -1 || string(pins.UARTTx) != "A" {
		t.Fatalf("VirtualPinBus fields not addressable: %+v", pins)
	}
}
