package interaction

import (
	"fmt"
	"math"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

const (
	// DefaultHoldThreshold is the press duration (seconds) after which a hold opens the context menu.
	DefaultHoldThreshold float64 = 0.250
	// DefaultInteractRange is the default maximum reticle raycast reach in meters.
	DefaultInteractRange float32 = 4.5
	// DefaultCarryDistance is the forward offset in front of the camera for held dynamic props.
	DefaultCarryDistance float32 = 1.8
	// DefaultThrowImpulse is the impulse applied along camera forward on throw release.
	DefaultThrowImpulse float32 = 12.0
)

// CameraPose supplies the player eye origin, normalized look vector, and viewport size.
type CameraPose struct {
	Origin    engine.Vector3
	Forward   engine.Vector3
	ViewportW float32
	ViewportH float32
}

// InteractionResult summarizes what happened when an interact input ended or menu option fired.
type InteractionResult struct {
	Executed     bool
	Action       string
	Target       *engine.GameObject
	Option       spatial.InteractionOption
	Context      *spatial.InteractContext
	GrabbedProp  *engine.GameObject
	ThrownProp   *engine.GameObject
	MenuOpened   bool
	MenuCanceled bool
}

// InteractionState holds the current hover, grab, press-timer, and radial/context menu state.
type InteractionState struct {
	HoveredEntity *engine.GameObject
	HoveredComp   *spatial.InteractiveComponent
	// HoveredPart is the exact collider/renderable child hit by the reticle
	// (e.g. Top Drawer vs Bottom Drawer). Nil means the interactive owner itself.
	HoveredPart         *engine.GameObject
	HoveredProxy        *spatial.InteractableProxy
	HoverContext        spatial.InteractContext
	ActiveHeldProp      *engine.GameObject
	ActiveHeldBody      *spatial.RigidBody
	CarryHands          int     // 1 for normal/light props, 2 for heavy props
	CameraLookDamping   float32 // Look speed multiplier (1.0 normal, <= 0.25 for heavy props)
	PressActive         bool
	PressStartTime      float64
	PressedTarget       *engine.GameObject
	HoldThreshold       float64
	IsMenuOpen          bool
	MenuTarget          *engine.GameObject
	MenuOptions         []spatial.InteractionOption
	SelectedOptionIndex int
}

// LuaVerbDispatcher invokes a named Lua callback on behalf of an executed interaction option.
type LuaVerbDispatcher func(target *engine.GameObject, option spatial.InteractionOption) error

// Controller orchestrates reticle raycast hovering, stencil outline toggling,
// <250ms tap primary verbs / grab / throw, and >250ms hold context menu dispatch.
type Controller struct {
	World                  *spatial.PhysicsWorld
	Scene                  engine.Scene
	State                  InteractionState
	InteractRange          float32
	CarryDistance          float32
	ThrowImpulse           float32
	CollisionMask          uint16
	Clock                  float64
	DismissMenuOnHoverLoss bool
	// Actor is the player/GameObject credited with interactions. It is passed
	// to a target's Interact hook and is lazily resolved from the scene when
	// the controller first runs.
	Actor *engine.GameObject

	OnLuaVerb      LuaVerbDispatcher
	OnVerbExecuted func(target *engine.GameObject, option spatial.InteractionOption)
}

// NewController constructs an Interaction Controller wired to a PhysicsWorld and Scene.
func NewController(world *spatial.PhysicsWorld, scene engine.Scene) *Controller {
	return &Controller{
		World:                  world,
		Scene:                  scene,
		InteractRange:          DefaultInteractRange,
		CarryDistance:          DefaultCarryDistance,
		ThrowImpulse:           DefaultThrowImpulse,
		CollisionMask:          spatial.LayerMaskAll,
		DismissMenuOnHoverLoss: true,
		State: InteractionState{
			HoldThreshold:       DefaultHoldThreshold,
			SelectedOptionIndex: -1,
		},
	}
}

// Update advances the controller clock, maintains held prop target tracking, updates reticle hover
// highlights, and opens the hold context menu once HoldThreshold is exceeded.
func (c *Controller) Update(cam CameraPose, dt float32) InteractionResult {
	if c == nil {
		return InteractionResult{}
	}
	if dt > 0 {
		c.Clock += float64(dt)
	}
	if c.Actor == nil && c.Scene != nil {
		if finder, ok := c.Scene.(interface {
			FindByID(string) *engine.GameObject
		}); ok {
			c.Actor = finder.FindByID("player")
		}
	}

	if c.State.ActiveHeldProp != nil && c.World != nil {
		c.World.UpdateGrabTarget(c.carryTargetPos(cam))
	}

	var hit engine.RaycastHit
	if c.World != nil && c.InteractRange > 0 {
		dir := normalizeVec3(cam.Forward)
		if dir.X != 0 || dir.Y != 0 || dir.Z != 0 {
			mask := c.CollisionMask
			if mask == 0 {
				mask = spatial.LayerMaskAll
			}
			hit = c.World.RaycastMask(engine.Ray{Position: cam.Origin, Direction: dir}, c.InteractRange, mask)
		}
	}

	resolved := spatial.ResolveInteractiveHit(c.World, c.Scene, hit)
	target, comp, part := resolved.Owner, resolved.Component, resolved.Part
	if comp == nil {
		target = nil
		part = nil
	}
	ctx := spatial.NewInteractContext(c.Actor, part, hit.Point, hit.Normal)
	c.setHoverTargetInfo(target, comp, part, resolved.Proxy, ctx)

	var res InteractionResult
	if c.State.PressActive && !c.State.IsMenuOpen {
		threshold := c.State.HoldThreshold
		if threshold <= 0 {
			threshold = DefaultHoldThreshold
		}
		if c.Clock-c.State.PressStartTime >= threshold {
			if c.State.ActiveHeldProp != nil && c.State.PressedTarget == c.State.ActiveHeldProp {
				if heldIC := spatial.FindInteractiveComponent(c.State.ActiveHeldProp); heldIC != nil && heldIC.Enabled && len(heldIC.ContextVerbs) > 0 {
					c.openMenu(c.State.ActiveHeldProp, heldIC.ContextVerbs)
					res.MenuOpened = true
					res.Target = c.State.ActiveHeldProp
				}
			} else if c.State.HoveredComp != nil && c.State.HoveredEntity == c.State.PressedTarget && len(c.State.HoveredComp.ContextVerbs) > 0 {
				c.openMenu(c.State.HoveredEntity, c.State.HoveredComp.ContextVerbs)
				res.MenuOpened = true
				res.Target = c.State.HoveredEntity
			}
		}
	}
	return res
}

// SetHoverTargetDirectly sets or clears hover highlight explicitly (useful for custom raycasts or tests).
func (c *Controller) SetHoverTargetDirectly(target *engine.GameObject) {
	if c == nil {
		return
	}
	hitPart := target
	comp := spatial.FindInteractiveComponent(target)
	proxy := spatial.FindInteractableProxy(target)
	if comp == nil && proxy != nil {
		if host := proxy.ResolveTarget(target.GetScene()); host != nil {
			if hostComp := spatial.FindInteractiveComponent(host); hostComp != nil && hostComp.Enabled {
				target = host
				comp = hostComp
			}
		}
	}
	if comp != nil && !comp.Enabled {
		comp = nil
	}
	if comp == nil {
		target = nil
		hitPart = nil
	}
	ctx := spatial.NewInteractContext(c.Actor, hitPart, engine.Vector3{}, engine.Vector3{})
	c.setHoverTargetInfo(target, comp, hitPart, proxy, ctx)
}

func (c *Controller) setHoverTarget(target *engine.GameObject, comp *spatial.InteractiveComponent, part *engine.GameObject) {
	ctx := spatial.NewInteractContext(c.Actor, part, engine.Vector3{}, engine.Vector3{})
	c.setHoverTargetInfo(target, comp, part, spatial.FindInteractableProxy(part), ctx)
}

func (c *Controller) setHoverTargetInfo(target *engine.GameObject, comp *spatial.InteractiveComponent, part *engine.GameObject, proxy *spatial.InteractableProxy, ctx spatial.InteractContext) {
	// While carrying a prop, do not highlight arbitrary background geometry or drop hold prompts.
	if c.State.ActiveHeldProp != nil {
		if c.State.HoveredComp != nil && c.State.HoveredEntity != c.State.ActiveHeldProp {
			c.clearHovered()
		}
		return
	}

	if c.State.HoveredEntity == target && c.State.HoveredComp == comp && c.State.HoveredPart == part && c.State.HoveredProxy == proxy {
		return
	}

	c.clearHovered()
	c.State.HoveredEntity = target
	c.State.HoveredComp = comp
	c.State.HoveredPart = part
	c.State.HoveredProxy = proxy
	c.State.HoverContext = ctx
	if comp != nil {
		if proxy != nil {
			comp.SetHoveredProxy(proxy, true)
		} else {
			comp.SetHoveredTarget(part, true)
		}
	}

	if c.State.IsMenuOpen && c.DismissMenuOnHoverLoss && target != c.State.MenuTarget {
		c.CloseMenu()
	}
}

// clearHovered removes the outline from the exact part/object currently lit and
// resets the hover state. Keeping the part separate from the interactive owner
// is what lets a side table highlight only the drawer under the reticle.
func (c *Controller) clearHovered() {
	if c.State.HoveredComp != nil {
		if c.State.HoveredProxy != nil {
			c.State.HoveredComp.SetHoveredProxy(c.State.HoveredProxy, false)
		} else {
			c.State.HoveredComp.SetHoveredTarget(c.State.HoveredPart, false)
		}
	}
	c.State.HoveredEntity = nil
	c.State.HoveredComp = nil
	c.State.HoveredPart = nil
	c.State.HoveredProxy = nil
	c.State.HoverContext = spatial.InteractContext{}
}

// OnInteractPressed starts tracking hold duration for tap vs. long-press interaction.
func (c *Controller) OnInteractPressed() {
	if c == nil {
		return
	}
	c.State.PressActive = true
	c.State.PressStartTime = c.Clock
	if c.State.ActiveHeldProp != nil {
		c.State.PressedTarget = c.State.ActiveHeldProp
	} else {
		c.State.PressedTarget = c.State.HoveredEntity
	}
}

// OnInteractReleased completes the interaction: executing selected hold-menu option if open,
// throwing a held prop, grabbing a dynamic prop, or executing DefaultVerb Lua hook on quick tap.
func (c *Controller) OnInteractReleased(cam CameraPose) (InteractionResult, error) {
	if c == nil {
		return InteractionResult{}, nil
	}
	heldDuration := c.Clock - c.State.PressStartTime
	c.State.PressActive = false
	pressedTarget := c.State.PressedTarget
	c.State.PressedTarget = nil

	if c.State.IsMenuOpen {
		idx := c.State.SelectedOptionIndex
		if idx >= 0 && idx < len(c.State.MenuOptions) {
			return c.SelectMenuOption(idx)
		}
		c.CloseMenu()
		return InteractionResult{MenuCanceled: true}, nil
	}

	threshold := c.State.HoldThreshold
	if threshold <= 0 {
		threshold = DefaultHoldThreshold
	}
	if heldDuration >= threshold {
		// Held long without secondary ContextVerbs: dismiss cleanly unless hovering same target without menu.
		return InteractionResult{MenuCanceled: true}, nil
	}

	// Quick tap while holding a dynamic prop -> Throw!
	if c.State.ActiveHeldProp != nil {
		thrown, err := c.ThrowHeldProp(cam.Forward)
		return InteractionResult{
			Executed:   err == nil && thrown != nil,
			Action:     "throw",
			Target:     thrown,
			ThrownProp: thrown,
			Option:     spatial.InteractionOption{Verb: spatial.VerbThrow, Label: "Throw"},
		}, err
	}

	target := c.State.HoveredEntity
	comp := c.State.HoveredComp
	if target == nil || comp == nil || !comp.Enabled {
		return InteractionResult{}, nil
	}
	if pressedTarget != nil && pressedTarget != target {
		return InteractionResult{}, nil
	}

	// Free dynamic prop -> Grab!
	if isGrabVerb(comp) {
		if err := c.GrabEntity(target, cam); err != nil {
			return InteractionResult{}, err
		}
		return InteractionResult{
			Executed:    true,
			Action:      "grab",
			Target:      target,
			GrabbedProp: target,
			Option:      spatial.InteractionOption{Verb: spatial.VerbGrab, Label: "Grab"},
		}, nil
	}

	return c.executeOption(target, comp.DefaultVerb)
}

// SelectMenuOption executes the option at index from the currently open context menu and closes it.
func (c *Controller) SelectMenuOption(index int) (InteractionResult, error) {
	if c == nil || !c.State.IsMenuOpen {
		return InteractionResult{}, nil
	}
	if index < 0 || index >= len(c.State.MenuOptions) {
		c.CloseMenu()
		return InteractionResult{MenuCanceled: true}, nil
	}
	target := c.State.MenuTarget
	opt := c.State.MenuOptions[index]
	c.CloseMenu()
	return c.executeOption(target, opt)
}

// SetHoveredMenuOption updates the currently highlighted menu index for mouse/radial release selection.
func (c *Controller) SetHoveredMenuOption(index int) {
	if c == nil || !c.State.IsMenuOpen {
		return
	}
	if index < -1 || index >= len(c.State.MenuOptions) {
		index = -1
	}
	c.State.SelectedOptionIndex = index
}

// CloseMenu dismisses any active context popup cleanly.
func (c *Controller) CloseMenu() {
	if c == nil {
		return
	}
	c.State.IsMenuOpen = false
	c.State.MenuTarget = nil
	c.State.MenuOptions = c.State.MenuOptions[:0]
	c.State.SelectedOptionIndex = -1
}

// GrabEntity attaches a dynamic prop entity to the carry anchor.
func (c *Controller) GrabEntity(target *engine.GameObject, cam CameraPose) error {
	if c == nil || target == nil {
		return fmt.Errorf("interaction: cannot grab nil target")
	}
	comp := spatial.FindInteractiveComponent(target)
	if comp == nil || !comp.Enabled {
		return fmt.Errorf("interaction: target %q has no enabled InteractiveComponent", target.Name)
	}
	rb := comp.Body
	if rb == nil && c.World != nil {
		if h := c.World.GetBody(target.ID); h != nil {
			rb, _ = h.(*spatial.RigidBody)
		}
	}
	if rb == nil {
		return fmt.Errorf("interaction: dynamic grab target %q has no RigidBody", target.Name)
	}
	if c.World == nil {
		return fmt.Errorf("interaction: controller has nil PhysicsWorld")
	}

	if err := c.World.GrabBody(rb, c.carryTargetPos(cam)); err != nil {
		return err
	}

	comp.Held = true
	comp.SetHoveredTarget(c.State.HoveredPart, false)
	c.State.ActiveHeldProp = target
	c.State.ActiveHeldBody = rb
	c.State.CarryHands = 1
	c.State.CameraLookDamping = 1.0
	if fc := spatial.FindFractureComponent(target); fc != nil {
		if fc.RequiredCarryHands >= 2 {
			c.State.CarryHands = 2
		}
		if fc.CameraLookDamping > 0 && fc.CameraLookDamping < 1.0 {
			c.State.CameraLookDamping = fc.CameraLookDamping
		}
	}
	c.State.HoveredEntity = nil
	c.State.HoveredComp = nil
	c.CloseMenu()
	return nil
}

// ApplyCameraLookDelta scales raw look yaw/pitch deltas by active heavy-prop rotational damping.
func (c *Controller) ApplyCameraLookDelta(dx, dy float32) (float32, float32) {
	if c == nil || c.State.ActiveHeldProp == nil {
		return dx, dy
	}
	d := c.State.CameraLookDamping
	if d <= 0 || d > 1.0 {
		d = 1.0
	}
	return dx * d, dy * d
}

// PullBreakableJoint pulls a jointed drawer/door toward the player arm socket; if it snaps,
// it transitions smoothly into ActiveHeldProp without dropping the detached part.
func (c *Controller) PullBreakableJoint(joint *spatial.BreakableJoint, pullDir engine.Vector3, pullForce float32, cam CameraPose, dt float32) spatial.JointBreakEvent {
	if c == nil || joint == nil || c.World == nil {
		return spatial.JointBreakEvent{}
	}
	var snappedEv spatial.JointBreakEvent
	prevOnBreak := joint.OnBreak
	joint.OnBreak = func(ev spatial.JointBreakEvent) {
		snappedEv = ev
		if prevOnBreak != nil {
			prevOnBreak(ev)
		}
	}
	joint.SetArmSocket(true, c.carryTargetPos(cam))
	joint.ApplyPullForce(pullDir, pullForce, dt)
	c.World.StepSimulation(dt)
	joint.OnBreak = prevOnBreak

	if snappedEv.AttachedToArmSocket && joint.ChildBody != nil {
		c.State.ActiveHeldBody = joint.ChildBody
		c.State.ActiveHeldProp = joint.ChildBody.Owner
		c.State.CarryHands = 1
		c.State.CameraLookDamping = 1.0
		if joint.ChildBody.Owner != nil {
			if ic := spatial.FindInteractiveComponent(joint.ChildBody.Owner); ic != nil {
				ic.Held = true
				ic.SetHovered(false)
			}
		}
	}
	return snappedEv
}

// ThrowHeldProp releases the held dynamic prop constraint and launches it along forward.
func (c *Controller) ThrowHeldProp(forward engine.Vector3) (*engine.GameObject, error) {
	if c == nil || c.State.ActiveHeldProp == nil {
		return nil, nil
	}
	held := c.State.ActiveHeldProp
	if comp := spatial.FindInteractiveComponent(held); comp != nil {
		comp.Held = false
	}
	if c.World != nil {
		impulse := c.ThrowImpulse
		if impulse <= 0 {
			impulse = DefaultThrowImpulse
		}
		c.World.ThrowGrab(normalizeVec3(forward), impulse)
	}
	c.State.ActiveHeldProp = nil
	c.State.ActiveHeldBody = nil
	c.State.CarryHands = 0
	c.State.CameraLookDamping = 1.0
	return held, nil
}

// DropHeldProp releases any held prop gently without impulse.
func (c *Controller) DropHeldProp() *engine.GameObject {
	if c == nil || c.State.ActiveHeldProp == nil {
		return nil
	}
	held := c.State.ActiveHeldProp
	if comp := spatial.FindInteractiveComponent(held); comp != nil {
		comp.Held = false
	}
	if c.World != nil {
		c.World.ReleaseGrab()
	}
	c.State.ActiveHeldProp = nil
	c.State.ActiveHeldBody = nil
	c.State.CarryHands = 0
	c.State.CameraLookDamping = 1.0
	return held
}

func (c *Controller) openMenu(target *engine.GameObject, options []spatial.InteractionOption) {
	c.State.IsMenuOpen = true
	c.State.MenuTarget = target
	c.State.SelectedOptionIndex = -1
	c.State.MenuOptions = append(c.State.MenuOptions[:0], options...)
}

func (c *Controller) executeOption(target *engine.GameObject, opt spatial.InteractionOption) (InteractionResult, error) {
	if opt.Verb == spatial.VerbGrab && target != nil && c.World != nil {
		// Support grabbing via explicit context menu option too.
		err := c.GrabEntity(target, CameraPose{
			Origin:  target.GetWorldTransform().Position,
			Forward: engine.NewVector3(0, 0, 1),
		})
		return InteractionResult{
			Executed:    err == nil,
			Action:      "grab",
			Target:      target,
			GrabbedProp: target,
			Option:      opt,
		}, err
	}

	if opt.HitPart == nil {
		opt.HitPart = c.State.HoveredPart
	}
	if opt.Context == nil {
		ctx := c.State.HoverContext
		opt.Context = &ctx
	}
	if c.OnLuaVerb != nil && (opt.LuaHook != "" || opt.Verb != spatial.VerbNone) {
		if err := c.OnLuaVerb(target, opt); err != nil {
			return InteractionResult{Target: target, Option: opt}, err
		}
	}
	if c.OnVerbExecuted != nil {
		c.OnVerbExecuted(target, opt)
	}
	return InteractionResult{
		Executed: true,
		Action:   opt.Label,
		Target:   target,
		Option:   opt,
		Context:  opt.Context,
	}, nil
}

func (c *Controller) carryTargetPos(cam CameraPose) engine.Vector3 {
	dir := normalizeVec3(cam.Forward)
	dist := c.CarryDistance
	if dist <= 0 {
		dist = DefaultCarryDistance
	}
	return engine.NewVector3(
		cam.Origin.X+dir.X*dist,
		cam.Origin.Y+dir.Y*dist,
		cam.Origin.Z+dir.Z*dist,
	)
}

func isGrabVerb(comp *spatial.InteractiveComponent) bool {
	if comp == nil {
		return false
	}
	if comp.DefaultVerb.Verb == spatial.VerbGrab {
		return true
	}
	if comp.IsDynamicProp && comp.DefaultVerb.LuaHook == "" && comp.Body != nil && comp.Body.BodyType == engine.BodyDynamic {
		return true
	}
	return false
}

func normalizeVec3(v engine.Vector3) engine.Vector3 {
	mag := float32(math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z)))
	if mag < 1e-6 {
		return engine.Vector3{}
	}
	return engine.NewVector3(v.X/mag, v.Y/mag, v.Z/mag)
}
