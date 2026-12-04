package luabridge

import (
	"fmt"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/interaction"
	lua "github.com/yuin/gopher-lua"
)

const luaInteractiveTypeName = "InteractiveComponent"

func (b *LuaBridge) registerInteractiveType() {
	mt := b.L.NewTypeMetatable(luaInteractiveTypeName)

	methods := b.L.NewTable()
	for name, fn := range interactiveMethods() {
		b.L.SetField(methods, name, b.L.NewFunction(fn))
	}

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		_ = checkInteractive(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		L.Push(lua.LNil)
		return 1
	}))

	verbs := b.L.NewTable()
	b.L.SetField(verbs, "None", lua.LNumber(spatial.VerbNone))
	b.L.SetField(verbs, "Grab", lua.LNumber(spatial.VerbGrab))
	b.L.SetField(verbs, "Throw", lua.LNumber(spatial.VerbThrow))
	b.L.SetField(verbs, "OpenInventory", lua.LNumber(spatial.VerbOpenInventory))
	b.L.SetField(verbs, "ToggleState", lua.LNumber(spatial.VerbToggleState))
	b.L.SetField(verbs, "StashInventory", lua.LNumber(spatial.VerbStashInventory))
	b.L.SetField(verbs, "Dismantle", lua.LNumber(spatial.VerbDismantle))
	b.L.SetField(verbs, "Custom", lua.LNumber(spatial.VerbCustomLua))
	b.L.SetGlobal("InteractionVerb", verbs)
}

func interactiveMethods() map[string]lua.LGFunction {
	return map[string]lua.LGFunction{
		"SetEnabled": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.Enabled = L.CheckBool(2)
			if !ic.Enabled {
				ic.SetHovered(false)
			}
			return 0
		},
		"IsEnabled": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			L.Push(lua.LBool(ic.Enabled))
			return 1
		},
		"SetDisplayName": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.DisplayName = L.CheckString(2)
			return 0
		},
		"GetDisplayName": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			L.Push(lua.LString(ic.DisplayName))
			return 1
		},
		"SetHighlightWholeTree": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.HighlightWholeTree = L.CheckBool(2)
			return 0
		},
		"IsHighlightWholeTree": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			L.Push(lua.LBool(ic.HighlightWholeTree))
			return 1
		},
		"SetHighlightTint": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.HighlightTint = [4]float32{
				float32(L.CheckNumber(2)),
				float32(L.CheckNumber(3)),
				float32(L.CheckNumber(4)),
				float32(L.OptNumber(5, 1.0)),
			}
			return 0
		},
		"SetDefaultVerb": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			verb := spatial.VerbID(L.CheckInt(2))
			label := L.CheckString(3)
			hook := L.OptString(4, "")
			ic.SetDefaultVerb(verb, label, hook)
			return 0
		},
		"AddContextVerb": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			verb := spatial.VerbID(L.CheckInt(2))
			label := L.CheckString(3)
			hook := L.OptString(4, "")
			ic.AddContextVerb(verb, label, hook)
			return 0
		},
		"ClearContextVerbs": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.ClearContextVerbs()
			return 0
		},
		"SetHovered": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			ic.SetHovered(L.CheckBool(2))
			return 0
		},
		"IsHovered": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			L.Push(lua.LBool(ic.Hovered))
			return 1
		},
		"IsHeld": func(L *lua.LState) int {
			ic := checkInteractive(L, 1)
			L.Push(lua.LBool(ic.Held))
			return 1
		},
	}
}

// NewInteractionDispatcher builds a LuaVerbDispatcher bound to this LuaBridge
// LState. It has no actor context; BindInteractionController supplies the
// controller (and therefore its player actor) for live interactions.
func (b *LuaBridge) NewInteractionDispatcher() interaction.LuaVerbDispatcher {
	return b.newInteractionDispatcher(nil)
}

// newInteractionDispatcher builds the callback used by Controller. The actor
// is resolved from the controller so target Interact hooks receive the player
// GameObject without changing the public dispatcher signature.
func (b *LuaBridge) newInteractionDispatcher(ctrl *interaction.Controller) interaction.LuaVerbDispatcher {
	return func(target *engine.GameObject, option spatial.InteractionOption) error {
		if b == nil || b.L == nil {
			return fmt.Errorf("luabridge: nil LuaState for interaction verb dispatch")
		}
		var actor *engine.GameObject
		if ctrl != nil {
			actor = ctrl.Actor
		}
		if handled, err := b.dispatchProxyIntercept(target, option, actor); err != nil {
			return err
		} else if handled {
			return nil
		}
		hookName := option.LuaHook
		if hookName == "Interact" || (hookName == "" && option.Verb == spatial.VerbToggleState) {
			return b.dispatchInteract(target, option, actor)
		}
		if hookName == "" {
			return nil
		}
		fnVal := b.L.GetGlobal(hookName)
		fn, ok := fnVal.(*lua.LFunction)
		if !ok || fn == nil {
			return fmt.Errorf("luabridge: interaction LuaHook %q not found", hookName)
		}
		pushGameObject(b.L, target)
		ud := b.L.Get(-1)
		b.L.Pop(1)
		// Preserve the historical global-hook contract for non-Interact hooks:
		// (self, label, hit_part_or_verb, [context]).
		var partArg lua.LValue = lua.LNumber(option.Verb)
		if option.HitPart != nil {
			id := option.HitPart.ID
			if id == "" {
				id = option.HitPart.Name
			}
			if id != "" {
				partArg = lua.LString(id)
			}
		}
		return b.L.CallByParam(lua.P{
			Fn:      fn,
			NRet:    0,
			Protect: true,
		}, ud, lua.LString(option.Label), partArg, pushInteractContext(b.L, option.Context))
	}
}

// dispatchProxyIntercept invokes OnInteractProxy on the exact struck child when
// the activation was forwarded through an explicit proxy. A truthy return
// consumes the event; false/nil lets the caller continue to the host handler.
func (b *LuaBridge) dispatchProxyIntercept(target *engine.GameObject, option spatial.InteractionOption, actor *engine.GameObject) (bool, error) {
	if b == nil || target == nil || option.HitPart == nil {
		return false, nil
	}
	if spatial.FindInteractableProxy(option.HitPart) == nil {
		return false, nil
	}
	contextArg := pushInteractContext(b.L, option.Context)
	args := []lua.LValue{
		gameObjectArg(b.L, target),
		gameObjectArg(b.L, actor),
		contextArg,
	}
	handled, _, err := b.callObjectHookHandled(b.L, option.HitPart, "OnInteractProxy", args)
	if err != nil {
		return false, err
	}
	if handled {
		return true, nil
	}
	if fn, ok := b.L.GetGlobal("OnInteractProxy").(*lua.LFunction); ok && fn != nil {
		pushGameObject(b.L, option.HitPart)
		selfArg := b.L.Get(-1)
		b.L.Pop(1)
		if err := b.L.CallByParam(lua.P{Fn: fn, NRet: 1, Protect: true}, selfArg, args[0], args[1], args[2]); err != nil {
			return false, err
		}
		result := b.L.Get(-1)
		b.L.Pop(1)
		if lua.LVAsBool(result) {
			return true, nil
		}
	}
	return false, nil
}

// dispatchInteract invokes a target component's Interact hook. Component hooks
// use (self, targetString, actor); a legacy global Interact function is used as
// a fallback with the same logical arguments. The target string is "toggle" for
// state toggles and "default" otherwise, unless the option explicitly sets one.
func (b *LuaBridge) dispatchInteract(target *engine.GameObject, option spatial.InteractionOption, actor *engine.GameObject) error {
	if target == nil {
		return nil
	}
	targetName := option.Target
	if targetName == "" {
		if option.Verb == spatial.VerbToggleState {
			targetName = "toggle"
		} else {
			targetName = "default"
		}
	}

	b.stateMu.Lock()
	defer b.stateMu.Unlock()

	contextArg := pushInteractContext(b.L, option.Context)
	args := []lua.LValue{
		lua.LString(targetName),
		gameObjectArg(b.L, actor),
		contextArg,
	}
	if count, err := b.callObjectHook(b.L, target, "Interact", args); err != nil {
		return err
	} else if count > 0 {
		return nil
	}

	// Backwards-compatible global hook form used by scene scripts.
	fn, ok := b.L.GetGlobal("Interact").(*lua.LFunction)
	if !ok || fn == nil {
		return nil
	}
	self := gameObjectArg(b.L, target)
	return b.L.CallByParam(lua.P{
		Fn:      fn,
		NRet:    0,
		Protect: true,
	}, self, args[0], args[1], args[2])
}

// BindInteractionController wires this LuaBridge as the Lua verb callback dispatcher for ctrl.
func (b *LuaBridge) BindInteractionController(ctrl *interaction.Controller) {
	if b == nil || ctrl == nil {
		return
	}
	ctrl.OnLuaVerb = b.newInteractionDispatcher(ctrl)
}

func pushInteractive(L *lua.LState, ic *spatial.InteractiveComponent) {
	if ic == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = ic
	L.SetMetatable(ud, L.GetTypeMetatable(luaInteractiveTypeName))
	L.Push(ud)
}

func checkInteractive(L *lua.LState, idx int) *spatial.InteractiveComponent {
	ud := L.CheckUserData(idx)
	if ic, ok := ud.Value.(*spatial.InteractiveComponent); ok && ic != nil {
		return ic
	}
	L.ArgError(idx, "InteractiveComponent expected")
	return nil
}

func pushInteractContext(L *lua.LState, ctx *spatial.InteractContext) lua.LValue {
	if L == nil {
		return lua.LNil
	}
	tbl := L.NewTable()
	if ctx == nil {
		return tbl
	}
	tbl.RawSetString("initiator_id", lua.LNumber(ctx.InitiatorID))
	tbl.RawSetString("hit_entity_id", lua.LNumber(ctx.HitEntityID))
	tbl.RawSetString("hit_entity_name", lua.LString(ctx.HitEntityName))
	tbl.RawSetString("hit_point", vec3ToTable(L, ctx.HitPoint))
	tbl.RawSetString("hit_normal", vec3ToTable(L, ctx.HitNormal))
	return tbl
}
