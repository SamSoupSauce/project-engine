package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func newKitchenSinkTestScene(t *testing.T) (*LuaBridge, *engine.BaseScene, *spatial.PhysicsWorld, engine.ResolvedWorkspacePaths) {
	t.Helper()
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
	bridge := NewLuaBridge()
	bridge.SetWorkspacePaths(paths)
	scene := engine.NewBaseScene("test")
	bridge.BindScene(scene)
	bridge.PrefabEditor().SetPhysicsWorld(world)
	return bridge, scene, world, paths
}

func TestDynamicKitchenSinkSpawnsEveryRuntimeProp(t *testing.T) {
	bridge, scene, world, paths := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	if _, err := bridge.Execute("SpawnScene()"); err != nil {
		t.Fatalf("spawn scene: %v", err)
	}
	if lights := scene.CollectLights(); len(lights) == 0 {
		t.Fatal("kitchen sink produced no active render lights")
	}

	for _, id := range []string{
		"rainbow_cube",
		"kitchen_toaster",
		"lamp_ceramic",
		"nightstand_drawer",
		"side_table_demo",
		"hinged_cabinet",
		"breakable_assembly",
		"desk_lamp",
	} {
		if obj := scene.FindByID(id); obj == nil {
			t.Errorf("runtime prop %q was not spawned", id)
		}
	}

	door := scene.FindByName("Cabinet Door")
	if door == nil {
		t.Fatal("cabinet door was not spawned")
	}
	doorConstraint, _ := door.GetComponent(componentReflectType("Constraint")).(*components.ConstraintComponent)
	if doorConstraint == nil || doorConstraint.Joint == nil {
		t.Fatal("cabinet door has no attached hinge constraint")
	}
	if doorConstraint.Kind != spatial.JointHinge {
		t.Fatalf("cabinet door constraint kind = %v, want hinge", doorConstraint.Kind)
	}

	panel := scene.FindByName("Breakable Panel")
	if panel == nil {
		t.Fatal("breakable panel was not spawned")
	}
	panelConstraint, _ := panel.GetComponent(componentReflectType("Constraint")).(*components.ConstraintComponent)
	if panelConstraint == nil || panelConstraint.Joint == nil {
		t.Fatal("breakable panel has no attached slider constraint")
	}
	if panelConstraint.BreakForce <= 0 {
		t.Fatalf("breakable panel break force = %v, want > 0", panelConstraint.BreakForce)
	}

	deskLamp := scene.FindByID("desk_lamp")
	if deskLamp == nil {
		t.Fatal("desk lamp was not spawned")
	}
	hasLight := false
	for _, child := range deskLamp.Children {
		if child.GetComponent(componentReflectType("PointLight")) != nil {
			hasLight = true
		}
	}
	if !hasLight {
		t.Fatal("desk lamp has no parented point light")
	}
	if _, err := bridge.Execute("ToggleDeskLamp()"); err != nil {
		t.Fatalf("ToggleDeskLamp failed: %v", err)
	}
}

func TestDynamicKitchenSinkClearAndReload(t *testing.T) {
	bridge, scene, world, paths := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "kitchen_sink.lua")); err != nil {
		t.Fatalf("load scene script: %v", err)
	}
	if _, err := bridge.Execute("SpawnScene()"); err != nil {
		t.Fatalf("spawn scene: %v", err)
	}
	if len(scene.Root.Children) == 0 {
		t.Fatal("scene has no runtime children after spawn")
	}
	if _, err := bridge.Execute("Engine.Clear()"); err != nil {
		t.Fatalf("clear scene: %v", err)
	}
	if len(scene.Root.Children) != 0 {
		t.Fatalf("scene still has %d children after clear", len(scene.Root.Children))
	}
	if _, err := bridge.Execute("SpawnScene()"); err != nil {
		t.Fatalf("respawn scene: %v", err)
	}
	if scene.FindByID("hinged_cabinet") == nil {
		t.Fatal("hinged cabinet missing after respawn")
	}
	if _, err := bridge.Execute("ReloadKitchenSink()"); err != nil {
		t.Fatalf("reload scene: %v", err)
	}
	if scene.FindByID("breakable_assembly") == nil {
		t.Fatal("breakable assembly missing after reload")
	}
}
