package luabridge

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func TestLuaFPSControllerWalksAndLooks(t *testing.T) {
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
	scene := engine.NewBaseScene("fps_dummy")
	bridge.BindScene(scene)
	bridge.PrefabEditor().SetPhysicsWorld(world)

	if err := bridge.L.DoFile(filepath.Join(paths.ScriptsDir, "scenes", "fps_dummy.lua")); err != nil {
		t.Fatalf("load fps_dummy: %v", err)
	}
	if _, err := bridge.Execute("SpawnScene()"); err != nil {
		t.Fatalf("spawn fps dummy: %v", err)
	}
	floor := engine.NewGameObject("test_floor", "Test Floor")
	floor.EnsureTransform().SetPosition(engine.NewVector3(0, -0.1, 0))
	floor.AddComponent(spatial.NewRigidBody("test_floor", world, engine.BodyStatic, spatial.BoxShapeDesc(20, 0.1, 20)))
	scene.AddObject(floor)
	scene.Init()
	defer scene.Unload()
	player := scene.FindByID("player")
	if player == nil {
		t.Fatal("FPS player was not spawned")
	}
	foundController := false
	for _, c := range player.Components {
		if lc, ok := c.(*LuaComponent); ok && lc.TypeName == "FPSController" {
			foundController = true
		}
	}
	if !foundController {
		t.Fatal("FPSController component was not attached")
	}
	foundCharacter := false
	for _, c := range player.Components {
		if _, ok := c.(*spatial.CharacterController); ok {
			foundCharacter = true
		}
	}
	if !foundCharacter {
		t.Fatal("CharacterController component was not attached")
	}
	if !scene.CameraManual {
		for _, rec := range bridge.GetScriptErrors() {
			t.Logf("script error: %+v", rec)
		}
		t.Fatalf("FPS controller did not take camera ownership; camera=%+v", scene.Camera)
	}

	start := player.GetTransformComponent().Value().Position
	if !bridge.DispatchInputKey("w", "press") {
		t.Fatal("OnInput was not dispatched")
	}
	for i := 0; i < 24; i++ {
		scene.Update(0.01)
		world.StepSimulation(0.01)
	}
	bridge.DispatchInputKey("w", "release")
	moved := player.GetTransformComponent().Value().Position
	if moved.Z >= start.Z {
		t.Fatalf("W did not move forward: start=%v end=%v", start, moved)
	}
	// A focus/capture transition can lose the release event; ResetInput must
	// clear the held movement state instead of leaving the player walking.
	bridge.DispatchInputKey("w", "press")
	bridge.ResetInput()
	if out, err := bridge.Execute("return tostring(FPS.keys.w)"); err != nil {
		t.Fatalf("read reset key state: %v", err)
	} else if out != "nil" {
		t.Fatalf("ResetInput left W held: %q", out)
	}

	beforeTarget := scene.Camera.Target
	if !bridge.DispatchMousePosition(100, 100) {
		t.Fatal("OnMouseMove was not dispatched")
	}
	bridge.DispatchMousePosition(120, 100)
	afterTarget := scene.Camera.Target
	if afterTarget == beforeTarget {
		for _, rec := range bridge.GetScriptErrors() {
			t.Logf("script error: %+v", rec)
		}
		t.Fatalf("mouse look did not rotate camera: before=%v after=%v", beforeTarget, afterTarget)
	}

	if _, err := bridge.Execute("Engine.SetCameraTarget(0, 0, 0)"); err != nil {
		t.Fatalf("camera API: %v", err)
	}

	// Removing the only support surface must let the character fall instead of
	// snapping back to a hardcoded floor height.
	beforeDrop := player.GetTransformComponent().Value().Position
	if _, err := bridge.Execute("Engine.DestroyGameObject('test_floor')"); err != nil {
		t.Fatalf("destroy floor: %v", err)
	}
	for i := 0; i < 60; i++ {
		world.StepSimulation(0.01)
	}
	afterDrop := player.GetTransformComponent().Value().Position
	if afterDrop.Y >= beforeDrop.Y {
		t.Fatalf("character did not fall into void: before=%v after=%v", beforeDrop, afterDrop)
	}
}
