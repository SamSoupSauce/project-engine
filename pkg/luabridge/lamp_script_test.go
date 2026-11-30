package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func TestLampJSONLuaDefinitionSpawnsParts(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	paths := engine.ResolvedWorkspacePaths{
		RootDir:    root,
		AssetsDir:  filepath.Join(root, "assets"),
		ScriptsDir: filepath.Join(root, "scripts"),
		PrefabsDir: filepath.Join(root, "prefabs"),
	}
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("world: %v", err)
	}
	defer world.Destroy()

	bridge := NewLuaBridge()
	defer bridge.Close()
	bridge.SetWorkspacePaths(paths)
	scene := engine.NewBaseScene("test")
	bridge.BindScene(scene)
	bridge.PrefabEditor().SetPhysicsWorld(world)

	if err := bridge.L.DoFile(filepath.Join(root, "scripts", "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	if _, err := bridge.Execute("SpawnLamps()"); err != nil {
		t.Fatalf("spawn lamps: %v", err)
	}

	body := scene.FindByName("Ceramic Table Lamp Body")
	if body == nil {
		t.Fatal("table lamp body was not spawned")
	}
	if len(body.Children) < 2 {
		t.Fatalf("table lamp has %d children, want shade+bulb", len(body.Children))
	}
	hasShade, hasBulbLight := false, false
	var shadeMat *components.MaterialComponent
	for _, child := range body.Children {
		for _, c := range child.Components {
			switch comp := c.(type) {
			case *components.MaterialComponent:
				if comp.HasAlpha || shadeMat == nil {
					shadeMat = comp
				}
				if comp.HasAlpha {
					hasShade = true
				}
			case *components.PointLightComponent:
				hasBulbLight = true
				if comp.Owner != child {
					t.Errorf("bulb light owner = %v, want child %s", comp.Owner, child.ID)
				}
				pos := comp.LightData().Position
				want := child.GetWorldTransform().Position
				if pos != want {
					t.Errorf("light position = %v, want %v", pos, want)
				}
			}
		}
	}
	if !hasShade || !hasBulbLight {
		t.Fatalf("lamp children missing shade/bulb components (shade=%v bulb=%v)", hasShade, hasBulbLight)
	}
	if shadeMat == nil {
		t.Fatal("lamp shade material was not resolved")
	}
	if alpha, transmission, twoSided := shadeMat.RenderAlpha(); alpha >= 0.999 || transmission <= 0 || !twoSided {
		t.Fatalf("shade is not translucent/two-sided: alpha=%v transmission=%v twoSided=%v", alpha, transmission, twoSided)
	}
	for _, child := range body.Children {
		if light, ok := child.GetComponent(componentReflectType("PointLight")).(*components.PointLightComponent); ok && light != nil {
			before := light.LightData().Position
			tc := body.GetTransformComponent()
			base := tc.Value().Position
			tc.SetPosition(engine.NewVector3(base.X+1.0, base.Y, base.Z))
			after := light.LightData().Position
			if after.X == before.X {
				t.Fatalf("parented light did not follow owner transform: before=%v after=%v", before, after)
			}
			tc.SetPosition(base)
			break
		}
	}

	if _, err := bridge.Execute("SpawnRandomLamp()"); err != nil {
		t.Fatalf("spawn random lamp: %v", err)
	}
	counts := map[string]int{}
	var walk func(*engine.GameObject)
	walk = func(obj *engine.GameObject) {
		if obj == nil {
			return
		}
		counts[obj.Name]++
		for _, child := range obj.Children {
			walk(child)
		}
	}
	walk(scene.Root)
	if counts["Brass Pendant Lamp Body"] != 2 {
		t.Fatalf("random lamp should be ceiling-mounted; pendant bodies=%d, counts=%v", counts["Brass Pendant Lamp Body"], counts)
	}
	if counts["Ceramic Table Lamp Body"] != 1 || counts["Steel Floor Lamp Body"] != 1 {
		t.Fatalf("random lamp spawned a non-ceiling body; counts=%v", counts)
	}
}
