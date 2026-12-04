package rv32vm

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const traceDepth = 32

type traceRing struct {
	entries [traceDepth]TraceEntry
	next    int
	count   int
}

func (r *traceRing) add(e TraceEntry) {
	r.entries[r.next] = e
	r.next = (r.next + 1) % traceDepth
	if r.count < traceDepth {
		r.count++
	}
}

func (r *traceRing) dump(w io.Writer) {
	start := r.next - r.count
	if start < 0 {
		start += traceDepth
	}
	for i := 0; i < r.count; i++ {
		e := r.entries[(start+i)%traceDepth]
		fmt.Fprintf(w, "trace[%02d] PC=0x%08x raw=0x%08x rd=x%d new=0x%08x\n",
			i, e.PC, e.RawWord, e.RD, e.NewValue)
	}
}

type mmioEvent struct {
	Cycle      uint64
	Peripheral string
	Offset     uint32
	Value      uint32
	Write      bool
	Unmapped   bool
}

type runResult struct {
	Cycles    uint64
	TimedOut  bool
	ToHostVal uint32
	ToHostHit bool
}

// runUntil is the harness's cycle-bounded runner. It records retired
// instructions and MMIO transactions, and stops cleanly on EBREAK, tohost,
// trap, or timeout.
func runUntil(core *CoreRV32VM, maxCycles uint64, toHost uint32) (runResult, []mmioEvent, *traceRing, error) {
	ring := &traceRing{}
	events := make([]mmioEvent, 0, 16)
	core.RetireHook = func(e TraceEntry) { ring.add(e) }
	res := runResult{}
	var ramToHost uint32
	var ramToHostHit bool
	core.Bus.AccessHook = func(a Access) {
		if a.Peripheral != "" || a.Unmapped {
			events = append(events, mmioEvent{
				Cycle: a.Cycle, Peripheral: a.Peripheral, Offset: a.Offset,
				Value: a.Value, Write: a.Kind == AccessWrite, Unmapped: a.Unmapped,
			})
		}
		if a.Kind == AccessWrite && a.Addr == toHost {
			ramToHost, ramToHostHit = a.Value, true
		}
	}
	for res.Cycles < maxCycles {
		if core.Halted {
			return res, events, ring, nil
		}
		if err := core.StepCycles(1); err != nil {
			return res, events, ring, err
		}
		res.Cycles++
		if toHost != 0 && ramToHostHit {
			res.ToHostVal, res.ToHostHit = ramToHost, true
			return res, events, ring, nil
		}
	}
	res.TimedOut = true
	return res, events, ring, nil
}

func dumpMMIO(w io.Writer, events []mmioEvent) {
	for i, e := range events {
		op := "READ"
		if e.Write {
			op = "WRITE"
		}
		if e.Unmapped {
			fmt.Fprintf(w, "MMIO[%02d] cycle=%d UNMAPPED <-- TRAP\n", i, e.Cycle)
			continue
		}
		fmt.Fprintf(w, "MMIO[%02d] cycle=%d %s %s off=0x%x val=0x%x\n", i, e.Cycle, e.Peripheral, op, e.Offset, e.Value)
	}
}

func TestCoreUARTProgram(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	pins := &VirtualPinBus{}
	uart := &testUART{Pins: pins}
	bus.MMIO = []MMIORegion{{Base: 0x40000000, Size: 16, Device: uart}}
	words := []uint32{encodeU(0x37, 1, 0x40000000)}
	for i, b := range []byte("HELLO RV32\n") {
		words = append(words, encodeI(0x13, 2, 0, 0, int32(b)))
		words = append(words, encodeS(0x23, 2, 1, 0, int32(i)))
	}
	words = append(words, encodeI(0x73, 0, 0, 0, 1))
	core := runProgram(t, bus, words, uint64(len(words)))
	if got := string(pins.UARTTx); got != "HELLO RV32\n" {
		t.Fatalf("VirtualPinBus.UARTTx = %q", got)
	}
	if !core.Halted {
		t.Fatal("core did not halt on EBREAK")
	}
}

func TestCoreStepPhysicsTickDeterministic(t *testing.T) {
	program := []uint32{
		encodeU(0x37, 1, 0x81000000),
		encodeI(0x13, 2, 0, 0, 0x5a),
		encodeS(0x23, 2, 1, 2, 0),
	}
	run := func() *CoreRV32VM {
		bus := NewMemoryBus()
		bus.Flash = make([]byte, 256)
		writeWords(bus.Flash, 0, program)
		core := NewCoreRV32VM(bus)
		core.PC = bus.FlashBase
		core.ClockHz = 1000
		if err := core.StepPhysicsTick(0.003); err != nil {
			t.Fatalf("StepPhysicsTick: %v", err)
		}
		return core
	}
	a, b := run(), run()
	if a.Regs != b.Regs || a.PC != b.PC || a.MCycle != b.MCycle {
		t.Fatalf("non-deterministic core state: %+v vs %+v", a, b)
	}
	if string(a.Bus.SRAM[:4]) != string(b.Bus.SRAM[:4]) {
		t.Fatalf("non-deterministic SRAM: %x vs %x", a.Bus.SRAM[:4], b.Bus.SRAM[:4])
	}
}

func TestHarnessRingMMIOLogAndFaultDump(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	uart := &testUART{}
	bus.MMIO = []MMIORegion{{Base: 0x40000000, Size: 16, Device: uart}}
	program := []uint32{
		encodeU(0x37, 1, 0x40000000),
		encodeI(0x13, 2, 0, 0, 'A'),
		encodeS(0x23, 2, 1, 0, 0),
		encodeU(0x37, 3, 0x50000000),
		encodeS(0x23, 2, 3, 2, 0), // strict unmapped MMIO write
	}
	writeWords(bus.Flash, 0, program)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	core.Symbols = []ELFSymbol{{Name: "main", Addr: bus.FlashBase, Size: 32}}
	res, events, ring, err := runUntil(core, 8, 0)
	if err == nil {
		t.Fatal("expected illegal-instruction trap")
	}
	if res.TimedOut {
		t.Fatal("fault was reported as timeout")
	}
	if ring.count != 4 {
		t.Fatalf("trace count = %d, want 4", ring.count)
	}
	if len(events) == 0 || events[0].Peripheral != "UART0" || !events[0].Write {
		t.Fatalf("MMIO events = %+v", events)
	}
	var out strings.Builder
	ring.dump(&out)
	dumpMMIO(&out, events)
	core.DumpState(&out)
	for _, want := range []string{"trace[00]", "UNMAPPED <-- TRAP", "ra", "sp", "PC=", "main+", "[sp+0x00]"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("fault dump missing %q:\n%s", want, out.String())
		}
	}
	if !strings.Contains(out.String(), "TRAP:") {
		t.Errorf("fault dump missing trap line:\n%s", out.String())
	}
}

func TestRV32UIComplianceELFIfPresent(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "isa", "rv32ui-p-*"))
	if len(files) == 0 {
		t.Skip("no rv32ui-p ELF binaries in testdata/isa; compliance runner is ready")
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			bus := NewMemoryBus()
			img, err := LoadELFFile(path, bus)
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			if !img.ToHostFound {
				t.Fatalf("%s has no tohost symbol", path)
			}
			core := NewCoreRV32VM(bus)
			core.PC = img.Entry
			core.Symbols = img.Symbols
			res, _, _, err := runUntil(core, 250000, img.ToHost)
			if err != nil {
				t.Fatalf("trap: %v", err)
			}
			if res.TimedOut {
				t.Fatalf("timeout after %d cycles", res.Cycles)
			}
			if !res.ToHostHit || res.ToHostVal != 1 {
				t.Fatalf("tohost = 0x%x (hit=%v), want 1", res.ToHostVal, res.ToHostHit)
			}
		})
	}
}

func TestHarnessDumpToFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dump.txt")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bus := NewMemoryBus()
	core := NewCoreRV32VM(bus)
	core.DumpState(f)
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestHarnessToHostAndTimeout(t *testing.T) {
	bus := NewMemoryBus()
	bus.Flash = make([]byte, 256)
	tohost := bus.SRAMBase + 0x40
	program := []uint32{
		encodeU(0x37, 1, bus.SRAMBase),
		encodeI(0x13, 2, 0, 0, 1),
		encodeS(0x23, 2, 1, 2, 0x40),
		encodeI(0x73, 0, 0, 0, 1),
	}
	writeWords(bus.Flash, 0, program)
	core := NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	res, _, _, err := runUntil(core, 20, tohost)
	if err != nil || !res.ToHostHit || res.ToHostVal != 1 || res.Cycles != 3 {
		t.Fatalf("tohost result=%+v err=%v", res, err)
	}

	bus = NewMemoryBus()
	bus.Flash = make([]byte, 64)
	writeWords(bus.Flash, 0, []uint32{encodeJ(0x6f, 0, 0)}) // jal x0, 0
	core = NewCoreRV32VM(bus)
	core.PC = bus.FlashBase
	res, _, _, err = runUntil(core, 5, 0)
	if err != nil || !res.TimedOut || res.Cycles != 5 {
		t.Fatalf("timeout result=%+v err=%v", res, err)
	}
}
