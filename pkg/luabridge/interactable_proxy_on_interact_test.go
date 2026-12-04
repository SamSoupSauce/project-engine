package luabridge

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/pkg/interaction"
	lua "github.com/yuin/gopher-lua"
)

func TestLuaOnInteractProxyInterceptsAndFallsThrough(t *testing.T) {
	b := NewLuaBridge()
	defer b.Close()

	scene := engine.NewBaseScene("lua_proxy_hook")
	host := engine.NewGameObject("proxy_hook_lamp", "Proxy Hook Lamp")
	child := engine.NewGameObject("proxy_hook_shade", "Proxy Hook Shade")
	host.AddChild(child)
	scene.AddObject(host)
	actor := engine.NewGameObject("proxy_hook_player", "Player")

	pushGameObject(b.L, host)
	b.L.SetGlobal("host_lamp", b.L.Get(-1))
	b.L.Pop(1)
	pushGameObject(b.L, child)
	b.L.SetGlobal("host_shade", b.L.Get(-1))
	b.L.Pop(1)
	pushGameObject(b.L, actor)
	b.L.SetGlobal("host_actor", b.L.Get(-1))
	b.L.Pop(1)

	script := `
proxy_calls = 0
host_calls = 0
proxy_target = ""
proxy_context_name = ""
proxy_handled = true

ProxyHandler = Component("ProxyHandler", {}, {
	OnInteractProxy = { "GameObject", "GameObject", "table" },
})
function ProxyHandler:OnInteractProxy(target, actor, context)
	proxy_calls = proxy_calls + 1
	proxy_target = target and target.id or ""
	proxy_context_name = context and context.hit_entity_name or ""
	return proxy_handled
end

HostHandler = Component("HostHandler", {}, {
	Interact = { "string", "GameObject", "table" },
})
function HostHandler:Interact(target, actor, context)
	host_calls = host_calls + 1
end

local ic = host_lamp:AddInteractive("Proxy Hook Lamp", false)
ic:SetDefaultVerb(InteractionVerb.ToggleState, "Toggle", "Interact")
host_lamp:AddComponent(HostHandler, {})
host_shade:AddComponent(ProxyHandler, {})
host_shade:AddComponent(InteractableProxy, { target_id = "proxy_hook_lamp", highlight_on_focus = true })
`
	if err := b.L.DoString(script); err != nil {
		t.Fatalf("Lua script failed: %v", err)
	}

	ctrl := interaction.NewController(nil, scene)
	ctrl.Actor = actor
	b.BindInteractionController(ctrl)
	ctrl.SetHoverTargetDirectly(child)

	ctrl.OnInteractPressed()
	if res, err := ctrl.OnInteractReleased(interaction.CameraPose{}); err != nil || !res.Executed {
		t.Fatalf("proxy interception failed: res=%+v err=%v", res, err)
	}
	if got := b.L.GetGlobal("proxy_calls").String(); got != "1" {
		t.Fatalf("expected one OnInteractProxy call, got %s", got)
	}
	if got := b.L.GetGlobal("host_calls").String(); got != "0" {
		t.Fatalf("expected host Interact to be intercepted, got %s calls", got)
	}
	if got := b.L.GetGlobal("proxy_target").String(); got != "proxy_hook_lamp" {
		t.Fatalf("expected proxy target host id, got %q", got)
	}
	if got := b.L.GetGlobal("proxy_context_name").String(); got != "Proxy Hook Shade" {
		t.Fatalf("expected proxy context hit name, got %q", got)
	}

	// Returning false must fall through to the host Interact hook.
	b.L.SetGlobal("proxy_handled", lua.LFalse)
	ctrl.OnInteractPressed()
	if res, err := ctrl.OnInteractReleased(interaction.CameraPose{}); err != nil || !res.Executed {
		t.Fatalf("proxy fallthrough failed: res=%+v err=%v", res, err)
	}
	if got := b.L.GetGlobal("proxy_calls").String(); got != "2" {
		t.Fatalf("expected second OnInteractProxy call, got %s", got)
	}
	if got := b.L.GetGlobal("host_calls").String(); got != "1" {
		t.Fatalf("expected host fallthrough call, got %s", got)
	}
}
