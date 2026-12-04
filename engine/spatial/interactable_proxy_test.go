package spatial

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestInteractableProxy_Resolution(t *testing.T) {
	scene := engine.NewBaseScene("proxy_resolution")
	host := engine.NewGameObject("floor_lamp", "Floor Lamp")
	hostIC := NewInteractiveComponent("Floor Lamp", false)
	host.AddComponent(hostIC)
	shade := engine.NewGameObject("floor_lamp_shade", "Lamp Shade")
	proxy := NewInteractableProxy(host)
	proxy.HighlightOnFocus = true
	shade.AddComponent(proxy)
	host.AddChild(shade)
	scene.AddObject(host)

	hit := engine.RaycastHit{
		Hit:    true,
		BodyID: shade.ID,
		Point:  engine.NewVector3(1, 2, 3),
		Normal: engine.NewVector3(0, 0, 1),
	}
	owner, comp, part := ResolveInteractiveHitTargets(nil, scene, hit)
	if owner != host || comp != hostIC || part != shade {
		t.Fatalf("proxy resolution = owner %v comp %v part %v", owner, comp, part)
	}
	if got := FindInteractableProxy(part); got != proxy {
		t.Fatalf("FindInteractableProxy = %v, want %v", got, proxy)
	}
}

func TestInteractableProxy_ContextPayload(t *testing.T) {
	actor := engine.NewGameObject("player", "Player")
	hit := engine.NewGameObject("floor_lamp_shade", "Lamp Shade")
	ctx := NewInteractContext(actor, hit, engine.NewVector3(1, 2, 3), engine.NewVector3(0, 0, 1))
	if ctx.InitiatorID != actor.EntityID() {
		t.Fatalf("InitiatorID = %d, want %d", ctx.InitiatorID, actor.EntityID())
	}
	if ctx.HitEntityID != hit.EntityID() {
		t.Fatalf("HitEntityID = %d, want %d", ctx.HitEntityID, hit.EntityID())
	}
	if ctx.HitEntityName != "Lamp Shade" {
		t.Fatalf("HitEntityName = %q", ctx.HitEntityName)
	}
	if ctx.HitPoint != (engine.Vector3{X: 1, Y: 2, Z: 3}) {
		t.Fatalf("HitPoint = %+v", ctx.HitPoint)
	}
}

func TestInteractableProxy_HighlightFilter(t *testing.T) {
	host := engine.NewGameObject("lamp", "Lamp")
	ic := NewInteractiveComponent("Lamp", false)
	host.AddComponent(ic)
	hostRend := engine.NewRenderable("lamp_body", "metal")
	host.AddComponent(hostRend)

	shade := engine.NewGameObject("lamp_shade", "Shade")
	shadeRend := engine.NewRenderable("shade_mesh", "fabric")
	shade.AddComponent(shadeRend)
	shadeProxy := NewInteractableProxy(host)
	shadeProxy.HighlightOnFocus = true
	shade.AddComponent(shadeProxy)
	host.AddChild(shade)

	bulb := engine.NewGameObject("lamp_bulb", "Bulb")
	bulbRend := engine.NewRenderable("bulb_mesh", "glass")
	bulb.AddComponent(bulbRend)
	bulbProxy := NewInteractableProxy(host)
	bulbProxy.HighlightOnFocus = false
	bulb.AddComponent(bulbProxy)
	host.AddChild(bulb)

	ic.SetHoveredProxy(shadeProxy, true)
	if !shadeRend.IsOutlined() {
		t.Fatal("expected highlighted proxy owner to be outlined")
	}
	if bulbRend.IsOutlined() || hostRend.IsOutlined() {
		t.Fatal("non-highlight proxy or host was outlined")
	}
	ic.SetHoveredProxy(shadeProxy, false)
	if shadeRend.IsOutlined() {
		t.Fatal("proxy outline did not clear")
	}
}

func TestInteractiveComponentDoesNotCrawlWithoutProxy(t *testing.T) {
	scene := engine.NewBaseScene("proxy_strict")
	host := engine.NewGameObject("strict_lamp", "Strict Lamp")
	host.AddComponent(NewInteractiveComponent("Strict Lamp", false))
	child := engine.NewGameObject("strict_lamp_shade", "Strict Shade")
	host.AddChild(child)
	scene.AddObject(host)

	owner, comp, part := ResolveInteractiveHitTargets(nil, scene, engine.RaycastHit{
		Hit:    true,
		BodyID: child.ID,
	})
	if comp != nil {
		t.Fatalf("implicit parent crawl resolved interactive component %v (owner %v part %v)", comp, owner, part)
	}
}
