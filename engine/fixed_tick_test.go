package engine

import "testing"

type fixedTickProbe struct {
	ticks []int
}

func (p *fixedTickProbe) Init(*GameObject) {}
func (p *fixedTickProbe) Update(float32)   {}
func (p *fixedTickProbe) Destroy()         {}
func (p *fixedTickProbe) FixedTick(dtMs int) {
	p.ticks = append(p.ticks, dtMs)
}

func TestDispatchTickCallsFixedTickComponents(t *testing.T) {
	obj := NewGameObject("fixed_tick_probe", "FixedTickProbe")
	probe := &fixedTickProbe{}
	obj.AddComponent(probe)

	obj.DispatchTick(10)
	obj.DispatchTick(10)
	if len(probe.ticks) != 2 || probe.ticks[0] != 10 || probe.ticks[1] != 10 {
		t.Fatalf("fixed tick calls = %#v, want two 10ms ticks", probe.ticks)
	}
}
