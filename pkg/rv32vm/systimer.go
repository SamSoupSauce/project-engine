package rv32vm

import "fmt"

// ESP32-C3 SYSTIMER register offsets. The comparator offsets follow the ticket
// contract; the interrupt block uses the TRM offsets at 0x64-0x70.
const (
	ESP32C3SysTimerBase uint32 = 0x60023000
	ESP32C3SysTimerSize uint32 = 0x1000

	SysTimerTarget0HiReg   = 0x18
	SysTimerTarget0LoReg   = 0x1c
	SysTimerTarget0ConfReg = 0x20
	SysTimerCounterHiReg   = 0x40
	SysTimerCounterLoReg   = 0x44
	SysTimerIntEnaReg      = 0x64
	SysTimerIntRawReg      = 0x68
	SysTimerIntClrReg      = 0x6c
	SysTimerIntStReg       = 0x70
	SysTimerDefaultTickHz  = 16_000_000

	TARGET0_HI_REG   = SysTimerTarget0HiReg
	TARGET0_LO_REG   = SysTimerTarget0LoReg
	TARGET0_CONF_REG = SysTimerTarget0ConfReg
	INT_CLR_REG      = SysTimerIntClrReg

	SYSTIMER_TARGET0_HI_REG   = SysTimerTarget0HiReg
	SYSTIMER_TARGET0_LO_REG   = SysTimerTarget0LoReg
	SYSTIMER_TARGET0_CONF_REG = SysTimerTarget0ConfReg
	SYSTIMER_INT_ENA_REG      = SysTimerIntEnaReg
	SYSTIMER_INT_RAW_REG      = SysTimerIntRawReg
	SYSTIMER_INT_CLR_REG      = SysTimerIntClrReg
	SYSTIMER_INT_ST_REG       = SysTimerIntStReg
)

// SysTimer is a deterministic 64-bit system timer with comparator 0.
type SysTimer struct {
	Counter        uint64
	Target0        uint64
	Target0Enabled bool
	TickHz         uint64
	conf           uint32
	intEna         uint32
	intRaw         uint32
}

func NewSysTimer() *SysTimer {
	return &SysTimer{TickHz: SysTimerDefaultTickHz}
}

func (s *SysTimer) Name() string { return "SYSTIMER" }

// SetTarget sets comparator 0 and enables it.
func (s *SysTimer) SetTarget(target uint64) {
	s.Target0 = target
	s.Target0Enabled = true
	s.update()
}

// SetComparator is an alias for SetTarget.
func (s *SysTimer) SetComparator(target uint64) { s.SetTarget(target) }

// SetTarget0 is an alias for SetTarget.
func (s *SysTimer) SetTarget0(target uint64) { s.SetTarget(target) }

// Advance adds monotonic ticks and updates comparator state.
func (s *SysTimer) Advance(ticks uint64) {
	s.Counter += ticks
	s.update()
}

// Tick is an alias for Advance.
func (s *SysTimer) Tick(ticks uint64) { s.Advance(ticks) }

// ClearIRQ clears the comparator interrupt.
func (s *SysTimer) ClearIRQ() { s.intRaw &^= 1 }

// ClearInterrupt is an alias for ClearIRQ.
func (s *SysTimer) ClearInterrupt() { s.ClearIRQ() }

// Enable toggles comparator 0 without changing its target.
func (s *SysTimer) Enable(enabled bool) {
	s.Target0Enabled = enabled
	s.update()
}

// IRQPending reports the raw comparator interrupt level.
func (s *SysTimer) IRQPending() bool { return s.intRaw&1 != 0 }

func (s *SysTimer) Step(dtSeconds float64) {
	if s.TickHz == 0 || dtSeconds <= 0 {
		return
	}
	s.Advance(uint64(dtSeconds * float64(s.TickHz)))
}

func (s *SysTimer) update() {
	if s.Target0Enabled && s.Counter >= s.Target0 {
		s.intRaw |= 1
	}
}

func (s *SysTimer) Read(offset uint32, size int) (uint32, error) {
	if size < 1 || size > 4 {
		return 0, fmt.Errorf("systimer: invalid access size %d", size)
	}
	switch offset {
	case SysTimerTarget0HiReg:
		return uint32(s.Target0 >> 32), nil
	case SysTimerTarget0LoReg:
		return uint32(s.Target0), nil
	case SysTimerTarget0ConfReg:
		return s.conf, nil
	case SysTimerCounterHiReg:
		return uint32(s.Counter >> 32), nil
	case SysTimerCounterLoReg:
		return uint32(s.Counter), nil
	case SysTimerIntEnaReg:
		return s.intEna, nil
	case SysTimerIntRawReg:
		return s.intRaw, nil
	case SysTimerIntClrReg:
		return 0, nil
	case SysTimerIntStReg:
		return s.intRaw & s.intEna, nil
	default:
		return 0, fmt.Errorf("systimer: unknown register 0x%03x", offset)
	}
}

func (s *SysTimer) Write(offset uint32, size int, value uint32) error {
	if size < 1 || size > 4 {
		return fmt.Errorf("systimer: invalid access size %d", size)
	}
	switch offset {
	case SysTimerTarget0HiReg:
		s.Target0 = uint64(value)<<32 | uint64(uint32(s.Target0))
		s.update()
	case SysTimerTarget0LoReg:
		s.Target0 = s.Target0&0xffffffff00000000 | uint64(value)
		s.update()
	case SysTimerTarget0ConfReg:
		s.conf = value
		s.Target0Enabled = value != 0
		s.update()
	case SysTimerIntEnaReg:
		s.intEna = value
	case SysTimerIntRawReg:
		s.intRaw = value & 1
	case SysTimerIntClrReg:
		s.intRaw &^= value
	case SysTimerCounterHiReg, SysTimerCounterLoReg:
		return fmt.Errorf("systimer: counter registers are read-only")
	case SysTimerIntStReg:
		return fmt.Errorf("systimer: INT_ST is read-only")
	default:
		return fmt.Errorf("systimer: unknown register 0x%03x", offset)
	}
	return nil
}
