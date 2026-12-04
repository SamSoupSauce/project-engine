package rv32vm

import "fmt"

// ESP32-C3 interrupt matrix addresses and source IDs used by the core profile.
const (
	ESP32C3InterruptMatrixBase uint32 = 0x600c2000
	ESP32C3InterruptMatrixSize uint32 = 0x200

	InterruptSourceUART0               = 14
	InterruptSourceGPIO                = 15
	InterruptSourceSysTimerTarget0     = 35
	InterruptMatrixSourceCount         = 64
	InterruptMatrixMappingRegisterSize = 4
)

// IRQSource is any peripheral that can contribute a level-sensitive interrupt.
type IRQSource interface {
	IRQPending() bool
}

// InterruptMatrix maps peripheral source IDs to CPU interrupt lines. The
// mapping and level arrays are fixed-size so evaluation is map-free.
type InterruptMatrix struct {
	mappings [InterruptMatrixSourceCount]uint32
	levels   [InterruptMatrixSourceCount]bool
	manual   [InterruptMatrixSourceCount]bool
	sources  [InterruptMatrixSourceCount]IRQSource
	scratch  [ESP32C3InterruptMatrixSize]byte
	cpuMask  uint32
}

func NewInterruptMatrix() *InterruptMatrix {
	return &InterruptMatrix{}
}

func (m *InterruptMatrix) Name() string { return "INTERRUPT_CORE0" }

func (m *InterruptMatrix) Read(offset uint32, size int) (uint32, error) {
	if size < 1 || size > 4 {
		return 0, fmt.Errorf("interrupt matrix: invalid access size %d", size)
	}
	end := uint64(offset) + uint64(size)
	if end > uint64(ESP32C3InterruptMatrixSize) {
		return 0, fmt.Errorf("interrupt matrix: offset 0x%x out of range", offset)
	}
	mapBytes := uint32(InterruptMatrixSourceCount * InterruptMatrixMappingRegisterSize)
	if offset < mapBytes {
		return m.mappings[offset/4], nil
	}
	return readLittle(m.scratch[offset:], size), nil
}

func (m *InterruptMatrix) Write(offset uint32, size int, value uint32) error {
	if size < 1 || size > 4 {
		return fmt.Errorf("interrupt matrix: invalid access size %d", size)
	}
	end := uint64(offset) + uint64(size)
	if end > uint64(ESP32C3InterruptMatrixSize) {
		return fmt.Errorf("interrupt matrix: offset 0x%x out of range", offset)
	}
	mapBytes := uint32(InterruptMatrixSourceCount * InterruptMatrixMappingRegisterSize)
	if offset < mapBytes {
		sourceID := int(offset / 4)
		m.mappings[sourceID] = value & 0x1f
		m.recompute()
		return nil
	}
	writeLittle(m.scratch[offset:], size, value)
	return nil
}

func (m *InterruptMatrix) Step(dtSeconds float64) {}
func (m *InterruptMatrix) IRQPending() bool       { return false }

// SetMapping routes sourceID to cpuLine. A zero cpuLine disables the source.
func (m *InterruptMatrix) SetMapping(sourceID, cpuLine int) {
	if sourceID < 0 || sourceID >= InterruptMatrixSourceCount {
		return
	}
	m.mappings[sourceID] = uint32(cpuLine) & 0x1f
	m.recompute()
}

// Route is an alias for SetMapping.
func (m *InterruptMatrix) Route(sourceID, cpuLine int) { m.SetMapping(sourceID, cpuLine) }

// Mapping returns the configured CPU line for sourceID, or zero when disabled.
func (m *InterruptMatrix) Mapping(sourceID int) uint32 {
	if sourceID < 0 || sourceID >= InterruptMatrixSourceCount {
		return 0
	}
	return m.mappings[sourceID]
}

// SetPeripheralIRQ sets the level presented by a source. Sources bound with
// BindSource are refreshed automatically from their IRQPending method.
func (m *InterruptMatrix) SetPeripheralIRQ(sourceID int, level bool) {
	if sourceID < 0 || sourceID >= InterruptMatrixSourceCount {
		return
	}
	m.levels[sourceID] = level
	m.manual[sourceID] = true
	m.recompute()
}

// PeripheralIRQ returns the currently recorded level for sourceID.
func (m *InterruptMatrix) PeripheralIRQ(sourceID int) bool {
	if sourceID < 0 || sourceID >= InterruptMatrixSourceCount {
		return false
	}
	return m.levels[sourceID]
}

// BindSource associates a peripheral's IRQPending output with a source ID.
func (m *InterruptMatrix) BindSource(sourceID int, source IRQSource) {
	if sourceID < 0 || sourceID >= InterruptMatrixSourceCount {
		return
	}
	m.sources[sourceID] = source
	m.manual[sourceID] = false
	m.Refresh()
}

// Refresh samples every bound source and recomputes the CPU interrupt mask.
func (m *InterruptMatrix) Refresh() {
	for i := range m.sources {
		if m.sources[i] != nil && !m.manual[i] {
			m.levels[i] = m.sources[i].IRQPending()
		}
	}
	m.recompute()
}

// CPUInterrupts is the current mask of asserted mapped CPU lines.
func (m *InterruptMatrix) CPUInterrupts() uint32 {
	return m.cpuMask
}

// Evaluate refreshes sources and returns the CPU interrupt mask.
func (m *InterruptMatrix) Evaluate() uint32 {
	m.Refresh()
	return m.cpuMask
}

func (m *InterruptMatrix) recompute() {
	var mask uint32
	for sourceID := 0; sourceID < InterruptMatrixSourceCount; sourceID++ {
		if !m.levels[sourceID] {
			continue
		}
		line := m.mappings[sourceID] & 0x1f
		if line != 0 {
			mask |= 1 << line
		}
	}
	m.cpuMask = mask
}
