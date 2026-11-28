package main

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestSpawnSevenRandomLampsReplacesPreviousBatch(t *testing.T) {
	repoRoot := filepath.Clean(filepath.Join("..", ".."))
	_, paths, err := engine.LoadWorkspaceConfig(repoRoot, true, "")
	if err != nil {
		t.Fatalf("LoadWorkspaceConfig failed: %v", err)
	}
	scene := newKitchenSinkDemoScene(nil, paths)
	defer scene.Unload()
	scene.Init()

	scene.SpawnSevenRandomLamps()
	if got := len(scene.procLamps); got != 7 {
		t.Fatalf("first spawn created %d lamps, want 7", got)
	}
	firstIDs := make([]string, 0, len(scene.procLamps))
	for _, obj := range scene.procLamps {
		if obj == nil {
			t.Fatal("nil procedural lamp")
		}
		firstIDs = append(firstIDs, obj.ID)
	}

	scene.SpawnSevenRandomLamps()
	if got := len(scene.procLamps); got != 7 {
		t.Fatalf("second spawn created %d lamps, want 7", got)
	}
	for _, id := range firstIDs {
		if scene.FindByID(id) != nil {
			t.Fatalf("old procedural lamp %q still exists in scene", id)
		}
		if _, ok := scene.propObjects[id]; ok {
			t.Fatalf("old procedural lamp %q still indexed in propObjects", id)
		}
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
