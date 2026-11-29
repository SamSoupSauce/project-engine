package props

import (
	"math"
	"reflect"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// DrawerState is the motion state of a sliding drawer.
type DrawerState uint8

const (
	DrawerClosed DrawerState = iota
	DrawerOpening
	DrawerOpen
	DrawerClosing
)

// DrawerComponent drives a local-space 1D prismatic slide for a child GameObject.
// It runs from GameObject.DispatchTick via FixedTick so motion is tied to the
// engine's fixed simulation cadence rather than the render frame.
type DrawerComponent struct {
	Owner             *engine.GameObject
	SlideAxis         engine.Vector3
	MaxTravel         float32
	OpenSpeed         float32
	CloseSpeed        float32
	CurrentExt        float32
	BaseLocalPosition engine.Vector3
	State             DrawerState
	Locked            bool
	OpenSound         string
	CloseSound        string
}

// NewDrawerComponent creates a drawer with a normalized slide axis and defaults.
func NewDrawerComponent(axis engine.Vector3, maxTravel, openSpeed, closeSpeed float32) *DrawerComponent {
	axis = normalizeVector3(axis, engine.NewVector3(0, 0, 1))
	if maxTravel <= 0 {
		maxTravel = 0.35
	}
	if openSpeed <= 0 {
		openSpeed = 1.2
	}
	if closeSpeed <= 0 {
		closeSpeed = 1.5
	}
	return &DrawerComponent{
		SlideAxis:  axis,
		MaxTravel:  maxTravel,
		OpenSpeed:  openSpeed,
		CloseSpeed: closeSpeed,
		State:      DrawerClosed,
	}
}

// Init implements engine.Component.
func (d *DrawerComponent) Init(owner *engine.GameObject) {
	d.Owner = owner
	if owner == nil {
		return
	}
	tc := owner.EnsureTransform()
	d.BaseLocalPosition = tc.GetPosition()
	d.SlideAxis = normalizeVector3(d.SlideAxis, engine.NewVector3(0, 0, 1))
	if d.MaxTravel <= 0 {
		d.MaxTravel = 0.35
	}
	if d.OpenSpeed <= 0 {
		d.OpenSpeed = 1.2
	}
	if d.CloseSpeed <= 0 {
		d.CloseSpeed = 1.5
	}
	if d.CurrentExt < 0 {
		d.CurrentExt = 0
	}
	if d.CurrentExt > d.MaxTravel {
		d.CurrentExt = d.MaxTravel
	}
	if d.CurrentExt >= d.MaxTravel && d.MaxTravel > 0 {
		d.State = DrawerOpen
	}
	d.applyOffset()
}

// Update implements engine.Component. Drawer motion is fixed-tick driven.
func (d *DrawerComponent) Update(_ float32) {}

// FixedTick implements engine.FixedTickComponent.
func (d *DrawerComponent) FixedTick(dtMs int) {
	if dtMs <= 0 {
		return
	}
	d.Tick(float32(dtMs) / 1000.0)
}

// Tick advances the drawer state machine by dtSec seconds.
func (d *DrawerComponent) Tick(dtSec float32) {
	if d == nil || d.Owner == nil || dtSec <= 0 {
		return
	}
	switch d.State {
	case DrawerOpening:
		d.CurrentExt += d.OpenSpeed * dtSec
		if d.CurrentExt >= d.MaxTravel {
			d.CurrentExt = d.MaxTravel
			d.State = DrawerOpen
		}
	case DrawerClosing:
		d.CurrentExt -= d.CloseSpeed * dtSec
		if d.CurrentExt <= 0 {
			d.CurrentExt = 0
			d.State = DrawerClosed
		}
	default:
		return
	}
	d.applyOffset()
}

// Toggle reverses the drawer direction unless locked.
func (d *DrawerComponent) Toggle() {
	if d == nil || d.Locked {
		return
	}
	if d.State == DrawerClosed || d.State == DrawerClosing {
		d.State = DrawerOpening
		return
	}
	d.State = DrawerClosing
}

// Open requests opening unless locked.
func (d *DrawerComponent) Open() {
	if d == nil || d.Locked {
		return
	}
	if d.State != DrawerOpen {
		d.State = DrawerOpening
	}
}

// Close requests closing unless locked.
func (d *DrawerComponent) Close() {
	if d == nil || d.Locked {
		return
	}
	if d.State != DrawerClosed {
		d.State = DrawerClosing
	}
}

// IsOpen reports whether the drawer is open or currently opening.
func (d *DrawerComponent) IsOpen() bool {
	if d == nil {
		return false
	}
	return d.State == DrawerOpen || d.State == DrawerOpening
}

// IsLocked reports whether interaction is disabled.
func (d *DrawerComponent) IsLocked() bool {
	return d == nil || d.Locked
}

// SetLocked enables or disables interaction.
func (d *DrawerComponent) SetLocked(locked bool) {
	if d == nil {
		return
	}
	d.Locked = locked
}

// Normalized returns 0 at closed and 1 at MaxTravel.
func (d *DrawerComponent) Normalized() float32 {
	if d == nil || d.MaxTravel <= 0 {
		return 0
	}
	return d.CurrentExt / d.MaxTravel
}

// Destroy implements engine.Component.
func (d *DrawerComponent) Destroy() {
	d.Owner = nil
}

func (d *DrawerComponent) applyOffset() {
	if d == nil || d.Owner == nil {
		return
	}
	tc := d.Owner.EnsureTransform()
	offset := engine.NewVector3(
		d.SlideAxis.X*d.CurrentExt,
		d.SlideAxis.Y*d.CurrentExt,
		d.SlideAxis.Z*d.CurrentExt,
	)
	tc.SetPosition(engine.Vector3Add(d.BaseLocalPosition, offset))
	d.syncBody()
}

func (d *DrawerComponent) syncBody() {
	if d == nil || d.Owner == nil {
		return
	}
	comp := d.Owner.GetComponent(reflect.TypeOf((*spatial.RigidBody)(nil)))
	rb, ok := comp.(*spatial.RigidBody)
	if !ok || rb == nil || rb.BodyType != engine.BodyKinematic {
		return
	}
	world := d.Owner.GetWorldTransform()
	rb.SetBodyTransform(world.Position, world.Rotation)
}

func normalizeVector3(v, fallback engine.Vector3) engine.Vector3 {
	length := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if length < 1e-6 {
		return fallback
	}
	return engine.NewVector3(v.X/length, v.Y/length, v.Z/length)
}
