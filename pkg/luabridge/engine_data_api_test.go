package luabridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestLuaEngineReadJSONCreateAndDestroyGameObject(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "catalog.json")
	if err := os.WriteFile(jsonPath, []byte(`{"id":"lamp","shades":[{"id":"a","color":[0.1,0.2,0.3]}]}`), 0o644); err != nil {
		t.Fatalf("write json: %v", err)
	}

	bridge := NewLuaBridge()
	defer bridge.Close()
	bridge.SetWorkspacePaths(engine.ResolvedWorkspacePaths{RootDir: dir, AssetsDir: dir})
	scene := engine.NewBaseScene("test")
	bridge.BindScene(scene)

	script := `
local data = Engine.ReadJSON("catalog.json")
assert(data.id == "lamp", "json id")
assert(data.shades[1].id == "a", "json array")
json_id = data.shades[1].id

obj = Engine.CreateGameObject("Probe", { position = {2, 3, 4} })
assert(obj ~= nil, "create")
local child = Engine.CreateGameObject("ProbeChild", { position = {0, 1, 0} })
obj:AddChild(child)
local tr = obj:GetComponent("Transform")
local x, y, z = tr:GetPosition()
assert(math.abs(x-2) < 1e-5 and math.abs(y-3) < 1e-5 and math.abs(z-4) < 1e-5, "position")
`
	if err := bridge.L.DoString(script); err != nil {
		t.Fatalf("execute: %v", err)
	}
	if got := bridge.GetGameObject("Probe"); got == nil {
		t.Fatal("created object not registered")
	}
	if got := scene.FindByID("Probe"); got == nil {
		t.Fatal("created object not in scene")
	}
	if got := bridge.L.GetGlobal("json_id").String(); got != "a" {
		t.Fatalf("json read failed: %q", got)
	}

	if _, err := bridge.Execute("Engine.DestroyGameObject(obj)"); err != nil {
		t.Fatalf("destroy: %v", err)
	}
	if got := bridge.GetGameObject("Probe"); got != nil {
		t.Fatal("destroyed object still registered")
	}
	if got := bridge.GetGameObject("ProbeChild"); got != nil {
		t.Fatal("destroyed child still registered")
	}
	if got := scene.FindByID("Probe"); got != nil {
		t.Fatal("destroyed object still in scene")
	}
}
