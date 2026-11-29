package luabridge

import (
	"github.com/SamSoupSauce/project-engine/pkg/props"
	lua "github.com/yuin/gopher-lua"
)

func (b *LuaBridge) registerDrawerComponentTypes() {
	b.registerDrawerType()
	b.registerContainerGaterType()

	states := b.L.NewTable()
	b.L.SetField(states, "Closed", lua.LNumber(props.DrawerClosed))
	b.L.SetField(states, "Opening", lua.LNumber(props.DrawerOpening))
	b.L.SetField(states, "Open", lua.LNumber(props.DrawerOpen))
	b.L.SetField(states, "Closing", lua.LNumber(props.DrawerClosing))
	b.L.SetGlobal("DrawerState", states)
}

func (b *LuaBridge) registerDrawerType() {
	mt := b.L.NewTypeMetatable(luaDrawerTypeName)
	methods := b.L.NewTable()
	for name, fn := range drawerMethods() {
		b.L.SetField(methods, name, b.L.NewFunction(fn))
	}
	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		d := checkDrawerComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "slide_axis", "SlideAxis":
			L.Push(vec3LuaTable(L, d.SlideAxis.X, d.SlideAxis.Y, d.SlideAxis.Z))
		case "max_travel", "MaxTravel":
			L.Push(lua.LNumber(d.MaxTravel))
		case "open_speed", "OpenSpeed":
			L.Push(lua.LNumber(d.OpenSpeed))
		case "close_speed", "CloseSpeed":
			L.Push(lua.LNumber(d.CloseSpeed))
		case "current_ext", "CurrentExt":
			L.Push(lua.LNumber(d.CurrentExt))
		case "state", "State":
			L.Push(lua.LNumber(d.State))
		case "locked", "Locked":
			L.Push(lua.LBool(d.Locked))
		case "open_sound", "OpenSound":
			L.Push(lua.LString(d.OpenSound))
		case "close_sound", "CloseSound":
			L.Push(lua.LString(d.CloseSound))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		d := checkDrawerComponent(L, 1)
		L.Push(lua.LString("Drawer<state=" + drawerStateString(d.State) + ">"))
		return 1
	}))
}

func (b *LuaBridge) registerContainerGaterType() {
	mt := b.L.NewTypeMetatable(luaGaterTypeName)
	methods := b.L.NewTable()
	b.L.SetField(methods, "SetWakeRadius", b.L.NewFunction(func(L *lua.LState) int {
		g := checkContainerGater(L, 1)
		g.WakeRadius = float32(L.CheckNumber(2))
		if g.WakeRadius <= 0 {
			g.WakeRadius = 1
		}
		return 0
	}))
	b.L.SetField(methods, "GetWakeRadius", b.L.NewFunction(func(L *lua.LState) int {
		g := checkContainerGater(L, 1)
		L.Push(lua.LNumber(g.WakeRadius))
		return 1
	}))
	b.L.SetField(methods, "GetContentCount", b.L.NewFunction(func(L *lua.LState) int {
		g := checkContainerGater(L, 1)
		L.Push(lua.LNumber(len(g.Contents)))
		return 1
	}))
	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		g := checkContainerGater(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "wake_radius", "WakeRadius":
			L.Push(lua.LNumber(g.WakeRadius))
		case "content_count", "ContentCount":
			L.Push(lua.LNumber(len(g.Contents)))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
}

func drawerMethods() map[string]lua.LGFunction {
	return map[string]lua.LGFunction{
		"Toggle": func(L *lua.LState) int {
			checkDrawerComponent(L, 1).Toggle()
			return 0
		},
		"Open": func(L *lua.LState) int {
			checkDrawerComponent(L, 1).Open()
			return 0
		},
		"Close": func(L *lua.LState) int {
			checkDrawerComponent(L, 1).Close()
			return 0
		},
		"IsOpen": func(L *lua.LState) int {
			L.Push(lua.LBool(checkDrawerComponent(L, 1).IsOpen()))
			return 1
		},
		"IsLocked": func(L *lua.LState) int {
			L.Push(lua.LBool(checkDrawerComponent(L, 1).IsLocked()))
			return 1
		},
		"SetLocked": func(L *lua.LState) int {
			checkDrawerComponent(L, 1).SetLocked(L.CheckBool(2))
			return 0
		},
		"GetState": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkDrawerComponent(L, 1).State))
			return 1
		},
		"GetCurrentExt": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkDrawerComponent(L, 1).CurrentExt))
			return 1
		},
		"GetNormalized": func(L *lua.LState) int {
			L.Push(lua.LNumber(checkDrawerComponent(L, 1).Normalized()))
			return 1
		},
	}
}

func pushDrawerComponent(L *lua.LState, d *props.DrawerComponent) {
	if d == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = d
	L.SetMetatable(ud, L.GetTypeMetatable(luaDrawerTypeName))
	L.Push(ud)
}

func checkDrawerComponent(L *lua.LState, idx int) *props.DrawerComponent {
	ud := L.CheckUserData(idx)
	if d, ok := ud.Value.(*props.DrawerComponent); ok && d != nil {
		return d
	}
	L.ArgError(idx, "Drawer expected")
	return nil
}

func pushContainerGater(L *lua.LState, g *props.LODContainerGater) {
	if g == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = g
	L.SetMetatable(ud, L.GetTypeMetatable(luaGaterTypeName))
	L.Push(ud)
}

func checkContainerGater(L *lua.LState, idx int) *props.LODContainerGater {
	ud := L.CheckUserData(idx)
	if g, ok := ud.Value.(*props.LODContainerGater); ok && g != nil {
		return g
	}
	L.ArgError(idx, "LODContainerGater expected")
	return nil
}

func vec3LuaTable(L *lua.LState, x, y, z float32) *lua.LTable {
	tbl := L.NewTable()
	tbl.RawSetString("x", lua.LNumber(x))
	tbl.RawSetString("y", lua.LNumber(y))
	tbl.RawSetString("z", lua.LNumber(z))
	return tbl
}

func drawerStateString(state props.DrawerState) string {
	switch state {
	case props.DrawerClosed:
		return "Closed"
	case props.DrawerOpening:
		return "Opening"
	case props.DrawerOpen:
		return "Open"
	case props.DrawerClosing:
		return "Closing"
	default:
		return "Unknown"
	}
}
