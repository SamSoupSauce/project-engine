package luabridge

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestLampShowcaseGroundsFloorLampVariesShadesAndHidesBulbs(t *testing.T) {
	bridge, scene, world, paths := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	if _, err := bridge.Execute("SpawnLamps()"); err != nil {
		t.Fatalf("spawn lamps: %v", err)
	}

	floor := scene.FindByName("Steel Floor Lamp Body")
	if floor == nil {
		t.Fatal("default floor lamp missing")
	}
	transform, ok := floor.GetComponent(componentReflectType("Transform")).(*engine.TransformComponent)
	if !ok || transform == nil {
		t.Fatal("floor lamp transform missing")
	}
	if math.Abs(float64(transform.GetPosition().Y)) > 0.01 {
		t.Fatalf("floor lamp body Y = %v, want grounded at 0", transform.GetPosition().Y)
	}

	shadeNames := []string{
		"Frosted Globe Shade",
		"Cream Drum Shade",
		"Black Cone Shade",
	}
	seen := map[string]bool{}
	for _, name := range shadeNames {
		if scene.FindByName(name) == nil {
			t.Fatalf("expected distinct default shade %q missing", name)
		}
		seen[name] = true
	}
	if len(seen) != len(shadeNames) {
		t.Fatalf("default shades are not distinct: %v", shadeNames)
	}

	for _, name := range []string{"Warm E26 Bulb", "Globe E27 Bulb", "Clear E26 Bulb"} {
		bulb := scene.FindByName(name)
		if bulb == nil {
			t.Fatalf("default bulb %q missing", name)
		}
		renderable, ok := bulb.GetComponent(componentReflectType("MeshRenderable")).(*engine.MeshRenderable)
		if !ok || renderable == nil {
			t.Fatalf("bulb %q renderable missing", name)
		}
		if renderable.Visible {
			t.Fatalf("bulb %q should be hidden; the shade supplies the halo", name)
		}
	}
}

func TestLampShadeAssetsAreHollowShellsWithCorrectNormals(t *testing.T) {
	names := []string{
		"lamp_shade_linen_small",
		"lamp_shade_linen_wide",
		"lamp_shade_metal_industrial",
		"lamp_shade_cone_black",
		"lamp_shade_drum_cream",
		"lamp_shade_globe_frosted",
	}
	for _, name := range names {
		asset, err := engine.LoadGLTFAsset(filepath.Join("..", "..", "assets", "models", "props", name+".gltf"))
		if err != nil {
			t.Fatalf("%s: load: %v", name, err)
		}
		if asset.TriangleCount() < 128 {
			t.Fatalf("%s: only %d triangles; shade should be a hollow shell, not one open sheet", name, asset.TriangleCount())
		}
		outer, inner := 0, 0
		for _, mesh := range asset.Meshes {
			for _, prim := range mesh.Primitives {
				if len(prim.Normals) != len(prim.Positions) {
					t.Fatalf("%s: position/normal count mismatch: %d/%d", name, len(prim.Positions), len(prim.Normals))
				}
				for i, n := range prim.Normals {
					if math.Abs(float64(n.X*n.X+n.Y*n.Y+n.Z*n.Z-1)) > 0.01 {
						t.Fatalf("%s: normal %d is not unit length: %+v", name, i, n)
					}
					p := prim.Positions[i]
					radial := n.X*p.X + n.Z*p.Z
					if radial > 0.01 {
						outer++
					} else if radial < -0.01 {
						inner++
					}
				}
			}
		}
		if outer == 0 || inner == 0 {
			t.Fatalf("%s: expected outward (%d) and inward (%d) shell normals", name, outer, inner)
		}
	}
}
