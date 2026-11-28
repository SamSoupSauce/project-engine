package luabridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

func loadComponentScript(t *testing.T, b *LuaBridge, name, src string) *LuaComponentDef {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name+".lua"), []byte(src), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	if _, err := b.LoadScriptsDir(dir); err != nil {
		t.Fatalf("LoadScriptsDir: %v", err)
	}
	def := b.getCustomComponentDef(name)
	if def == nil {
		t.Fatalf("component %q not registered", name)
	}
	return def
}

func TestLuaComponentTickHookUpperCamelCase(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	def := loadComponentScript(t, b, "Spinner", `
Spinner = Component("Spinner", { phase = 0 }, { ["Tick"] = { "number" } })
function Spinner:Tick(dtMs)
  self.phase = self.phase + dtMs
end
`)
	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("spinner", "Spinner")
	obj.AddComponent(lc)

	obj.DispatchTick(10)
	obj.DispatchTick(10)

	phase := lc.Fields.RawGetString("phase")
	num, ok := phase.(lua.LNumber)
	if !ok || float64(num) != 20 {
		t.Fatalf("expected phase 20 after two 10ms ticks, got %v (%T)", phase, phase)
	}
}

func TestLuaComponentUpdateObserverReceivesHookMetadataAndRunsFirst(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	def := loadComponentScript(t, b, "Probe", `
Probe = Component("Probe", { log = {} }, { ["Spawn"] = { "GameObject" } })
function Probe:Update(sender, hookName, args)
  table.insert(self.log, hookName .. ":" .. tostring(#args))
end
function Probe:Spawn(sender)
  table.insert(self.log, "SpawnHook")
end
`)
	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("probe", "Probe")
	sender := engine.NewGameObject("sender", "Sender")
	obj.AddComponent(lc)

	obj.DispatchSpawn(sender)

	logTable, ok := lc.Fields.RawGetString("log").(*lua.LTable)
	if !ok || logTable == nil {
		t.Fatal("probe log table missing")
	}
	var got []string
	logTable.ForEach(func(_, v lua.LValue) {
		got = append(got, v.String())
	})
	// Init fires on AddComponent, Spawn on DispatchSpawn. Update must precede each hook.
	want := []string{"Init:0", "Spawn:0", "SpawnHook"}
	if len(got) != len(want) {
		t.Fatalf("log = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("log[%d] = %q, want %q (full log %v)", i, got[i], want[i], got)
		}
	}
}

func TestLuaComponentUpdateErrorDoesNotBlockPrimaryHook(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	def := loadComponentScript(t, b, "Fragile", `
Fragile = Component("Fragile", { spawned = false }, { ["Spawn"] = { "GameObject" } })
function Fragile:Update(sender, hookName, args)
  error("observer boom")
end
function Fragile:Spawn(sender)
  self.spawned = true
end
`)
	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("fragile", "Fragile")
	sender := engine.NewGameObject("sender", "Sender")
	obj.AddComponent(lc)

	obj.DispatchSpawn(sender)

	if v := lc.Fields.RawGetString("spawned"); !lua.LVAsBool(v) {
		t.Fatalf("Spawn hook must run even when Update errors, spawned=%v", v)
	}
	found := false
	for _, rec := range b.GetScriptErrors() {
		if strings.Contains(rec.Hook, "Update->Spawn") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected an Update->Spawn error record, got %+v", b.GetScriptErrors())
	}
}

func TestLuaComponentTickDoesNotDispatchUpdate(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()
	console := NewConsole(b)

	def := loadComponentScript(t, b, "Quiet", `
Quiet = Component("Quiet", { updates = 0, ticks = 0 }, { ["Tick"] = { "number" } })
function Quiet:Update(sender, hookName, args)
  self.updates = self.updates + 1
end
function Quiet:Tick(dtMs)
  self.ticks = self.ticks + 1
end
`)
	lc := b.newLuaComponent(def, nil)
	obj := engine.NewGameObject("quiet", "Quiet")
	obj.AddComponent(lc)
	b.RegisterGameObject("quiet", obj)
	console.PickObject(obj)
	// AddComponent fires Init, which legitimately dispatches Update once.
	lc.Fields.RawSetString("updates", lua.LNumber(0))

	obj.DispatchTick(10)
	obj.DispatchTick(10)

	updates := lc.Fields.RawGetString("updates")
	ticks := lc.Fields.RawGetString("ticks")
	if num, ok := updates.(lua.LNumber); !ok || float64(num) != 0 {
		t.Fatalf("Tick must not dispatch Update, updates=%v", updates)
	}
	if num, ok := ticks.(lua.LNumber); !ok || float64(num) != 2 {
		t.Fatalf("expected 2 ticks, got %v", ticks)
	}
}
