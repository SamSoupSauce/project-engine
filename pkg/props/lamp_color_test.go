package props

import (
	"math"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
)

func close3(a, b [3]float32) bool {
	return math.Abs(float64(a[0]-b[0])) < 1e-5 &&
		math.Abs(float64(a[1]-b[1])) < 1e-5 &&
		math.Abs(float64(a[2]-b[2])) < 1e-5
}

func TestLampShadeColorParameterAndOverride(t *testing.T) {
	cat := loadLampTestCatalog(t)
	shade, ok := cat.Shade("lamp_shade_drum_cream")
	if !ok || shade.Color == nil {
		t.Fatalf("drum shade/color missing: %+v", shade)
	}
	scene := engine.NewBaseScene("lamp_color")
	asm, err := cat.Build("lamp_table_ceramic", "lamp_shade_drum_cream", "lamp_bulb_e26_warm", LampBuildOptions{
		ID: "lamp_color_catalog", Scene: scene, AssetRoot: "../..",
	})
	if err != nil {
		t.Fatalf("catalog build: %v", err)
	}
	mc := shadeMaterial(t, asm)
	if got, _, _ := mc.RenderTint(); !close3(got, *shade.Color) {
		t.Fatalf("catalog shade tint = %v, want %v", got, *shade.Color)
	}

	override := [3]float32{0.2, 0.4, 0.8}
	asm2, err := cat.Build("lamp_table_ceramic", "lamp_shade_drum_cream", "lamp_bulb_e26_warm", LampBuildOptions{
		ID: "lamp_color_override", Scene: scene, AssetRoot: "../..", ShadeTint: &override,
	})
	if err != nil {
		t.Fatalf("override build: %v", err)
	}
	mc2 := shadeMaterial(t, asm2)
	if got, _, _ := mc2.RenderTint(); !close3(got, override) {
		t.Fatalf("override shade tint = %v, want %v", got, override)
	}
}

func shadeMaterial(t *testing.T, asm *LampAssembly) *components.MaterialComponent {
	t.Helper()
	if asm == nil || asm.Shade == nil {
		t.Fatal("lamp shade missing")
	}
	for _, c := range asm.Shade.Components {
		if mc, ok := c.(*components.MaterialComponent); ok {
			return mc
		}
	}
	t.Fatal("shade material component missing")
	return nil
}
