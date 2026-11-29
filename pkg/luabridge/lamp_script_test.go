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
	for _, child := range body.Children {
		for _, c := range child.Components {
			switch c.(type) {
			case *components.MaterialComponent:
				hasShade = true
			case *components.PointLightComponent:
				hasBulbLight = true
			}
		}
	}
	if !hasShade || !hasBulbLight {
		t.Fatalf("lamp children missing shade/bulb components (shade=%v bulb=%v)", hasShade, hasBulbLight)
	}
}
