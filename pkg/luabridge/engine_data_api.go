package luabridge

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

// registerEngineDataAPIs installs generic, content-neutral Lua helpers used by
// JSON/Lua prop definitions. Nothing here knows about a lamp, drawer, or table.
func (b *LuaBridge) registerEngineDataAPIs() {
	tbl, _ := b.L.GetGlobal("Engine").(*lua.LTable)
	if tbl == nil {
		tbl = b.L.NewTable()
		b.L.SetGlobal("Engine", tbl)
	}

	b.L.SetField(tbl, "ReadJSON", b.L.NewFunction(func(L *lua.LState) int {
		path := strings.TrimSpace(L.CheckString(1))
		resolved := b.ResolveWorkspacePath(path)
		raw, err := os.ReadFile(resolved)
		if err != nil {
			L.RaiseError("ReadJSON %q: %v", path, err)
			return 0
		}
		var data any
		if err := json.Unmarshal(raw, &data); err != nil {
			L.RaiseError("ReadJSON %q: %v", path, err)
			return 0
		}
		L.Push(goValueToLua(L, data))
		return 1
	}))

	// Input cursor lock is a window capability only; player/camera behavior is
	// entirely Lua-owned.
	b.L.SetField(tbl, "SetCursorLocked", b.L.NewFunction(func(L *lua.LState) int {
		b.SetCursorLocked(L.CheckBool(1))
		b.ResetMouseTracking()
		return 0
	}))
	b.L.SetField(tbl, "ResetMouseTracking", b.L.NewFunction(func(L *lua.LState) int {
		b.ResetMouseTracking()
		return 0
	}))

	b.L.SetField(tbl, "SetCameraPosition", b.L.NewFunction(func(L *lua.LState) int {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil {
			return 0
		}
		scene.CameraManual = true
		if v, ok := luaTableVec3(L.Get(1)); ok {
			scene.Camera.Position = v
		} else {
			scene.Camera.Position = engine.NewVector3(
				float32(L.CheckNumber(1)), float32(L.CheckNumber(2)), float32(L.CheckNumber(3)),
			)
		}
		return 0
	}))
	b.L.SetField(tbl, "SetCameraTarget", b.L.NewFunction(func(L *lua.LState) int {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil {
			return 0
		}
		if v, ok := luaTableVec3(L.Get(1)); ok {
			scene.Camera.Target = v
		} else {
			scene.Camera.Target = engine.NewVector3(
				float32(L.CheckNumber(1)), float32(L.CheckNumber(2)), float32(L.CheckNumber(3)),
			)
		}
		return 0
	}))
	b.L.SetField(tbl, "GetCameraPosition", b.L.NewFunction(func(L *lua.LState) int {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goValueToLua(L, map[string]any{
			"x": scene.Camera.Position.X,
			"y": scene.Camera.Position.Y,
			"z": scene.Camera.Position.Z,
		}))
		return 1
	}))
	b.L.SetField(tbl, "GetCameraTarget", b.L.NewFunction(func(L *lua.LState) int {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(goValueToLua(L, map[string]any{
			"x": scene.Camera.Target.X,
			"y": scene.Camera.Target.Y,
			"z": scene.Camera.Target.Z,
		}))
		return 1
	}))

	b.L.SetField(tbl, "CreateGameObject", b.L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.OptString(1, "GameObject"))
		if name == "" {
			name = "GameObject"
		}
		id := name
		var opts *lua.LTable
		if L.GetTop() >= 2 && L.Get(2) != lua.LNil {
			opts = L.CheckTable(2)
			if v := opts.RawGetString("id"); v != lua.LNil && v.String() != "" {
				id = v.String()
			}
		}
		obj := engine.NewGameObject(id, name)
		tr := engine.NewTransformComponent()
		if opts != nil {
			if p, ok := luaTableVec3(opts.RawGetString("position")); ok {
				tr.SetPosition(p)
			}
			if r, ok := luaTableVec3(opts.RawGetString("rotation")); ok {
				tr.SetRotation(r)
			}
			if s, ok := luaTableVec3(opts.RawGetString("scale")); ok {
				tr.SetScale(s)
			}
			if active := opts.RawGetString("active"); active != lua.LNil {
				obj.Active = lua.LVAsBool(active)
			}
		}
		obj.AddComponent(tr)

		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene != nil {
			scene.AddObject(obj)
		}
		b.RegisterGameObject(obj.ID, obj)
		pushGameObject(L, obj)
		return 1
	}))

	b.L.SetField(tbl, "DestroyGameObject", b.L.NewFunction(func(L *lua.LState) int {
		var obj *engine.GameObject
		switch v := L.Get(1).(type) {
		case *lua.LUserData:
			obj, _ = v.Value.(*engine.GameObject)
		case lua.LString:
			obj = b.findSceneOrRegisteredObject(string(v))
		}
		if obj == nil {
			L.Push(lua.LFalse)
			return 1
		}
		b.destroyLuaGameObject(obj)
		L.Push(lua.LTrue)
		return 1
	}))

	b.L.SetField(tbl, "FindGameObject", b.L.NewFunction(func(L *lua.LState) int {
		obj := b.findSceneOrRegisteredObject(L.CheckString(1))
		pushGameObject(L, obj)
		return 1
	}))

	// Clear destroys every runtime child of the bound scene without destroying
	// the scene root, so a boot script can rebuild the scene from scratch.
	b.L.SetField(tbl, "Clear", b.L.NewFunction(func(L *lua.LState) int {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil || scene.Root == nil {
			L.Push(lua.LFalse)
			return 1
		}
		children := append([]*engine.GameObject(nil), scene.Root.Children...)
		for _, child := range children {
			b.destroyLuaGameObject(child)
		}
		L.Push(lua.LTrue)
		return 1
	}))

	// Reload clears the scene and invokes the supplied builder function.
	// The builder is responsible for creating the content it needs.
	b.L.SetField(tbl, "Reload", b.L.NewFunction(func(L *lua.LState) int {
		builder := L.CheckFunction(1)
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene == nil || scene.Root == nil {
			L.Push(lua.LFalse)
			return 1
		}
		children := append([]*engine.GameObject(nil), scene.Root.Children...)
		for _, child := range children {
			b.destroyLuaGameObject(child)
		}
		L.Push(builder)
		if err := L.PCall(0, 0, nil); err != nil {
			L.RaiseError("scene reload: %v", err)
		}
		L.Push(lua.LTrue)
		return 1
	}))
}

func (b *LuaBridge) destroyLuaGameObject(obj *engine.GameObject) {
	if b == nil || obj == nil {
		return
	}
	if obj.Parent != nil {
		obj.Parent.RemoveChild(obj)
	} else {
		b.dataMu.RLock()
		scene := b.scene
		b.dataMu.RUnlock()
		if scene != nil && scene.Root != nil {
			scene.Root.RemoveChild(obj)
		}
	}
	b.dataMu.Lock()
	var clear func(*engine.GameObject)
	clear = func(o *engine.GameObject) {
		if o == nil {
			return
		}
		delete(b.objects, o.ID)
		for _, child := range o.Children {
			clear(child)
		}
	}
	clear(obj)
	b.dataMu.Unlock()
	obj.Destroy()
	var detach func(*engine.GameObject)
	detach = func(o *engine.GameObject) {
		if o == nil {
			return
		}
		children := append([]*engine.GameObject(nil), o.Children...)
		for _, child := range children {
			if child.Parent != nil {
				child.Parent.RemoveChild(child)
			}
			detach(child)
		}
	}
	detach(obj)
}

func vec3LuaTable(L *lua.LState, x, y, z float32) *lua.LTable {
	return vec3ToTable(L, engine.NewVector3(x, y, z))
}

func luaTableVec3(v lua.LValue) (engine.Vector3, bool) {
	tbl, ok := v.(*lua.LTable)
	if !ok || tbl == nil {
		return engine.Vector3{}, false
	}
	// Accept {x,y,z}, {x=..., y=..., z=...}, or {1,2,3}.
	if tbl.Len() >= 3 {
		return engine.NewVector3(
			float32(lua.LVAsNumber(tbl.RawGetInt(1))),
			float32(lua.LVAsNumber(tbl.RawGetInt(2))),
			float32(lua.LVAsNumber(tbl.RawGetInt(3))),
		), true
	}
	if _, ok := tbl.RawGetString("x").(lua.LNumber); ok {
		return engine.NewVector3(
			float32(lua.LVAsNumber(tbl.RawGetString("x"))),
			float32(lua.LVAsNumber(tbl.RawGetString("y"))),
			float32(lua.LVAsNumber(tbl.RawGetString("z"))),
		), true
	}
	return engine.Vector3{}, false
}
