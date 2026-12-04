package spatial

import (
	"reflect"

	"github.com/SamSoupSauce/project-engine/engine"
)

// VerbID identifies standard and script-defined interaction verbs.
type VerbID uint32

const (
	VerbNone           VerbID = 0
	VerbGrab           VerbID = 1
	VerbThrow          VerbID = 2
	VerbOpenInventory  VerbID = 3
	VerbToggleState    VerbID = 4
	VerbStashInventory VerbID = 5
	VerbDismantle      VerbID = 6
	VerbCustomLua      VerbID = 100
)

// DefaultHighlightTint is the warm amber outline color applied on reticle hover.
var DefaultHighlightTint = [4]float32{1.0, 0.78, 0.2, 1.0}

// InteractionOption describes a primary tap action or secondary hold-menu context verb.
type InteractionOption struct {
	Verb    VerbID
	Label   string
	LuaHook string // Optional Lua global/hook function name (e.g. "on_open_cabinet")
	// Target is the optional string passed to a component's Interact hook.
	// Empty means the dispatcher derives "toggle" for a ToggleState verb and
	// "default" for every other verb.
	Target string
	IsHold bool // True for secondary verbs presented in the hold context menu
	// HitPart is the concrete child object under the reticle for the current
	// hover, when it differs from the interactive owner (e.g. top/bottom drawer).
	HitPart *engine.GameObject
	// Context carries the exact raycast identity when the verb is forwarded
	// through an InteractableProxy.
	Context *InteractContext
}

// InteractiveComponent marks a GameObject as raycast-interactable with highlight tint,
// quick-tap primary verb, and hold-menu secondary context verbs.
type InteractiveComponent struct {
	Owner         *engine.GameObject
	Enabled       bool
	DisplayName   string
	HighlightTint [4]float32
	OutlineWidth  float32
	DefaultVerb   InteractionOption
	ContextVerbs  []InteractionOption
	IsDynamicProp bool
	EntityTag     uint32

	Hovered bool
	Held    bool
	Body    *RigidBody

	// HighlightWholeTree makes a compound prop (a lamp) outline every Renderable
	// in its subtree instead of only the concrete child under the reticle.
	HighlightWholeTree bool
	// outlineTargets are the concrete objects currently carrying the hover outline.
	outlineTargets []*engine.GameObject
	// HoveredProxy is set when focus arrived through an InteractableProxy.
	HoveredProxy *InteractableProxy
}

// NewInteractiveComponent creates an enabled InteractiveComponent with default highlight styling.
func NewInteractiveComponent(displayName string, isDynamicProp bool) *InteractiveComponent {
	defaultVerb := InteractionOption{
		Verb:  VerbToggleState,
		Label: "Interact",
	}
	if isDynamicProp {
		defaultVerb = InteractionOption{
			Verb:  VerbGrab,
			Label: "Grab",
		}
	}
	return &InteractiveComponent{
		Enabled:       true,
		DisplayName:   displayName,
		HighlightTint: DefaultHighlightTint,
		OutlineWidth:  engine.DefaultOutlineGain,
		DefaultVerb:   defaultVerb,
		ContextVerbs:  make([]InteractionOption, 0, 4),
		IsDynamicProp: isDynamicProp,
	}
}

// Init implements engine.Component and binds sibling physics/renderable state.
func (ic *InteractiveComponent) Init(owner *engine.GameObject) {
	ic.Owner = owner
	if owner == nil {
		return
	}
	if ic.DisplayName == "" {
		ic.DisplayName = owner.Name
	}
	ic.bindRigidBody()
	if ic.Hovered {
		ic.SetHovered(true)
	}
}

// Update implements engine.Component.
func (ic *InteractiveComponent) Update(_ float32) {
	if ic == nil || ic.Owner == nil {
		return
	}
	if ic.Body == nil {
		ic.bindRigidBody()
	}
}

// Destroy implements engine.Component, ensuring highlights are cleared cleanly.
func (ic *InteractiveComponent) Destroy() {
	if ic == nil {
		return
	}
	ic.SetHovered(false)
	ic.Held = false
	ic.Body = nil
	ic.Owner = nil
}

func (ic *InteractiveComponent) bindRigidBody() {
	if ic.Owner == nil {
		return
	}
	comp := ic.Owner.GetComponent(reflect.TypeOf((*RigidBody)(nil)))
	if rb, ok := comp.(*RigidBody); ok && rb != nil {
		ic.Body = rb
		if ic.EntityTag != 0 && rb.UserData == 0 {
			rb.SetUserData(ic.EntityTag)
		} else if ic.EntityTag == 0 && rb.UserData != 0 {
			ic.EntityTag = rb.UserData
		}
		if rb.BodyType == engine.BodyDynamic && ic.DefaultVerb.Verb == VerbNone {
			ic.DefaultVerb = InteractionOption{Verb: VerbGrab, Label: "Grab"}
		}
	}
}

// SetDefaultVerb configures the primary action triggered by a quick tap (< 250ms).
func (ic *InteractiveComponent) SetDefaultVerb(verb VerbID, label, luaHook string) {
	if ic == nil {
		return
	}
	ic.DefaultVerb = InteractionOption{
		Verb:    verb,
		Label:   label,
		LuaHook: luaHook,
		IsHold:  false,
	}
}

// AddContextVerb appends a secondary action shown when holding interact (> 250ms).
func (ic *InteractiveComponent) AddContextVerb(verb VerbID, label, luaHook string) {
	if ic == nil {
		return
	}
	ic.ContextVerbs = append(ic.ContextVerbs, InteractionOption{
		Verb:    verb,
		Label:   label,
		LuaHook: luaHook,
		IsHold:  true,
	})
}

// ClearContextVerbs removes all configured secondary context verbs.
func (ic *InteractiveComponent) ClearContextVerbs() {
	if ic == nil {
		return
	}
	ic.ContextVerbs = ic.ContextVerbs[:0]
}

// SetHovered toggles the owner's outline. Prefer SetHoveredTarget when a
// raycast hit a specific child (drawer/door), so only that child lights up.
func (ic *InteractiveComponent) SetHovered(hovered bool) {
	ic.SetHoveredTarget(nil, hovered)
}

// SetHoveredTarget applies or clears the outline on one concrete object. A nil
// target means the interactive owner itself. The previous target is always
// cleared first so moving the reticle between sibling drawers never leaves the
// previous drawer lit.
func (ic *InteractiveComponent) SetHoveredTarget(target *engine.GameObject, hovered bool) {
	if ic == nil {
		return
	}
	if proxy := FindInteractableProxy(target); proxy != nil {
		ic.SetHoveredProxy(proxy, hovered)
		return
	}
	ic.HoveredProxy = nil
	if !ic.Enabled {
		hovered = false
	}
	if target == nil {
		target = ic.Owner
	}
	ic.Hovered = hovered
	if ic.Owner == nil {
		return
	}

	tint := engine.Color{
		R: floatToColorByte(ic.HighlightTint[0]),
		G: floatToColorByte(ic.HighlightTint[1]),
		B: floatToColorByte(ic.HighlightTint[2]),
		A: floatToColorByte(ic.HighlightTint[3]),
	}
	if tint.A == 0 {
		tint = engine.Color{
			R: floatToColorByte(DefaultHighlightTint[0]),
			G: floatToColorByte(DefaultHighlightTint[1]),
			B: floatToColorByte(DefaultHighlightTint[2]),
			A: floatToColorByte(DefaultHighlightTint[3]),
		}
	}
	width := ic.OutlineWidth
	if width <= 0 {
		width = engine.DefaultOutlineGain
	}

	// Clear every renderable touched by the previous hover. A lamp highlight
	// covers the entire child tree, so this must be a list rather than one mesh.
	for _, old := range ic.outlineTargets {
		applyOutlineToObject(old, false, tint, width)
	}
	ic.outlineTargets = ic.outlineTargets[:0]
	if !hovered {
		// Also clear a direct SetHovered(false) on a target that was not tracked.
		applyOutlineToObject(target, false, tint, width)
		return
	}

	root := target
	if ic.HighlightWholeTree {
		root = ic.Owner
	}
	ic.collectOutlineTargets(root)
	for _, obj := range ic.outlineTargets {
		applyOutlineToObject(obj, true, tint, width)
	}
}

// SetHoveredProxy applies the proxy-filtered hover pass. The host component is
// notified that it has focus, but only proxy owners whose HighlightOnFocus flag
// is true participate in the outline. All sibling/descendant proxies pointing
// at the same governing target are considered together.
func (ic *InteractiveComponent) SetHoveredProxy(proxy *InteractableProxy, hoverFlags ...bool) {
	hovered := true
	if len(hoverFlags) > 0 {
		hovered = hoverFlags[0]
	}
	if ic == nil {
		return
	}
	if !ic.Enabled {
		hovered = false
	}
	ic.Hovered = hovered
	ic.HoveredProxy = proxy
	if !hovered {
		tint, width := ic.outlineStyle()
		for _, old := range ic.outlineTargets {
			applyOutlineToObject(old, false, tint, width)
		}
		ic.outlineTargets = ic.outlineTargets[:0]
		return
	}
	if ic.Owner == nil || proxy == nil {
		return
	}
	tint, width := ic.outlineStyle()
	for _, old := range ic.outlineTargets {
		applyOutlineToObject(old, false, tint, width)
	}
	ic.outlineTargets = ic.outlineTargets[:0]

	proxies := FindProxiesForTarget(ic.Owner, proxy)
	if !containsProxy(proxies, proxy) {
		proxies = append(proxies, proxy)
	}
	seen := make(map[*engine.GameObject]bool)
	for _, candidate := range proxies {
		if candidate == nil || !candidate.HighlightOnFocus || candidate.Owner == nil {
			continue
		}
		before := len(ic.outlineTargets)
		ic.collectOutlineTargets(candidate.Owner)
		for _, obj := range ic.outlineTargets[before:] {
			if !seen[obj] {
				seen[obj] = true
				applyOutlineToObject(obj, true, tint, width)
			}
		}
	}
}

func containsProxy(list []*InteractableProxy, target *InteractableProxy) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

func (ic *InteractiveComponent) outlineStyle() (engine.Color, float32) {
	tint := engine.Color{
		R: floatToColorByte(ic.HighlightTint[0]),
		G: floatToColorByte(ic.HighlightTint[1]),
		B: floatToColorByte(ic.HighlightTint[2]),
		A: floatToColorByte(ic.HighlightTint[3]),
	}
	if tint.A == 0 {
		tint = engine.Color{
			R: floatToColorByte(DefaultHighlightTint[0]),
			G: floatToColorByte(DefaultHighlightTint[1]),
			B: floatToColorByte(DefaultHighlightTint[2]),
			A: floatToColorByte(DefaultHighlightTint[3]),
		}
	}
	width := ic.OutlineWidth
	if width <= 0 {
		width = engine.DefaultOutlineGain
	}
	return tint, width
}

// collectOutlineTargets walks a prop subtree and records every object that has
// a 2D/3D Renderable or MeshRenderable. It is used for compound props such as
// lamps, where selecting any part should outline the whole assembly.
func (ic *InteractiveComponent) collectOutlineTargets(obj *engine.GameObject) {
	if obj == nil {
		return
	}
	if obj.GetMeshRenderable() != nil || obj.GetComponent(reflect.TypeOf((*engine.Renderable)(nil))) != nil {
		ic.outlineTargets = append(ic.outlineTargets, obj)
	}
	for _, child := range obj.Children {
		ic.collectOutlineTargets(child)
	}
}

func floatToColorByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1.0 {
		return 255
	}
	return uint8(v*255.0 + 0.5)
}

func applyOutlineToObject(obj *engine.GameObject, hovered bool, tint engine.Color, width float32) bool {
	if obj == nil {
		return false
	}
	applied := false
	if mr := obj.GetMeshRenderable(); mr != nil {
		mr.SetOutlined(hovered)
		if hovered {
			mr.SetOutlineColor(tint)
			mr.OutlineWidth = width
		}
		applied = true
	}
	comp := obj.GetComponent(reflect.TypeOf((*engine.Renderable)(nil)))
	if r, ok := comp.(*engine.Renderable); ok && r != nil {
		r.SetOutlined(hovered)
		if hovered {
			r.OutlineColor = tint
			r.OutlineWidth = width
		}
		applied = true
	}
	return applied
}

// FindInteractiveComponent returns the InteractiveComponent attached to obj, or nil.
func FindInteractiveComponent(obj *engine.GameObject) *InteractiveComponent {
	if obj == nil {
		return nil
	}
	comp := obj.GetComponent(reflect.TypeOf((*InteractiveComponent)(nil)))
	if ic, ok := comp.(*InteractiveComponent); ok && ic != nil {
		return ic
	}
	return nil
}

// pickMeshChildAtPoint returns the nearest direct mesh child whose expanded
// world AABB contains point. It is used when the physics hit landed on a coarse
// parent collider rather than the drawer/door body itself.
func pickMeshChildAtPoint(parent *engine.GameObject, point engine.Vector3) *engine.GameObject {
	if parent == nil {
		return nil
	}
	var best *engine.GameObject
	bestDist := float32(1e30)
	for _, child := range parent.Children {
		if child == nil || !child.Active || child.GetMeshComponent() == nil {
			continue
		}
		bb := engine.EstimateGameObjectWorldBounds(child)
		// Distance from the hit point to the child's world AABB. The coarse
		// parent body's front face can sit in front of the real drawer mesh, so
		// use proximity rather than requiring containment.
		dx := float32(0)
		if point.X < bb.Min.X {
			dx = bb.Min.X - point.X
		} else if point.X > bb.Max.X {
			dx = point.X - bb.Max.X
		}
		dy := float32(0)
		if point.Y < bb.Min.Y {
			dy = bb.Min.Y - point.Y
		} else if point.Y > bb.Max.Y {
			dy = point.Y - bb.Max.Y
		}
		dz := float32(0)
		if point.Z < bb.Min.Z {
			dz = bb.Min.Z - point.Z
		} else if point.Z > bb.Max.Z {
			dz = point.Z - bb.Max.Z
		}
		d2 := dx*dx + dy*dy + dz*dz
		if d2 < bestDist {
			bestDist = d2
			best = child
		}
	}
	return best
}

// ResolveInteractiveFromHit resolves the hit GameObject and its InteractiveComponent from a PhysicsWorld raycast hit.
func ResolveInteractiveFromHit(world *PhysicsWorld, scene engine.Scene, hit engine.RaycastHit) (*engine.GameObject, *InteractiveComponent) {
	owner, ic, _ := ResolveInteractiveHitTargets(world, scene, hit)
	return owner, ic
}

// InteractiveHitResult is the detailed result of resolving a physics hit.
// The legacy ResolveInteractiveHitTargets wrapper intentionally keeps its
// three-value signature for existing content.
type InteractiveHitResult struct {
	Owner     *engine.GameObject
	Component *InteractiveComponent
	Part      *engine.GameObject
	Proxy     *InteractableProxy
}

// ResolveInteractiveHit resolves the interactive owner, component, concrete hit
// part, and optional forwarding proxy for a raycast hit.
func ResolveInteractiveHit(world *PhysicsWorld, scene engine.Scene, hit engine.RaycastHit) InteractiveHitResult {
	if !hit.Hit && hit.BodyID == "" {
		return InteractiveHitResult{}
	}

	var obj *engine.GameObject
	if world != nil {
		if handle := world.GetBody(hit.BodyID); handle != nil {
			if rb, ok := handle.(*RigidBody); ok && rb != nil && rb.Owner != nil {
				obj = rb.Owner
			}
		}
		if obj == nil && hit.BodyID != "" {
			if rb := world.FindBodyByRayHit(hit); rb != nil {
				if rb.Owner != nil {
					obj = rb.Owner
				} else if tgt := world.GetSyncTarget(rb.BodyID); tgt != nil {
					obj = tgt
				}
			}
		}
	}

	if obj == nil && scene != nil && hit.BodyID != "" {
		if finder, ok := scene.(interface {
			FindByID(string) *engine.GameObject
		}); ok {
			obj = finder.FindByID(hit.BodyID)
		}
	}
	if obj == nil {
		return InteractiveHitResult{}
	}
	hitObj := obj
	// Some prefabs use one coarse body on the interactive root while the actual
	// actionable pieces are mesh children (drawers/doors). When the ray hit the
	// root body, select the child whose world bounds contain the hit point so the
	// hover outline and interaction hook target that piece, not the whole prop.
	if hitObj.Parent == nil || hitObj.GetMeshComponent() != nil {
		if child := pickMeshChildAtPoint(hitObj, hit.Point); child != nil {
			hitObj = child
		}
	}

	// A direct InteractiveComponent on the concrete hit object wins over a
	// proxy on an ancestor, matching the explicit interaction contract.
	if ic := FindInteractiveComponent(hitObj); ic != nil && ic.Enabled {
		return InteractiveHitResult{Owner: hitObj, Component: ic, Part: hitObj}
	}

	// An explicit proxy on the hit object resolves to its governing host.
	if proxy := FindInteractableProxy(hitObj); proxy != nil {
		if target := proxy.ResolveTarget(scene); target != nil {
			if ic := FindInteractiveComponent(target); ic != nil && ic.Enabled {
				return InteractiveHitResult{Owner: target, Component: ic, Part: hitObj, Proxy: proxy}
			}
		}
	}
	// If the collider owner itself carries a proxy (coarse root body), use it.
	if hitObj != obj {
		if proxy := FindInteractableProxy(obj); proxy != nil {
			if target := proxy.ResolveTarget(scene); target != nil {
				if ic := FindInteractiveComponent(target); ic != nil && ic.Enabled {
					return InteractiveHitResult{Owner: target, Component: ic, Part: hitObj, Proxy: proxy}
				}
			}
		}
	}

	// Legacy fallback: walk up the collider owner's parent chain for content
	// that predates explicit proxies.
	for cur := obj; cur != nil; cur = cur.Parent {
		if ic := FindInteractiveComponent(cur); ic != nil {
			if ic.Enabled {
				return InteractiveHitResult{Owner: cur, Component: ic, Part: hitObj}
			}
			return InteractiveHitResult{Owner: cur, Component: nil, Part: hitObj}
		}
	}
	return InteractiveHitResult{Owner: obj, Part: hitObj}
}

// ResolveInteractiveHitTargets resolves the interactive owner, component, and
// concrete object actually hit by the ray. The part is what receives the hover
// outline for multi-part props such as a side table with separate drawers.
// See ResolveInteractiveHit for proxy details.
func ResolveInteractiveHitTargets(world *PhysicsWorld, scene engine.Scene, hit engine.RaycastHit) (*engine.GameObject, *InteractiveComponent, *engine.GameObject) {
	res := ResolveInteractiveHit(world, scene, hit)
	return res.Owner, res.Component, res.Part
}
