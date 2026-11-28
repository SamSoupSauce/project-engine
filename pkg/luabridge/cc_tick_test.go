package luabridge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestCCDemoComponentPingPongRotation(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	if _, err := b.LoadScriptsDir(filepath.Join("..", "..", "scripts", "components")); err != nil {
		t.Fatalf("LoadScriptsDir: %v", err)
	}
	def := b.getCustomComponentDef("CC")
	if def == nil {
		t.Fatal("CC component not registered")
	}

	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("cc_demo", "CCDemo")
	tc := obj.EnsureTransform()
	obj.AddComponent(lc)

	ticks := func(n int) {
		for i := 0; i < n; i++ {
			obj.DispatchTick(10)
		}
	}

	ticks(100) // 1s at 45 deg/s -> 45 degrees
	if ry := tc.GetRotation().Y; ry < 44 || ry > 46 {
		t.Fatalf("expected ~45 degrees after 1s, got %.3f", ry)
	}

	ticks(300) // climb from 45 to the 180-degree limit
	if ry := tc.GetRotation().Y; ry < 179.9 || ry > 180.1 {
		t.Fatalf("expected 180-degree clamp, got %.3f", ry)
	}

	ticks(100) // reverse for 1s -> 135 degrees
	if ry := tc.GetRotation().Y; ry < 134 || ry > 136 {
		t.Fatalf("expected ~135 degrees after reversing, got %.3f", ry)
	}
}

func TestCCDemoComponentMissingTransformIsSafe(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()
	if _, err := b.LoadScriptsDir(filepath.Join("..", "..", "scripts", "components")); err != nil {
		t.Fatalf("LoadScriptsDir: %v", err)
	}
	def := b.getCustomComponentDef("CC")
	if def == nil {
		t.Fatal("CC component not registered")
	}
	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("cc_no_transform", "CCNoTransform")
	obj.AddComponent(lc)
	obj.DispatchTick(10) // must not error or panic without a Transform
}

func TestScriptComponentUpdateObserverOrdering(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	dir := t.TempDir()
	src := `
log = {}
function Update(self, sender, hookName, args)
	table.insert(log, "Update:" .. hookName .. ":" .. tostring(#args))
end
function Load(scene)
	table.insert(log, "LoadHook")
end
function Spawn(self, sender)
	table.insert(log, "SpawnHook")
end
`
	if err := os.WriteFile(filepath.Join(dir, "observer.lua"), []byte(src), 0o644); err != nil {
		t.Fatalf("write script: %v", err)
	}
	scene := engine.NewBaseScene("ObserverScene")
	obj := engine.NewGameObject("observer", "Observer")
	sc, err := NewScriptComponent(b, filepath.Join(dir, "observer.lua"))
	if err != nil {
		t.Fatalf("NewScriptComponent: %v", err)
	}
	obj.AddComponent(sc)
	scene.AddObject(obj)
	scene.Init()

	b.stateMu.Lock()
	b.L.SetGlobal("__obs_env", sc.Env())
	b.stateMu.Unlock()
	out, err := b.Execute(`return table.concat(__obs_env.log, "|")`)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	want := "Update:Load:1|LoadHook|Update:Spawn:0|SpawnHook"
	if out != want {
		t.Fatalf("log = %q, want %q", out, want)
	}
}
