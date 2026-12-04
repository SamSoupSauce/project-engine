package rv32vm

import "testing"

func TestInterruptMatrix_RouteAndMask(t *testing.T) {
	m := NewInterruptMatrix()
	m.Route(InterruptSourceUART0, 5)
	m.SetPeripheralIRQ(InterruptSourceUART0, true)

	core := NewCoreRV32VM(NewMemoryBus())
	core.Interrupts = m
	core.EvaluateIRQs()
	if core.MIP&(1<<5) == 0 {
		t.Fatalf("mip = 0x%08x, want bit 5", core.MIP)
	}
	m.SetPeripheralIRQ(InterruptSourceUART0, false)
	core.EvaluateIRQs()
	if core.MIP&(1<<5) != 0 {
		t.Fatalf("mip after clear = 0x%08x", core.MIP)
	}
	m.SetPeripheralIRQ(InterruptSourceUART0, true)
	m.Route(InterruptSourceUART0, 0)
	core.EvaluateIRQs()
	if core.MIP != 0 {
		t.Fatalf("mip after unmapping = 0x%08x", core.MIP)
	}
}

func TestSysTimer_AlarmMatch(t *testing.T) {
	timer := NewSysTimer()
	timer.SetTarget(10)
	timer.Advance(9)
	if timer.IRQPending() {
		t.Fatal("timer fired before target")
	}
	timer.Advance(1)
	if !timer.IRQPending() {
		t.Fatal("timer did not fire at target")
	}
	timer.ClearIRQ()
	if timer.IRQPending() {
		t.Fatal("timer IRQ did not clear")
	}
}

func TestESP32C3TimerIRQReachesCore(t *testing.T) {
	profile := NewESP32C3(ESP32C3Options{FlashSize: 256, SRAMSize: 256})
	if profile.Interrupts == nil || profile.SysTimer == nil {
		t.Fatal("ESP32C3 missing interrupt hardware")
	}
	profile.Interrupts.Route(InterruptSourceSysTimerTarget0, 7)
	profile.SysTimer.SetTarget(3)
	profile.SysTimer.Advance(3)
	profile.Core.EvaluateIRQs()
	if profile.Core.MIP&(1<<7) == 0 {
		t.Fatalf("core mip = 0x%08x, want timer line 7", profile.Core.MIP)
	}
}

func TestWFI_WakeOnPending(t *testing.T) {
	core, matrix, bus := newWFITestCore(t)
	core.MStatus = 0
	core.MIE = 1 << 5
	if err := core.StepCycles(1); err != nil {
		t.Fatalf("WFI: %v", err)
	}
	if !core.isWaitingForInterrupt {
		t.Fatal("core did not enter WFI wait")
	}
	matrix.SetPeripheralIRQ(InterruptSourceUART0, true)
	if err := core.StepCycles(1); err != nil {
		t.Fatalf("wake: %v", err)
	}
	if core.isWaitingForInterrupt {
		t.Fatal("core stayed waiting after pending IRQ")
	}
	if core.Regs[1] != 9 || core.PC != bus.FlashBase+8 {
		t.Fatalf("wake did not continue: x1=%d PC=0x%08x", core.Regs[1], core.PC)
	}
}

func TestWFI_TrapOnGlobalEnable(t *testing.T) {
	core, matrix, bus := newWFITestCore(t)
	core.MStatus = 1 << 3
	core.MIE = 1 << 5
	core.MTVec = bus.FlashBase + 0x40
	if err := core.StepCycles(1); err != nil {
		t.Fatalf("WFI: %v", err)
	}
	matrix.SetPeripheralIRQ(InterruptSourceUART0, true)
	if err := core.StepCycles(1); err != nil {
		t.Fatalf("trap: %v", err)
	}
	if core.PC != core.MTVec {
		t.Fatalf("PC = 0x%08x, want mtvec 0x%08x", core.PC, core.MTVec)
	}
	if core.Halted {
		t.Fatal("interrupt trap halted the core")
	}
}

func newWFITestCore(t *testing.T) (*CoreRV32VM, *InterruptMatrix, *MemoryBus) {
	t.Helper()
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	writeWords(bus.Flash, 0, []uint32{
		encodeI(0x73, 0, 0, 0, 0x105), // wfi
		encodeI(0x13, 1, 0, 0, 9),     // addi x1, x0, 9
		encodeI(0x73, 0, 0, 0, 1),     // ebreak
	})
	writeWords(bus.Flash, 0x40, []uint32{0x00100073})
	core := NewCoreRV32VM(bus)
	matrix := NewInterruptMatrix()
	matrix.Route(InterruptSourceUART0, 5)
	core.Interrupts = matrix
	core.PC = bus.FlashBase
	return core, matrix, bus
}

func TestESP32C3PeripheralSourcesReachCore(t *testing.T) {
	profile := NewESP32C3(ESP32C3Options{FlashSize: 256, SRAMSize: 256})
	profile.Interrupts.Route(InterruptSourceUART0, 5)
	profile.Interrupts.Route(InterruptSourceGPIO, 6)
	profile.UART0.Write(UARTIntEnaReg, 4, UARTIntRxBit)
	profile.Pins.UARTRx = []byte("x")
	profile.GPIO.SetPinInterrupt(0, 5)
	profile.GPIO.SetPinLevel(0, true)
	profile.Core.EvaluateIRQs()
	if profile.Core.MIP&(1<<5) == 0 {
		t.Fatalf("UART did not set mip bit 5: 0x%08x", profile.Core.MIP)
	}
	if profile.Core.MIP&(1<<6) == 0 {
		t.Fatalf("GPIO did not set mip bit 6: 0x%08x", profile.Core.MIP)
	}
}

func TestInterruptMatrixMMIOMapping(t *testing.T) {
	m := NewInterruptMatrix()
	if err := m.Write(uint32(InterruptSourceUART0)*4, 4, 5); err != nil {
		t.Fatalf("matrix write: %v", err)
	}
	line, err := m.Read(uint32(InterruptSourceUART0)*4, 4)
	if err != nil || line != 5 {
		t.Fatalf("matrix read = %d err=%v", line, err)
	}
	// Type/priority registers outside the source map are scratch.
	if err := m.Write(0x100, 4, 0xdeadbeef); err != nil {
		t.Fatalf("matrix scratch write: %v", err)
	}
	if v, err := m.Read(0x100, 4); err != nil || v != 0xdeadbeef {
		t.Fatalf("matrix scratch read = 0x%08x err=%v", v, err)
	}
}

func TestSysTimerMMIOTargetAndClear(t *testing.T) {
	timer := NewSysTimer()
	_ = timer.Write(SysTimerTarget0HiReg, 4, 0)
	_ = timer.Write(SysTimerTarget0LoReg, 4, 25)
	_ = timer.Write(SysTimerTarget0ConfReg, 4, 1)
	timer.Advance(25)
	if !timer.IRQPending() {
		t.Fatal("timer target did not fire")
	}
	_ = timer.Write(SysTimerIntClrReg, 4, 1)
	if timer.IRQPending() {
		t.Fatal("timer INT_CLR did not clear")
	}
}
