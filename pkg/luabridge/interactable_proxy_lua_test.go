package luabridge

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/pkg/interaction"
	lua "github.com/yuin/gopher-lua"
)

func TestLuaInteractableProxyForwardsContext(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	scene := engine.NewBaseScene("lua_proxy_context")
	lamp := engine.NewGameObject("lamp_proxy_test", "Proxy Lamp")
	lamp.EnsureTransform().SetPosition(engine.NewVector3(0, 1, -3))
	shade := engine.NewGameObject("lamp_proxy_shade", "Proxy Shade")
	lamp.AddChild(shade)
	scene.AddObject(lamp)
	actor := engine.NewGameObject("player_proxy_test", "Player")

	pushGameObject(b.L, lamp)
	b.L.SetGlobal("lamp", b.L.Get(-1))
	b.L.Pop(1)
	pushGameObject(b.L, shade)
	b.L.SetGlobal("shade", b.L.Get(-1))
	b.L.Pop(1)
	pushGameObject(b.L, actor)
	b.L.SetGlobal("actor", b.L.Get(-1))
	b.L.Pop(1)

	script := `
interact_calls = 0
interact_context_name = ""
interact_context_id = 0
interact_context_initiator = 0

TestInteract = Component("TestInteract", {}, { Interact = { "string", "GameObject", "table" } })
function TestInteract:Interact(target, actor, context)
	interact_calls = interact_calls + 1
	interact_context_name = context.hit_entity_name
	interact_context_id = context.hit_entity_id
	interact_context_initiator = context.initiator_id
end

local ic = lamp:AddInteractive("Proxy Lamp", false)
ic:SetDefaultVerb(InteractionVerb.ToggleState, "Toggle Lamp", "Interact")
lamp:AddComponent(TestInteract, {})
shade:AddComponent(InteractableProxy, { target_id = "lamp_proxy_test", highlight_on_focus = true })
`
	if err := b.L.DoString(script); err != nil {
		t.Fatalf("Lua script failed: %v", err)
	}

	ctrl := interaction.NewController(nil, scene)
	ctrl.Actor = actor
	b.BindInteractionController(ctrl)
	ctrl.SetHoverTargetDirectly(shade)
	ctrl.OnInteractPressed()
	res, err := ctrl.OnInteractReleased(interaction.CameraPose{Origin: engine.NewVector3(0, 1, 0), Forward: engine.NewVector3(0, 0, -1)})
	if err != nil || !res.Executed {
		t.Fatalf("expected proxy Interact dispatch, got res=%+v err=%v", res, err)
	}
	if got := b.L.GetGlobal("interact_calls").String(); got != "1" {
		t.Fatalf("expected one Interact call, got %s", got)
	}
	if got := b.L.GetGlobal("interact_context_name").String(); got != "Proxy Shade" {
		t.Fatalf("expected context hit_entity_name 'Proxy Shade', got %q", got)
	}
	if got := b.L.GetGlobal("interact_context_id").String(); got == "0" || got == "" {
		t.Fatalf("expected non-zero context hit_entity_id, got %q", got)
	}
	if got := b.L.GetGlobal("interact_context_initiator").String(); got != lua.LNumber(actor.EntityID()).String() {
		t.Fatalf("expected initiator id %d, got %q", actor.EntityID(), got)
	}
}
