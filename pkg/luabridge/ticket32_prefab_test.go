package luabridge

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func TestTicket32PrefabAttachesLightsAndMaterial(t *testing.T) {
	spec := engine.PrefabSpec{
		Name: "lit_mug",
		Components: []engine.PrefabComponentData{
			{Name: "Transform", Details: map[string]any{"position": []any{1.0, 2.0, 3.0}}},
			{Name: "Material", Details: map[string]any{"material_id": "ceramic"}},
			{Name: "PointLight", Details: map[string]any{
				"color": []any{1.0, 0.5, 0.25}, "intensity": 2.5, "range": 8.0, "enabled": true,
			}},
			{Name: "SpotLight", Details: map[string]any{
				"color": []any{0.25, 0.5, 1.0}, "intensity": 3.5, "range": 12.0,
				"inner_cone_angle": 15.0, "outer_cone_angle": 30.0,
				"direction": []any{0.0, -1.0, 0.0},
			}},
		},
	}
	svc := &PrefabService{}
	obj, err := svc.instantiateSpecRecursive(spec, PrefabSpawnOptions{ID: "lit_mug_1", Name: "Lit Mug"}, true)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	if obj == nil {
		t.Fatal("nil object")
	}

	var mc *components.MaterialComponent
	var pl *components.PointLightComponent
	var sl *components.SpotLightComponent
	for _, c := range obj.Components {
		switch v := c.(type) {
		case *components.MaterialComponent:
			mc = v
		case *components.PointLightComponent:
			pl = v
		case *components.SpotLightComponent:
			sl = v
		}
	}
	if mc == nil || mc.MaterialID != "ceramic" || mc.GetDensity() != 2400 {
		t.Fatalf("material not attached/resolved: %+v", mc)
	}
	if pl == nil || pl.Intensity != 2.5 || pl.Range != 8 || pl.Color[1] != 0.5 {
		t.Fatalf("point light not attached: %+v", pl)
	}
	if sl == nil || sl.InnerConeAngle != 15 || sl.OuterConeAngle != 30 || sl.Direction[1] != -1 {
		t.Fatalf("spot light not attached: %+v", sl)
	}

	raw := SerializeGameObjectJSON(obj)
	for _, want := range []string{`"name": "Material"`, `"material_id": "ceramic"`, `"name": "PointLight"`, `"name": "SpotLight"`, `"outer_cone_angle": 30`} {
		if !strings.Contains(raw, want) {
			t.Fatalf("serialized prefab missing %q:\n%s", want, raw)
		}
	}
}

func TestTicket32PrefabUnknownMaterialErrors(t *testing.T) {
	spec := engine.PrefabSpec{
		Name: "bad_mug",
		Components: []engine.PrefabComponentData{
			{Name: "Transform"},
			{Name: "Material", Details: map[string]any{"material_id": "unobtanium"}},
		},
	}
	svc := &PrefabService{}
	if _, err := svc.instantiateSpecRecursive(spec, PrefabSpawnOptions{ID: "bad_1", Name: "Bad"}, true); err == nil {
		t.Fatal("expected unknown material error")
	}
}

func TestTicket32PrefabRoundTripPreservesLightDetails(t *testing.T) {
	pl := components.NewPointLightComponent()
	pl.SetColor(0.1, 0.2, 0.3)
	pl.SetIntensity(7)
	pl.Range = 4
	pl.CastShadows = true

	summary := buildComponentSummaryJSON(pl)
	raw, err := json.Marshal(summary.Details)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var details map[string]any
	if err := json.Unmarshal(raw, &details); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	spec := engine.PrefabSpec{Name: "rt", Components: []engine.PrefabComponentData{
		{Name: "Transform"},
		{Name: "PointLight", Details: details},
	}}
	svc := &PrefabService{}
	obj, err := svc.instantiateSpecRecursive(spec, PrefabSpawnOptions{ID: "rt_1", Name: "RT"}, true)
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	for _, c := range obj.Components {
		if got, ok := c.(*components.PointLightComponent); ok {
			if got.Intensity != 7 || got.Range != 4 || got.Color[2] != 0.3 || !got.CastShadows {
				t.Fatalf("round-trip mismatch: %+v", got)
			}
			return
		}
	}
	t.Fatal("point light missing after round-trip")
}
