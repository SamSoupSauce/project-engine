package luabridge

import (
	"strconv"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	lua "github.com/yuin/gopher-lua"
)

const luaInteractableProxyTypeName = "InteractableProxy"

func (b *LuaBridge) registerInteractableProxyType() {
	mt := b.L.NewTypeMetatable(luaInteractableProxyTypeName)
	methods := b.L.NewTable()
	for name, fn := range interactableProxyMethods() {
		b.L.SetField(methods, name, b.L.NewFunction(fn))
	}
	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		proxy := checkInteractableProxy(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "target_entity_id", "TargetEntityID":
			L.Push(lua.LNumber(proxy.TargetEntityID))
		case "target_id", "TargetID":
			L.Push(lua.LString(proxy.TargetID))
		case "highlight_on_focus", "HighlightOnFocus":
			L.Push(lua.LBool(proxy.HighlightOnFocus))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__newindex", b.L.NewFunction(func(L *lua.LState) int {
		proxy := checkInteractableProxy(L, 1)
		key := L.CheckString(2)
		switch key {
		case "target_entity_id", "TargetEntityID":
			proxy.SetTargetEntityID(uint64(L.CheckNumber(3)))
		case "target_id", "TargetID":
			proxy.SetTargetID(L.CheckString(3))
		case "highlight_on_focus", "HighlightOnFocus":
			proxy.SetHighlight(L.CheckBool(3))
		default:
			L.RaiseError("InteractableProxy has no writable property %q", key)
		}
		return 0
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		proxy := checkInteractableProxy(L, 1)
		L.Push(lua.LString("InteractableProxy<target=" + proxy.TargetID + ">"))
		return 1
	}))
}

func interactableProxyMethods() map[string]lua.LGFunction {
	return map[string]lua.LGFunction{
		"SetTarget": func(L *lua.LState) int {
			proxy := checkInteractableProxy(L, 1)
			switch v := L.Get(2).(type) {
			case *lua.LUserData:
				if obj, ok := v.Value.(*engine.GameObject); ok && obj != nil {
					proxy.SetTarget(obj)
					return 0
				}
				L.ArgError(2, "GameObject or numeric target ID expected")
			case lua.LNumber:
				proxy.SetTargetEntityID(uint64(v))
			case lua.LString:
				proxy.SetTargetID(string(v))
			case *lua.LNilType:
				proxy.SetTarget(nil)
			default:
				L.ArgError(2, "GameObject, string, or numeric target ID expected")
			}
			return 0
		},
		"SetTargetEntityID": func(L *lua.LState) int {
			checkInteractableProxy(L, 1).SetTargetEntityID(uint64(L.CheckNumber(2)))
			return 0
		},
		"GetTargetEntityID": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkInteractableProxy(L, 1).TargetEntityID))
			return 1
		},
		"GetTargetID": func(L *lua.LState) int {
			L.Push(lua.LString(checkInteractableProxy(L, 1).TargetID))
			return 1
		},
		"GetTarget": func(L *lua.LState) int {
			proxy := checkInteractableProxy(L, 1)
			var scene engine.Scene
			if proxy.Owner != nil {
				scene = proxy.Owner.GetScene()
			}
			pushGameObject(L, proxy.ResolveTarget(scene))
			return 1
		},
		"SetHighlight": func(L *lua.LState) int {
			checkInteractableProxy(L, 1).SetHighlight(L.CheckBool(2))
			return 0
		},
		"SetHighlightOnFocus": func(L *lua.LState) int {
			checkInteractableProxy(L, 1).SetHighlight(L.CheckBool(2))
			return 0
		},
		"IsHighlightOnFocus": func(L *lua.LState) int {
			L.Push(lua.LBool(checkInteractableProxy(L, 1).HighlightOnFocus))
			return 1
		},
		// Numeric convenience aliases for authored scripts.
		"GetTargetEntityId": func(L *lua.LState) int {
			L.Push(lua.LString(strconv.FormatUint(checkInteractableProxy(L, 1).TargetEntityID, 10)))
			return 1
		},
	}
}

func pushInteractableProxy(L *lua.LState, proxy *spatial.InteractableProxy) {
	if L == nil {
		return
	}
	if proxy == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = proxy
	L.SetMetatable(ud, L.GetTypeMetatable(luaInteractableProxyTypeName))
	L.Push(ud)
}

func checkInteractableProxy(L *lua.LState, idx int) *spatial.InteractableProxy {
	ud := L.CheckUserData(idx)
	if proxy, ok := ud.Value.(*spatial.InteractableProxy); ok && proxy != nil {
		return proxy
	}
	L.ArgError(idx, "InteractableProxy expected")
	return nil
}
