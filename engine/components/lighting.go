package components

import (
	"math"

	"github.com/SamSoupSauce/project-engine/engine"
)

// LightBase holds the fields shared by point and spot lights.
type LightBase struct {
	Enabled     bool
	Color       [3]float32
	Intensity   float32
	Range       float32
	CastShadows bool
}

// SetColor updates the normalized RGB light color.
func (l *LightBase) SetColor(r, g, b float32) {
	l.Color = [3]float32{r, g, b}
}

// SetIntensity updates the normalized engine radiance.
func (l *LightBase) SetIntensity(v float32) {
	if v < 0 {
		v = 0
	}
	l.Intensity = v
}

// SetEnabled toggles the light without removing the component.
func (l *LightBase) SetEnabled(v bool) { l.Enabled = v }

// PointLightComponent emits omnidirectional light from the owner's world position.
type PointLightComponent struct {
	Owner *engine.GameObject
	LightBase
}

// NewPointLightComponent returns a visible warm point light with sane defaults.
func NewPointLightComponent() *PointLightComponent {
	return &PointLightComponent{LightBase: LightBase{
		Enabled:   true,
		Color:     [3]float32{1, 0.92, 0.82},
		Intensity: 1.5,
		Range:     8,
	}}
}

// Init implements engine.Component.
func (p *PointLightComponent) Init(owner *engine.GameObject) { p.Owner = owner }

// Base exposes the shared light fields for the Lua binding layer.
func (p *PointLightComponent) Base() *LightBase { return &p.LightBase }

// Update implements engine.Component.
func (p *PointLightComponent) Update(_ float32) {}

// Destroy implements engine.Component.
func (p *PointLightComponent) Destroy() { p.Owner = nil }

// LightData implements engine.LightSource.
func (p *PointLightComponent) LightData() engine.LightData {
	pos := engine.NewVector3(0, 0, 0)
	if p.Owner != nil {
		pos = p.Owner.GetWorldTransform().Position
	}
	return engine.LightData{
		Kind:      engine.LightKindPoint,
		Position:  pos,
		Color:     engine.NewVector3(p.Color[0], p.Color[1], p.Color[2]),
		Intensity: p.Intensity,
		Range:     p.Range,
		Enabled:   p.Enabled,
	}
}

// SpotLightComponent is a cone light whose direction is the owner's local -Z
// rotated by the owner's world rotation.
type SpotLightComponent struct {
	Owner *engine.GameObject
	LightBase
	InnerConeAngle float32
	OuterConeAngle float32
	Direction      [3]float32
}

// NewSpotLightComponent returns a visible white spotlight aimed down local -Z.
func NewSpotLightComponent() *SpotLightComponent {
	return &SpotLightComponent{
		LightBase: LightBase{
			Enabled:   true,
			Color:     [3]float32{1, 1, 1},
			Intensity: 2.0,
			Range:     12,
		},
		InnerConeAngle: 20,
		OuterConeAngle: 35,
		Direction:      [3]float32{0, 0, -1},
	}
}

// Init implements engine.Component.
func (s *SpotLightComponent) Init(owner *engine.GameObject) { s.Owner = owner }

// Base exposes the shared light fields for the Lua binding layer.
func (s *SpotLightComponent) Base() *LightBase { return &s.LightBase }

// Update implements engine.Component.
func (s *SpotLightComponent) Update(_ float32) {}

// Destroy implements engine.Component.
func (s *SpotLightComponent) Destroy() { s.Owner = nil }

// LightData implements engine.LightSource.
func (s *SpotLightComponent) LightData() engine.LightData {
	pos := engine.NewVector3(0, 0, 0)
	rot := engine.NewVector3(0, 0, 0)
	if s.Owner != nil {
		wt := s.Owner.GetWorldTransform()
		pos = wt.Position
		rot = wt.Rotation
	}
	dir := rotateEuler(s.Direction, rot)
	return engine.LightData{
		Kind:         engine.LightKindSpot,
		Position:     pos,
		Direction:    dir,
		Color:        engine.NewVector3(s.Color[0], s.Color[1], s.Color[2]),
		Intensity:    s.Intensity,
		Range:        s.Range,
		InnerConeDeg: s.InnerConeAngle,
		OuterConeDeg: s.OuterConeAngle,
		Enabled:      s.Enabled,
	}
}

// rotateEuler applies the engine's Y * X * Z rotation order (degrees).
func rotateEuler(v [3]float32, rotDeg engine.Vector3) engine.Vector3 {
	rx := float64(rotDeg.X) * math.Pi / 180
	ry := float64(rotDeg.Y) * math.Pi / 180
	rz := float64(rotDeg.Z) * math.Pi / 180
	cx, sx := math.Cos(rx), math.Sin(rx)
	cy, sy := math.Cos(ry), math.Sin(ry)
	cz, sz := math.Cos(rz), math.Sin(rz)

	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	// Z
	x, y = x*cz-y*sz, x*sz+y*cz
	// X
	y, z = y*cx-z*sx, y*sx+z*cx
	// Y
	x, z = x*cy+z*sy, -x*sy+z*cy
	return engine.NewVector3(float32(x), float32(y), float32(z))
}

// DirectionalLightComponent provides a scene-wide sun-like light.
type DirectionalLightComponent struct {
	Owner *engine.GameObject
	LightBase
	Direction [3]float32
}

// NewDirectionalLightComponent returns a soft cool-white key light.
func NewDirectionalLightComponent() *DirectionalLightComponent {
	return &DirectionalLightComponent{
		LightBase: LightBase{Enabled: true, Color: [3]float32{0.82, 0.88, 1.0}, Intensity: 0.35},
		Direction: [3]float32{-0.35, -1.0, -0.25},
	}
}

func (d *DirectionalLightComponent) Init(owner *engine.GameObject) { d.Owner = owner }
func (d *DirectionalLightComponent) Base() *LightBase              { return &d.LightBase }
func (d *DirectionalLightComponent) Update(_ float32)              {}
func (d *DirectionalLightComponent) Destroy()                      { d.Owner = nil }

// LightData implements engine.LightSource.
func (d *DirectionalLightComponent) LightData() engine.LightData {
	dir := engine.NewVector3(d.Direction[0], d.Direction[1], d.Direction[2])
	if d.Owner != nil {
		dir = rotateEuler(d.Direction, d.Owner.GetWorldTransform().Rotation)
	}
	return engine.LightData{
		Kind:      engine.LightKindDirectional,
		Direction: dir,
		Color:     engine.NewVector3(d.Color[0], d.Color[1], d.Color[2]),
		Intensity: d.Intensity,
		Enabled:   d.Enabled,
	}
}
