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
	for i := 0; i < 12; i++ {
		scene.Update(0.01)
	}
	bridge.DispatchInputKey("w", "release")
	moved := player.GetTransformComponent().Value().Position
	if moved.Z >= start.Z {
		t.Fatalf("W did not move forward: start=%v end=%v", start, moved)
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
}
