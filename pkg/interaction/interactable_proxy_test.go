package interaction

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

func TestInteractableProxyControllerFocusAndContext(t *testing.T) {
	scene := engine.NewBaseScene("proxy_controller")
	host := engine.NewGameObject("lamp_ctrl", "Ctrl Lamp")
	host.AddComponent(spatial.NewInteractiveComponent("Ctrl Lamp", false))
	hostRend := engine.NewRenderable("lamp_ctrl_body", "metal")
	host.AddComponent(hostRend)
	child := engine.NewGameObject("lamp_ctrl_shade", "Ctrl Shade")
	childRend := engine.NewRenderable("lamp_ctrl_shade_mesh", "fabric")
	child.AddComponent(childRend)
	proxy := spatial.NewInteractableProxy()
	proxy.SetTarget(host)
	proxy.SetHighlight(true)
	child.AddComponent(proxy)
	host.AddChild(child)
	scene.AddObject(host)

	ctrl := NewController(nil, scene)
	ctrl.SetHoverTargetDirectly(child)
	if ctrl.State.HoveredEntity != host || ctrl.State.HoveredPart != child || ctrl.State.HoveredProxy != proxy {
		t.Fatalf("unexpected hover state: entity=%v part=%v proxy=%v", ctrl.State.HoveredEntity, ctrl.State.HoveredPart, ctrl.State.HoveredProxy)
	}
	if ctrl.State.HoverContext.HitEntityName != "Ctrl Shade" || ctrl.State.HoverContext.HitEntityID != child.EntityID() {
		t.Fatalf("unexpected context: %+v", ctrl.State.HoverContext)
	}
	if !childRend.IsOutlined() {
		t.Fatal("expected proxy child renderable outlined")
	}
	if hostRend.IsOutlined() {
		t.Fatal("host should not be outlined for proxy hit")
	}
	ctrl.SetHoverTargetDirectly(nil)
	if childRend.IsOutlined() {
		t.Fatal("expected proxy outline to clear")
	}
}
