// Package materials defines the data-driven material catalog used by rendering,
// physics mass derivation, and gameplay/crafting queries.
package materials

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync/atomic"
)

// Visual holds shader-facing material properties.
type Visual struct {
	ShadingModel  string     `json:"shading_model"`
	Roughness     float32    `json:"roughness"`
	Metallic      float32    `json:"metallic"`
	Tint          [3]float32 `json:"tint"`
	NormalMapBias float32    `json:"normal_map_bias,omitempty"`
}

// Physics holds intrinsic physical properties used for Jolt bodies.
type Physics struct {
	Density               float32 `json:"density"`
	Friction              float32 `json:"friction"`
	Restitution           float32 `json:"restitution"`
	PenetrationResistance float32 `json:"penetration_resistance"`
}

// Gameplay holds crafting/combustion/acoustic metadata for interaction loops.
type Gameplay struct {
	FuelValue      float32  `json:"fuel_value"`
	IgnitionTempC  float32  `json:"ignition_temp_c"`
	Waterproof     bool     `json:"waterproof,omitempty"`
	CraftingTags   []string `json:"crafting_tags"`
	ImpactSoundTag string   `json:"impact_sound_tag"`
}

// MaterialType is one catalog entry.
type MaterialType struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"display_name"`
	Visual      Visual   `json:"visual"`
	Physics     Physics  `json:"physics"`
	Gameplay    Gameplay `json:"gameplay"`
}

// HasCraftingTag reports whether the material carries tag (case-insensitive).
func (m *MaterialType) HasCraftingTag(tag string) bool {
	if m == nil {
		return false
	}
	want := strings.ToLower(strings.TrimSpace(tag))
	for _, t := range m.Gameplay.CraftingTags {
		if strings.ToLower(strings.TrimSpace(t)) == want {
			return true
		}
	}
	return false
}

// Catalog is the JSON file shape: { "materials": [...] }.
type Catalog struct {
	Materials []MaterialType `json:"materials"`
}

// Registry is an immutable-by-convention catalog index.
type Registry struct {
	byID map[string]*MaterialType
	all  []*MaterialType
}

var defaultRegistry atomic.Pointer[Registry]

// NewRegistry indexes materials by ID, rejecting duplicate/empty IDs.
func NewRegistry(list []MaterialType) (*Registry, error) {
	r := &Registry{byID: make(map[string]*MaterialType, len(list))}
	for i := range list {
		m := list[i]
		m.ID = strings.TrimSpace(m.ID)
		if m.ID == "" {
			return nil, fmt.Errorf("materials: entry %d has empty id", i)
		}
		if _, exists := r.byID[m.ID]; exists {
			return nil, fmt.Errorf("materials: duplicate id %q", m.ID)
		}
		cp := m
		r.byID[m.ID] = &cp
		r.all = append(r.all, &cp)
	}
	sort.Slice(r.all, func(i, j int) bool { return r.all[i].ID < r.all[j].ID })
	return r, nil
}

// LoadRegistry reads a catalog JSON file.
func LoadRegistry(path string) (*Registry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("materials: read %q: %w", path, err)
	}
	var cat Catalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("materials: parse %q: %w", path, err)
	}
	return NewRegistry(cat.Materials)
}

// Default returns the seven shipped base materials. It is the fallback when no
// catalog file is present and keeps headless tests independent of the workspace.
func Default() *Registry {
	if reg := defaultRegistry.Load(); reg != nil {
		return reg
	}
	r, err := NewRegistry(baseMaterials())
	if err != nil {
		panic(err)
	}
	return r
}

// SetDefault installs the workspace catalog as the process-wide default.
func SetDefault(r *Registry) {
	if r != nil {
		defaultRegistry.Store(r)
	}
}

// Get resolves a material by ID (case-insensitive fallback for legacy strings).
func (r *Registry) Get(id string) (*MaterialType, bool) {
	if r == nil {
		return nil, false
	}
	key := strings.TrimSpace(id)
	if m, ok := r.byID[key]; ok {
		return m, true
	}
	for k, m := range r.byID {
		if strings.EqualFold(k, key) {
			return m, true
		}
	}
	return nil, false
}

// List returns all materials sorted by ID.
func (r *Registry) List() []*MaterialType {
	if r == nil {
		return nil
	}
	out := make([]*MaterialType, len(r.all))
	copy(out, r.all)
	return out
}

// LegacyAlias maps old RigidBodyComponent.Material surface strings to catalog IDs.
func LegacyAlias(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "metal_hollow", "mat_metal_steel":
		return "metal_steel"
	case "wood_light", "mat_wood_pine":
		return "wood"
	case "mat_plastic_rigid":
		return "plastic_rigid"
	case "mat_rock_granite":
		return "rock_granite"
	case "mat_glass":
		return "glass"
	case "mat_cloth":
		return "cloth"
	case "mat_ceramic", "ceramic":
		return "ceramic"
	default:
		return strings.TrimSpace(name)
	}
}

func baseMaterials() []MaterialType {
	return []MaterialType{
		{
			ID: "wood", DisplayName: "Pine Wood",
			Visual:   Visual{ShadingModel: "pbr_rough", Roughness: 0.85, Metallic: 0, Tint: [3]float32{0.76, 0.60, 0.42}},
			Physics:  Physics{Density: 500, Friction: 0.6, Restitution: 0.15, PenetrationResistance: 20},
			Gameplay: Gameplay{FuelValue: 120, IgnitionTempC: 300, CraftingTags: []string{"wood", "plank", "combustible"}, ImpactSoundTag: "sfx_impact_wood"},
		},
		{
			ID: "metal_steel", DisplayName: "Structural Steel",
			Visual:   Visual{ShadingModel: "pbr_metallic", Roughness: 0.35, Metallic: 0.95, Tint: [3]float32{0.8, 0.82, 0.85}},
			Physics:  Physics{Density: 7850, Friction: 0.4, Restitution: 0.05, PenetrationResistance: 150},
			Gameplay: Gameplay{FuelValue: 0, CraftingTags: []string{"metal", "hard_tool_source", "reinforcement"}, ImpactSoundTag: "sfx_impact_metal"},
		},
		{
			ID: "plastic_rigid", DisplayName: "Hard Plastic",
			Visual:   Visual{ShadingModel: "pbr_smooth", Roughness: 0.4, Metallic: 0.05, Tint: [3]float32{0.9, 0.9, 0.9}},
			Physics:  Physics{Density: 1050, Friction: 0.35, Restitution: 0.3, PenetrationResistance: 10},
			Gameplay: Gameplay{FuelValue: 60, IgnitionTempC: 250, Waterproof: true, CraftingTags: []string{"plastic", "handle_material", "insulator"}, ImpactSoundTag: "sfx_impact_plastic"},
		},
		{
			ID: "rock_granite", DisplayName: "Granite Rock",
			Visual:   Visual{ShadingModel: "pbr_rough", Roughness: 0.95, Metallic: 0, Tint: [3]float32{0.55, 0.55, 0.58}},
			Physics:  Physics{Density: 2700, Friction: 0.8, Restitution: 0.05, PenetrationResistance: 200},
			Gameplay: Gameplay{FuelValue: 0, CraftingTags: []string{"stone", "sharpening", "masonry", "blunt_weapon"}, ImpactSoundTag: "sfx_impact_stone"},
		},
		{
			ID: "glass", DisplayName: "Borosilicate Glass",
			Visual:   Visual{ShadingModel: "pbr_smooth", Roughness: 0.08, Metallic: 0.1, Tint: [3]float32{0.75, 0.9, 0.95}},
			Physics:  Physics{Density: 2230, Friction: 0.25, Restitution: 0.1, PenetrationResistance: 5},
			Gameplay: Gameplay{FuelValue: 0, CraftingTags: []string{"glass", "container", "transparent"}, ImpactSoundTag: "sfx_impact_glass"},
		},
		{
			ID: "cloth", DisplayName: "Woven Cloth",
			Visual:   Visual{ShadingModel: "pbr_rough", Roughness: 0.95, Metallic: 0, Tint: [3]float32{0.7, 0.35, 0.3}},
			Physics:  Physics{Density: 250, Friction: 0.7, Restitution: 0.02, PenetrationResistance: 2},
			Gameplay: Gameplay{FuelValue: 80, IgnitionTempC: 220, CraftingTags: []string{"cloth", "fiber", "combustible"}, ImpactSoundTag: "sfx_impact_cloth"},
		},
		{
			ID: "ceramic", DisplayName: "Ceramic",
			Visual:   Visual{ShadingModel: "pbr_smooth", Roughness: 0.25, Metallic: 0.05, Tint: [3]float32{0.86, 0.83, 0.78}},
			Physics:  Physics{Density: 2400, Friction: 0.45, Restitution: 0.12, PenetrationResistance: 12},
			Gameplay: Gameplay{FuelValue: 0, CraftingTags: []string{"ceramic", "brittle", "container"}, ImpactSoundTag: "sfx_impact_ceramic"},
		},
	}
}
