package luabridge

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func writeTicket16Script(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return filepath.ToSlash(path)
}

func TestTicket16AddScriptContainerDispatchAndConfig(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()
	console := NewConsole(bridge)

	scene := engine.NewBaseScene("ScriptContainerTest")
	bridge.BindScene(scene)

	crate := engine.NewGameObject("crate_01", "Crate")
	torch := engine.NewGameObject("torch_01", "Torch")
	scene.AddObject(crate)
	scene.AddObject(torch)
	bridge.RegisterGameObject("crate", crate)
	bridge.RegisterGameObject("torch", torch)
	scene.Init()

	dir := t.TempDir()
	destructible := writeTicket16Script(t, dir, "destructible.lua", `
local Destructible = {}

function Destructible:Init(entity, config)
    self.hp = config.hp
    self.initialized = true
    Stats.a_init = 1
    Stats.a_entity = entity:GetID()
    Stats.a_self_ok = (self ~= nil)
    Stats.a_hp = self.hp
end

function Destructible:OnBreak(entity, point)
    Stats.a_count = (Stats.a_count or 0) + 1
    Stats.a_break_entity = entity:GetID()
    Stats.a_point = point
end

function Destructible:Tick(dtMs)
    Stats.a_ticks = (Stats.a_ticks or 0) + 1
    Stats.a_dt = dtMs
end

return Destructible
`)
	listener := writeTicket16Script(t, dir, "listener.lua", `
local Listener = {}

function Listener:Init(entity, config)
    Stats.b_init = (config ~= nil) and "table" or "nil"
    Stats.b_hp_is_nil = (self.hp == nil)
end

function Listener:OnBreak(entity, point)
    Stats.b_count = (Stats.b_count or 0) + 1
end

function Listener:Tick(dtMs)
    Stats.b_ticks = (Stats.b_ticks or 0) + 1
end

return Listener
`)

	out := console.ExecuteCommand(`
		Stats = { a_count = 0, b_count = 0 }
		crate = pick("crate")
		torch = pick("torch")
		local a = crate:AddScript("` + destructible + `", { hp = 7 })
		local b = crate:AddScript("` + listener + `")
		assert(a:GetScriptPath() ~= nil, "AddScript must return a ScriptComponent")
		assert(b:GetScriptPath() ~= nil, "AddScript must return a ScriptComponent")
		return "attached"
	`)
	if strings.Contains(out, "Error:") {
		t.Fatalf("unexpected AddScript error: %s", out)
	}
	if out != "attached" {
		t.Fatalf("unexpected AddScript result: %q", out)
	}

	container, ok := crate.GetComponent(reflect.TypeOf((*ScriptContainerComponent)(nil))).(*ScriptContainerComponent)
	if !ok || container == nil {
		t.Fatalf("expected one ScriptContainerComponent on the entity")
	}
	if got := len(container.Scripts()); got != 2 {
		t.Fatalf("expected 2 attached scripts, got %d", got)
	}

	verify := console.ExecuteCommand(`
		assert(Stats.a_init == 1, "destructible init hook did not run")
		assert(Stats.a_entity == "crate_01", "init must receive the owning entity, got " .. tostring(Stats.a_entity))
		assert(Stats.a_self_ok == true, "init must receive the script instance as self")
		assert(Stats.a_hp == 7, "init must receive the config table, got hp=" .. tostring(Stats.a_hp))
		assert(Stats.b_init == "nil", "omitted config must arrive as nil")
		assert(Stats.b_hp_is_nil == true, "script instances must have isolated state")

		local invoked = crate:CallHook("OnBreak", "hit_point")
		assert(invoked == 2, "CallHook must dispatch to every attached script, got " .. tostring(invoked))
		assert(Stats.a_count == 1, "destructible OnBreak did not fire")
		assert(Stats.b_count == 1, "listener OnBreak did not fire")
		assert(Stats.a_break_entity == "crate_01", "OnBreak must receive the owning entity first")
		assert(Stats.a_point == "hit_point", "OnBreak must receive trailing arguments")

		return "ok"
	`)
	if verify != "ok" {
		t.Fatalf("script container verification failed: %s", verify)
	}

	crate.DispatchTick(16)
	crate.DispatchTick(16)

	tickVerify := console.ExecuteCommand(`
		assert(Stats.a_ticks == 2 and Stats.b_ticks == 2, "container must forward tick to every script")
		assert(Stats.a_dt == 16, "tick must receive dtMs")

		local ok = pcall(function() crate:AddScript("` + filepath.ToSlash(filepath.Join(dir, "missing.lua")) + `") end)
		assert(ok == false, "AddScript must error on a missing script")
		assert(crate:CallHook("OnBreak", "again") == 2, "failed AddScript must not attach a script")
		return "ok"
	`)
	if tickVerify != "ok" {
		t.Fatalf("script container tick verification failed: %s", tickVerify)
	}
}
