package main

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestSpawnRandomLampReplacesPrevious(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	_, paths, err := engine.LoadWorkspaceConfig(repoRoot, true, "")
	if err != nil {
		t.Fatalf("LoadWorkspaceConfig failed: %v", err)
	}
	scene := newKitchenSinkDemoScene(nil, paths)
	defer scene.Unload()
	scene.Init()

	scene.SpawnRandomLamp()
	if got := len(scene.procLamps); got != 1 {
		t.Fatalf("first spawn created %d lamps, want 1", got)
	}
	firstID := scene.procLamps[0].ID

	scene.SpawnRandomLamp()
	if got := len(scene.procLamps); got != 1 {
		t.Fatalf("second spawn created %d lamps, want 1", got)
	}
	if scene.FindByID(firstID) != nil {
		t.Fatalf("old procedural lamp %q still exists in scene", firstID)
	}
	if _, ok := scene.propObjects[firstID]; ok {
		t.Fatalf("old procedural lamp %q still indexed in propObjects", firstID)
	}
	for _, obj := range scene.procLamps {
		if scene.FindByID(obj.ID) != obj {
			t.Fatalf("new procedural lamp %q missing from scene", obj.ID)
		}
		if scene.propObjects[obj.ID] != obj {
			t.Fatalf("new procedural lamp %q missing from propObjects", obj.ID)
		}
	}
}
