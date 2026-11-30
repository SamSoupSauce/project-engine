package components

import (
	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/pkg/materials"
)

// MaterialComponent is the canonical source of a GameObject's physical,
// gameplay, and visual material properties. It resolves catalog IDs and maps
// legacy RigidBodyComponent.Material presets when the ID is omitted.
type MaterialComponent struct {
	Owner        *engine.GameObject
	MaterialID   string
	Material     *materials.MaterialType
	Registry     *materials.Registry
	Tint         [3]float32
	HasTint      bool
	Alpha        float32
	HasAlpha     bool
	Transmission float32
	TwoSided     bool
	Emissive     float32
}

// NewMaterialComponent resolves id against reg (or the default catalog).
func NewMaterialComponent(id string, reg *materials.Registry) *MaterialComponent {
	if reg == nil {
		reg = materials.Default()
	}
	id = materials.LegacyAlias(id)
	mat, _ := reg.Get(id)
	return &MaterialComponent{MaterialID: id, Material: mat, Registry: reg}
}

// Init implements engine.Component.
func (m *MaterialComponent) Init(owner *engine.GameObject) {
	m.Owner = owner
	if m.Registry == nil {
		m.Registry = materials.Default()
	}
	if m.Material == nil {
		if id := materials.LegacyAlias(m.MaterialID); id != "" {
			if mat, ok := m.Registry.Get(id); ok {
				m.Material = mat
				m.MaterialID = id
			}
		}
	}
	// Legacy compatibility: if the owner still carries a RigidBodyComponent with
	// a material string but no explicit MaterialComponent ID, adopt it.
	if m.Material == nil {
		if rbc := findRigidBodyComponent(owner); rbc != nil && rbc.Material != "" {
			id := materials.LegacyAlias(rbc.Material)
			if mat, ok := m.Registry.Get(id); ok {
				m.Material = mat
				m.MaterialID = id
			}
		}
	}
}

// Update implements engine.Component.
func (m *MaterialComponent) Update(_ float32) {}

// Destroy implements engine.Component.
func (m *MaterialComponent) Destroy() { m.Owner = nil }

// GetMaterial returns the resolved catalog entry (may be nil for unknown IDs).
func (m *MaterialComponent) GetMaterial() *materials.MaterialType { return m.Material }

// GetDensity returns the material density in kg/m^3.
func (m *MaterialComponent) GetDensity() float32 {
	if m == nil || m.Material == nil {
		return 0
	}
	return m.Material.Physics.Density
}

// Density implements engine.DensityProvider.
func (m *MaterialComponent) Density() float32 { return m.GetDensity() }

// GetFriction returns the material friction coefficient.
func (m *MaterialComponent) GetFriction() float32 {
	if m == nil || m.Material == nil {
		return 0.5
	}
	return m.Material.Physics.Friction
}

// GetFuelValue returns the material fuel value.
func (m *MaterialComponent) GetFuelValue() float32 {
	if m == nil || m.Material == nil {
		return 0
	}
	return m.Material.Gameplay.FuelValue
}

// HasCraftingTag reports whether the material carries tag.
func (m *MaterialComponent) HasCraftingTag(tag string) bool {
	if m == nil || m.Material == nil {
		return false
	}
	return m.Material.HasCraftingTag(tag)
}

// SetTint overrides the catalog visual tint for this material instance.
func (m *MaterialComponent) SetTint(r, g, b float32) {
	if m == nil {
		return
	}
	m.Tint = [3]float32{r, g, b}
	m.HasTint = true
}

// ClearTint restores the catalog visual tint.
func (m *MaterialComponent) ClearTint() {
	if m == nil {
		return
	}
	m.Tint = [3]float32{}
	m.HasTint = false
}

// RenderTint implements engine.MaterialProvider.
func (m *MaterialComponent) RenderTint() (tint [3]float32, roughness float32, specular float32) {
	if m == nil || m.Material == nil {
		if m != nil && m.HasTint {
			return m.Tint, 0.5, 0.5
		}
		return [3]float32{1, 1, 1}, 0.5, 0.5
	}
	if m.HasTint {
		return m.Tint, m.Material.Visual.Roughness, 1.0 - m.Material.Visual.Metallic
	}
	return m.Material.Visual.Tint, m.Material.Visual.Roughness, 1.0 - m.Material.Visual.Metallic
}

// RenderAlpha implements engine.TransparencyProvider.
func (m *MaterialComponent) RenderAlpha() (alpha float32, transmission float32, twoSided bool) {
	if m == nil {
		return 1, 0, false
	}
	if m.HasAlpha {
		alpha = m.Alpha
	}
	if alpha <= 0 {
		alpha = 1
	}
	return alpha, m.Transmission, m.TwoSided
}

// RenderEmissive implements engine.EmissiveProvider.
func (m *MaterialComponent) RenderEmissive() float32 {
	if m == nil {
		return 0
	}
	return m.Emissive
}

var _ engine.MaterialProvider = (*MaterialComponent)(nil)
var _ engine.TransparencyProvider = (*MaterialComponent)(nil)
var _ engine.EmissiveProvider = (*MaterialComponent)(nil)
var _ engine.DensityProvider = (*MaterialComponent)(nil)

func findRigidBodyComponent(obj *engine.GameObject) *RigidBodyComponent {
	if obj == nil {
		return nil
	}
	for _, c := range obj.Components {
		if rb, ok := c.(*RigidBodyComponent); ok {
			return rb
		}
	}
	return nil
}

func findMaterialComponent(obj *engine.GameObject) *MaterialComponent {
	if obj == nil {
		return nil
	}
	for _, c := range obj.Components {
		if mc, ok := c.(*MaterialComponent); ok {
			return mc
		}
	}
	return nil
}
