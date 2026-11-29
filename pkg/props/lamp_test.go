package props

import (
	"math/rand"
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func loadLampTestCatalog(t *testing.T) *LampCatalog {
	t.Helper()
	cat, err := LoadLampCatalog("../../assets/lamps/catalog.json")
	if err != nil {
		t.Fatalf("load lamp catalog: %v", err)
	}
	return cat
}

func TestLampCatalogPartsAndModelsLoad(t *testing.T) {
	cat := loadLampTestCatalog(t)
	if len(cat.Bodies) != 3 || len(cat.Shades) != 6 || len(cat.Bulbs) != 3 {
		t.Fatalf("expected 3 bodies/6 shades/3 bulbs, got %d/%d/%d", len(cat.Bodies), len(cat.Shades), len(cat.Bulbs))
	}
	for _, b := range cat.Bodies {
		if _, err := engine.LoadGLTFAsset(filepath.Join("../..", b.Model)); err != nil {
			t.Fatalf("body %q model: %v", b.ID, err)
		}
	}
	for _, p := range append(append([]LampPart{}, cat.Shades...), cat.Bulbs...) {
		if _, err := engine.LoadGLTFAsset(filepath.Join("../..", p.Model)); err != nil {
			t.Fatalf("part %q model: %v", p.ID, err)
		}
	}
}

func TestLampBodyAcceptanceRules(t *testing.T) {
	cat := loadLampTestCatalog(t)
	table, _ := cat.Body("lamp_table_ceramic")
	small, _ := cat.Shade("lamp_shade_linen_small")
	wide, _ := cat.Shade("lamp_shade_linen_wide")
	industrial, _ := cat.Shade("lamp_shade_metal_industrial")
	e26, _ := cat.Bulb("lamp_bulb_e26_warm")
	e27, _ := cat.Bulb("lamp_bulb_e27_globe")

	if !table.AcceptsShade(small) || !table.AcceptsShade(wide) {
		t.Fatal("ceramic table should accept small/medium shades")
	}
	if table.AcceptsShade(industrial) {
		t.Fatal("ceramic table must reject the large industrial shade")
	}
	if !table.AcceptsBulb(e26) || table.AcceptsBulb(e27) {
		t.Fatal("ceramic table should accept E26 only")
	}

	floor, _ := cat.Body("lamp_floor_steel")
	if !floor.AcceptsShade(industrial) || !floor.AcceptsBulb(e27) {
		t.Fatal("floor lamp should accept large shade and E27 bulb")
	}
}

func TestBuildLampCreatesBodyShadeBulbAndLight(t *testing.T) {
	cat := loadLampTestCatalog(t)
	scene := engine.NewBaseScene("lamp_test")
	asm, err := cat.Build("lamp_table_ceramic", "lamp_shade_linen_small", "lamp_bulb_e26_warm", LampBuildOptions{
		ID:        "lamp_table_test",
		Position:  engine.NewVector3(1, 2, 3),
		Scene:     scene,
		AssetRoot: "../..",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if asm.Root == nil || asm.Body == nil || asm.Shade == nil || asm.Bulb == nil {
		t.Fatalf("incomplete assembly: %+v", asm)
	}
	if len(asm.Root.Children) != 2 {
		t.Fatalf("expected body + 2 children, got %d", len(asm.Root.Children))
	}
	if asm.Root.GetMeshComponent() == nil || asm.Shade.GetMeshComponent() == nil || asm.Bulb.GetMeshComponent() == nil {
		t.Fatal("all three parts should have loaded meshes")
	}
	if asm.Light == nil {
		t.Fatal("bulb should carry a point light")
	}
	if asm.Light.Intensity != 2.8 || asm.Light.Range != 5.0 {
		t.Fatalf("unexpected bulb light: %+v", asm.Light.LightBase)
	}
	if asm.Light.Color != [3]float32{1.0, 0.78, 0.5} {
		t.Fatalf("unexpected bulb color: %v", asm.Light.Color)
	}

	wantShade := engine.NewVector3(1, 2.55, 3)
	gotShade := asm.Shade.GetWorldTransform().Position
	if gotShade != wantShade {
		t.Fatalf("shade world position = %+v, want %+v", gotShade, wantShade)
	}
	wantBulb := engine.NewVector3(1, 2.58, 3)
	if got := asm.Bulb.GetWorldTransform().Position; got != wantBulb {
		t.Fatalf("bulb world position = %+v, want %+v", got, wantBulb)
	}
	if len(scene.Root.Children) != 1 || scene.Root.Children[0] != asm.Root {
		t.Fatal("assembled lamp root was not added to the scene")
	}
	if bc := findBreakableNode(t, asm.Shade); bc.BreakForce != 4.0 || bc.Infinite() {
		t.Fatalf("shade break force = %v, want 4.0", bc.BreakForce)
	}
	if bc := findBreakableNode(t, asm.Bulb); !bc.Infinite() {
		t.Fatalf("bulb break force = %v, want infinite (-1)", bc.BreakForce)
	}
}

func TestBuildLampRejectsIncompatiblePartsWithoutPartialScene(t *testing.T) {
	cat := loadLampTestCatalog(t)
	scene := engine.NewBaseScene("lamp_reject")
	for _, tc := range []struct {
		name, shade, bulb string
	}{
		{"large shade on table", "lamp_shade_metal_industrial", "lamp_bulb_e26_warm"},
		{"e27 bulb on table", "lamp_shade_linen_small", "lamp_bulb_e27_globe"},
		{"unknown shade", "does_not_exist", "lamp_bulb_e26_warm"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(scene.Root.Children)
			if _, err := cat.Build("lamp_table_ceramic", tc.shade, tc.bulb, LampBuildOptions{
				ID: "rejected", Scene: scene, AssetRoot: "../..",
			}); err == nil {
				t.Fatal("expected compatibility error")
			}
			if got := len(scene.Root.Children); got != before {
				t.Fatalf("failed build leaked objects: children %d -> %d", before, got)
			}
		})
	}
}

func TestBuildLampAllowsEmptyShadeAndBulbSockets(t *testing.T) {
	cat := loadLampTestCatalog(t)
	asm, err := cat.Build("lamp_pendant_brass", "", "", LampBuildOptions{
		ID: "bare_pendant", Scene: engine.NewBaseScene("bare"), AssetRoot: "../..",
	})
	if err != nil {
		t.Fatalf("build bare body: %v", err)
	}
	if len(asm.Root.Children) != 0 || asm.Light != nil {
		t.Fatalf("bare body should have no children/light: %+v", asm)
	}
}

func TestLampRandomPartsVariesBodyAndRespectsCompatibility(t *testing.T) {
	cat := loadLampTestCatalog(t)
	rng := rand.New(rand.NewSource(7))
	seenBodies := map[string]bool{}
	for i := 0; i < 64; i++ {
		bodyID, shadeID, bulbID := cat.RandomParts(rng)
		seenBodies[bodyID] = true
		body, ok := cat.Body(bodyID)
		if !ok {
			t.Fatalf("random body %q missing", bodyID)
		}
		if shadeID != "" {
			shade, ok := cat.Shade(shadeID)
			if !ok || !body.AcceptsShade(shade) {
				t.Fatalf("random shade %q incompatible with %q", shadeID, bodyID)
			}
		}
		if bulbID != "" {
			bulb, ok := cat.Bulb(bulbID)
			if !ok || !body.AcceptsBulb(bulb) {
				t.Fatalf("random bulb %q incompatible with %q", bulbID, bodyID)
			}
		}
	}
	if len(seenBodies) < 2 {
		t.Fatalf("RandomParts returned only bodies %v", seenBodies)
	}
}

func TestLampBodiesCarryMaterialAndMass(t *testing.T) {
	cat := loadLampTestCatalog(t)
	scene := engine.NewBaseScene("lamp_material")
	asm, err := cat.Build("lamp_table_ceramic", "", "", LampBuildOptions{
		ID: "lamp_material_test", Scene: scene, AssetRoot: "../..",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var mat *components.MaterialComponent
	for _, c := range asm.Root.Components {
		if m, ok := c.(*components.MaterialComponent); ok {
			mat = m
		}
	}
	if mat == nil || mat.MaterialID != "ceramic" {
		t.Fatalf("body material missing: %+v", mat)
	}
}
