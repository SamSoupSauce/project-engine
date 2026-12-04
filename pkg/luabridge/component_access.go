package luabridge

import (
	"fmt"
	"reflect"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	lua "github.com/yuin/gopher-lua"
)

const (
	luaComponentClassTypeName   = "ComponentClass"
	luaTransformTypeName        = "Transform"
	luaMeshTypeName             = "Mesh"
	luaMeshRenderableTypeName   = "MeshRenderable"
	luaRigidBodyTypeName        = "RigidBody"
	luaScriptComponentTypeName  = "ScriptComponent"
	luaPointLightTypeName       = "PointLight"
	luaSpotLightTypeName        = "SpotLight"
	luaDirectionalLightTypeName = "DirectionalLight"
	luaSunLightTypeName         = "SunLight"
	luaMaterialTypeName         = "Material"
	luaConstraintTypeName       = "Constraint"
	luaCharacterTypeName        = "CharacterController"
)

// ComponentClass represents a Lua component class constant (e.g., Mesh, Transform, or custom Lua Component).
type ComponentClass struct {
	Name      string
	GoType    string
	Proto     *lua.LTable
	CustomDef *LuaComponentDef
	Bridge    *LuaBridge
}

func (b *LuaBridge) registerComponentTypes() {
	b.registerComponentClassGlobals()
	b.registerTransformComponentType()
	b.registerMeshComponentType()
	b.registerMeshRenderableType()
	b.registerRigidBodyType()
	b.registerScriptComponentType()
	b.registerLightComponentTypes()
	b.registerDirectionalLightType()
	b.registerSunLightType()
	b.registerMaterialComponentType()
	b.registerConstraintComponentType()
	b.registerCharacterControllerType()
}

func (b *LuaBridge) registerComponentClassGlobals() {
	mt := b.L.NewTypeMetatable(luaComponentClassTypeName)
	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		cc := checkComponentClass(L, 1)
		key := L.CheckString(2)
		switch key {
		case "name", "Name", "__name":
			L.Push(lua.LString(cc.Name))
		case "go_type", "GoType":
			L.Push(lua.LString(cc.GoType))
		case "__defaults":
			if cc.CustomDef != nil {
				tbl := L.NewTable()
				for _, k := range cc.CustomDef.FieldNames {
					tbl.RawSetString(k, cloneLuaValue(L, cc.CustomDef.Defaults[k]))
				}
				L.Push(tbl)
			} else {
				L.Push(lua.LNil)
			}
		case "__hooks":
			if cc.CustomDef != nil {
				tbl := L.NewTable()
				for _, h := range cc.CustomDef.HookNames {
					sigTbl := L.NewTable()
					for i, argType := range cc.CustomDef.Hooks[h] {
						sigTbl.RawSetInt(i+1, lua.LString(argType))
					}
					tbl.RawSetString(h, sigTbl)
				}
				L.Push(tbl)
			} else {
				L.Push(lua.LNil)
			}
		case "new":
			if cc.CustomDef != nil {
				L.Push(L.NewFunction(func(L2 *lua.LState) int {
					var entity *engine.GameObject
					argIdx := 1
					if L2.GetTop() >= 1 {
						if ud, ok := L2.Get(1).(*lua.LUserData); ok && ud != nil {
							if _, isClass := ud.Value.(*ComponentClass); isClass {
								argIdx = 2
							}
						}
					}
					if L2.GetTop() >= argIdx && L2.Get(argIdx) != lua.LNil {
						entity = checkGameObject(L2, argIdx)
					}
					var overrides *lua.LTable
					if L2.GetTop() >= argIdx+1 && L2.Get(argIdx+1) != lua.LNil {
						overrides = L2.CheckTable(argIdx + 1)
					}
					lc := b.newLuaComponent(cc.CustomDef, overrides)
					if entity != nil {
						entity.AddComponent(lc)
					}
					pushLuaComponent(L2, lc)
					return 1
				}))
			} else {
				L.Push(lua.LNil)
			}
		case "help", "Help":
			L.Push(L.NewFunction(func(L2 *lua.LState) int {
				c := checkComponentClass(L2, 1)
				L2.Push(lua.LString(b.formatComponentClassHelp(c)))
				return 1
			}))
		default:
			if cc.Proto != nil {
				if val := cc.Proto.RawGetString(key); val != lua.LNil {
					L.Push(val)
					return 1
				}
			}
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__newindex", b.L.NewFunction(func(L *lua.LState) int {
		cc := checkComponentClass(L, 1)
		key := L.CheckString(2)
		switch key {
		case "name", "Name", "go_type", "GoType", "__name", "__defaults", "__hooks", "new", "help", "Help":
			L.RaiseError("component class %s is read-only", cc.Name)
			return 0
		}
		val := L.Get(3)
		if cc.CustomDef != nil || val.Type() == lua.LTFunction {
			if cc.Proto == nil {
				cc.Proto = L.NewTable()
			}
			cc.Proto.RawSetString(key, val)
			return 0
		}
		L.RaiseError("component class %s is read-only", cc.Name)
		return 0
	}))
	b.L.SetField(mt, "__eq", b.L.NewFunction(func(L *lua.LState) int {
		ud1, ok1 := L.Get(1).(*lua.LUserData)
		ud2, ok2 := L.Get(2).(*lua.LUserData)
		if !ok1 || !ok2 {
			L.Push(lua.LFalse)
			return 1
		}
		c1, _ := ud1.Value.(*ComponentClass)
		c2, _ := ud2.Value.(*ComponentClass)
		L.Push(lua.LBool(c1 != nil && c2 != nil && c1.Name == c2.Name))
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		cc := checkComponentClass(L, 1)
		L.Push(lua.LString(fmt.Sprintf("Class<%s (%s)>", cc.Name, cc.GoType)))
		return 1
	}))

	classDefs := []struct {
		globalNames []string
		canonName   string
		goType      string
	}{
		{[]string{"Transform", "TransformComponent"}, "Transform", "*engine.TransformComponent"},
		{[]string{"Mesh", "MeshComponent"}, "Mesh", "*engine.MeshComponent"},
		{[]string{"MeshRenderable"}, "MeshRenderable", "*engine.MeshRenderable"},
		{[]string{"Renderable"}, "Renderable", "*engine.Renderable"},
		{[]string{"Renderable2D"}, "Renderable2D", "*engine.Renderable2D"},
		{[]string{"RigidBody"}, "RigidBody", "*spatial.RigidBody"},
		{[]string{"CharacterController"}, "CharacterController", "*spatial.CharacterController"},
		{[]string{"InteractiveComponent", "Interactive"}, "InteractiveComponent", "*spatial.InteractiveComponent"},
		{[]string{"InteractableProxy", "InteractiveProxy"}, "InteractableProxy", "*spatial.InteractableProxy"},
		{[]string{"FractureComponent", "Fracture"}, "FractureComponent", "*spatial.FractureComponent"},
		{[]string{"ScriptComponent"}, "ScriptComponent", "*luabridge.ScriptComponent"},
		{[]string{"PointLight", "PointLightComponent"}, "PointLight", "*components.PointLightComponent"},
		{[]string{"SpotLight", "SpotLightComponent"}, "SpotLight", "*components.SpotLightComponent"},
		{[]string{"DirectionalLight", "DirectionalLightComponent"}, "DirectionalLight", "*components.DirectionalLightComponent"},
		{[]string{"SunLight", "SunLightComponent"}, "SunLight", "*components.SunLightComponent"},
		{[]string{"Material", "MaterialComponent"}, "Material", "*components.MaterialComponent"},
		{[]string{"Constraint", "ConstraintComponent"}, "Constraint", "*components.ConstraintComponent"},
	}

	for _, def := range classDefs {
		cc := &ComponentClass{
			Name:   def.canonName,
			GoType: def.goType,
			Proto:  b.L.NewTable(),
			Bridge: b,
		}
		b.dataMu.Lock()
		b.componentClasses[def.canonName] = cc
		b.dataMu.Unlock()

		ud := b.L.NewUserData()
		ud.Value = cc
		b.L.SetMetatable(ud, mt)
		for _, gName := range def.globalNames {
			b.L.SetGlobal(gName, ud)
		}
	}
}

func (b *LuaBridge) wrapBuiltinComponentMetatables() {
	metatableToCanon := map[string]string{
		luaTransformTypeName:         "Transform",
		luaMeshTypeName:              "Mesh",
		luaMeshRenderableTypeName:    "MeshRenderable",
		luaRenderableTypeName:        "Renderable",
		luaRenderable2DTypeName:      "Renderable2D",
		luaRigidBodyTypeName:         "RigidBody",
		luaInteractiveTypeName:       "InteractiveComponent",
		luaInteractableProxyTypeName: "InteractableProxy",
		luaFractureTypeName:          "FractureComponent",
		luaScriptComponentTypeName:   "ScriptComponent",
		luaPointLightTypeName:        "PointLight",
		luaSpotLightTypeName:         "SpotLight",
		luaDirectionalLightTypeName:  "DirectionalLight",
		luaSunLightTypeName:          "SunLight",
		luaMaterialTypeName:          "Material",
		luaConstraintTypeName:        "Constraint",
		luaCharacterTypeName:         "CharacterController",
	}

	for mtName, canonName := range metatableToCanon {
		b.dataMu.RLock()
		cc := b.componentClasses[canonName]
		b.dataMu.RUnlock()
		if cc == nil || cc.Proto == nil {
			continue
		}
		mtVal := b.L.GetTypeMetatable(mtName)
		mt, ok := mtVal.(*lua.LTable)
		if !ok || mt == nil {
			continue
		}
		origIndex := mt.RawGetString("__index")
		proto := cc.Proto
		b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
			if fn, ok := origIndex.(*lua.LFunction); ok {
				L.Push(fn)
				L.Push(L.Get(1))
				L.Push(L.Get(2))
				L.Call(2, 1)
				if res := L.Get(-1); res != lua.LNil {
					return 1
				}
				L.Pop(1)
			}
			key := L.CheckString(2)
			if m := proto.RawGetString(key); m != lua.LNil {
				L.Push(m)
				return 1
			}
			L.Push(lua.LNil)
			return 1
		}))
	}
}

func checkComponentClass(L *lua.LState, idx int) *ComponentClass {
	ud := L.CheckUserData(idx)
	if cc, ok := ud.Value.(*ComponentClass); ok && cc != nil {
		return cc
	}
	L.ArgError(idx, "ComponentClass expected")
	return nil
}

func resolveComponentArg(L *lua.LState, idx int) string {
	val := L.Get(idx)
	if ud, ok := val.(*lua.LUserData); ok && ud != nil {
		if cc, ok := ud.Value.(*ComponentClass); ok && cc != nil {
			return cc.Name
		}
		L.ArgError(idx, "component class constant or type name string expected")
		return ""
	}
	if s, ok := val.(lua.LString); ok {
		return resolveComponentAlias(string(s))
	}
	L.ArgError(idx, "component class constant or type name string expected")
	return ""
}

func (b *LuaBridge) registerTransformComponentType() {
	mt := b.L.NewTypeMetatable(luaTransformTypeName)

	methods := b.L.NewTable()
	for name, fn := range transformComponentMethods() {
		b.L.SetField(methods, name, b.L.NewFunction(fn))
	}

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		tc := checkTransformComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		pos := tc.GetPosition()
		switch key {
		case "position", "Position", "location", "Location":
			L.Push(vec3ToTable(L, pos))
		case "rotation", "Rotation":
			L.Push(vec3ToTable(L, tc.GetRotation()))
		case "scale", "Scale":
			L.Push(vec3ToTable(L, tc.GetScale()))
		case "x", "X":
			L.Push(lua.LNumber(pos.X))
		case "y", "Y":
			L.Push(lua.LNumber(pos.Y))
		case "z", "Z":
			L.Push(lua.LNumber(pos.Z))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))

	b.L.SetField(mt, "__newindex", b.L.NewFunction(func(L *lua.LState) int {
		tc := checkTransformComponent(L, 1)
		key := L.CheckString(2)
		switch key {
		case "position", "Position", "location", "Location":
			tc.SetPosition(tableToVec3(L, L.CheckTable(3)))
		case "rotation", "Rotation":
			tc.SetRotation(tableToVec3(L, L.CheckTable(3)))
		case "scale", "Scale":
			tc.SetScale(tableToVec3(L, L.CheckTable(3)))
		case "x", "X":
			p := tc.GetPosition()
			p.X = float32(L.CheckNumber(3))
			tc.SetPosition(p)
		case "y", "Y":
			p := tc.GetPosition()
			p.Y = float32(L.CheckNumber(3))
			tc.SetPosition(p)
		case "z", "Z":
			p := tc.GetPosition()
			p.Z = float32(L.CheckNumber(3))
			tc.SetPosition(p)
		default:
			L.RaiseError("Transform has no writable property %q", key)
		}
		return 0
	}))

	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		tc := checkTransformComponent(L, 1)
		L.Push(lua.LString(SerializeComponentJSON(tc)))
		return 1
	}))
}

func transformComponentMethods() map[string]lua.LGFunction {
	return map[string]lua.LGFunction{
		"GetPosition": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			p := tc.GetPosition()
			L.Push(lua.LNumber(p.X))
			L.Push(lua.LNumber(p.Y))
			L.Push(lua.LNumber(p.Z))
			return 3
		},
		"SetPosition": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.SetPosition(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"GetLocation": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			L.Push(vec3ToTable(L, tc.GetPosition()))
			return 1
		},
		"SetLocation": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.SetPosition(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"Translate": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.Translate(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"ParentTranslate": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			delta := parseVec3Args(L, 2)
			if tc.Owner != nil {
				tc.Owner.ParentTranslate(delta)
			} else {
				tc.Translate(delta)
			}
			return 0
		},
		"JointTranslate": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.JointTranslate(parseVec3Args(L, 2))
			return 0
		},
		"GetRotation": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			r := tc.GetRotation()
			L.Push(lua.LNumber(r.X))
			L.Push(lua.LNumber(r.Y))
			L.Push(lua.LNumber(r.Z))
			return 3
		},
		"SetRotation": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.SetRotation(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"GetScale": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			s := tc.GetScale()
			L.Push(lua.LNumber(s.X))
			L.Push(lua.LNumber(s.Y))
			L.Push(lua.LNumber(s.Z))
			return 3
		},
		"SetScale": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			tc.SetScale(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"GetWorldPosition": func(L *lua.LState) int {
			tc := checkTransformComponent(L, 1)
			wp := tc.WorldTransform().Position
			L.Push(lua.LNumber(wp.X))
			L.Push(lua.LNumber(wp.Y))
			L.Push(lua.LNumber(wp.Z))
			return 3
		},
	}
}

func (b *LuaBridge) registerRigidBodyType() {
	mt := b.L.NewTypeMetatable(luaRigidBodyTypeName)
	methods := b.L.NewTable()
	for name, fn := range rigidBodyMethods() {
		b.L.SetField(methods, name, b.L.NewFunction(fn))
	}

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		rb := checkRigidBody(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "id", "ID":
			L.Push(lua.LString(rb.ID))
		case "mass", "Mass":
			L.Push(lua.LNumber(rb.Mass))
		case "body_id", "BodyID":
			L.Push(lua.LNumber(rb.BodyID))
		case "active", "Active":
			L.Push(lua.LBool(rb.IsActive()))
		case "grounded", "Grounded":
			L.Push(lua.LBool(rb.IsGrounded()))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))

	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		rb := checkRigidBody(L, 1)
		L.Push(lua.LString(SerializeComponentJSON(rb)))
		return 1
	}))
}

func rigidBodyMethods() map[string]lua.LGFunction {
	return map[string]lua.LGFunction{
		"GetID": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LString(rb.ID))
			return 1
		},
		"GetMass": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LNumber(rb.Mass))
			return 1
		},
		"GetBodyType": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LNumber(rb.BodyType))
			return 1
		},
		"GetPosition": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			p := rb.GetPosition()
			L.Push(lua.LNumber(p.X))
			L.Push(lua.LNumber(p.Y))
			L.Push(lua.LNumber(p.Z))
			return 3
		},
		"SetPosition": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			rb.SetPosition(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"GetVelocity": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			v := rb.GetVelocity()
			L.Push(lua.LNumber(v.X))
			L.Push(lua.LNumber(v.Y))
			L.Push(lua.LNumber(v.Z))
			return 3
		},
		"SetVelocity": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			rb.SetVelocity(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"AddImpulse": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			rb.AddImpulse(engine.NewVector3(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))))
			return 0
		},
		"IsActive": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LBool(rb.IsActive()))
			return 1
		},
		"IsGrounded": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LBool(rb.IsGrounded()))
			return 1
		},
		"GetUserData": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			L.Push(lua.LNumber(rb.GetUserData()))
			return 1
		},
		"SetUserData": func(L *lua.LState) int {
			rb := checkRigidBody(L, 1)
			rb.SetUserData(uint32(L.CheckInt(2)))
			return 0
		},
	}
}

func (b *LuaBridge) registerScriptComponentType() {
	mt := b.L.NewTypeMetatable(luaScriptComponentTypeName)
	methods := b.L.NewTable()
	b.L.SetField(methods, "GetScriptPath", b.L.NewFunction(func(L *lua.LState) int {
		sc := checkScriptComponent(L, 1)
		L.Push(lua.LString(sc.ScriptPath))
		return 1
	}))
	b.L.SetField(methods, "GetScriptName", b.L.NewFunction(func(L *lua.LState) int {
		sc := checkScriptComponent(L, 1)
		L.Push(lua.LString(sc.ScriptName))
		return 1
	}))

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		sc := checkScriptComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "script_path", "ScriptPath":
			L.Push(lua.LString(sc.ScriptPath))
		case "script_name", "ScriptName":
			L.Push(lua.LString(sc.ScriptName))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
}

func (b *LuaBridge) registerLightComponentTypes() {
	b.registerLightType(luaPointLightTypeName, func(L *lua.LState, idx int) *components.LightBase {
		return checkPointLight(L, idx).Base()
	}, false)
	b.registerLightType(luaSpotLightTypeName, func(L *lua.LState, idx int) *components.LightBase {
		return checkSpotLight(L, idx).Base()
	}, true)
}

func (b *LuaBridge) registerDirectionalLightType() {
	mt := b.L.NewTypeMetatable(luaDirectionalLightTypeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }
	directional := func(L *lua.LState, idx int) *components.DirectionalLightComponent {
		return checkDirectionalLight(L, idx)
	}
	set("SetColor", func(L *lua.LState) int {
		directional(L, 1).SetColor(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4)))
		return 0
	})
	set("GetColor", func(L *lua.LState) int {
		c := directional(L, 1)
		L.Push(lua.LNumber(c.Color[0]))
		L.Push(lua.LNumber(c.Color[1]))
		L.Push(lua.LNumber(c.Color[2]))
		return 3
	})
	set("SetIntensity", func(L *lua.LState) int { directional(L, 1).SetIntensity(float32(L.CheckNumber(2))); return 0 })
	set("GetIntensity", func(L *lua.LState) int { L.Push(lua.LNumber(directional(L, 1).Intensity)); return 1 })
	set("SetEnabled", func(L *lua.LState) int { directional(L, 1).SetEnabled(L.CheckBool(2)); return 0 })
	set("IsEnabled", func(L *lua.LState) int { L.Push(lua.LBool(directional(L, 1).Enabled)); return 1 })
	set("SetDirection", func(L *lua.LState) int {
		d := directional(L, 1)
		d.Direction = [3]float32{float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))}
		return 0
	})
	set("GetDirection", func(L *lua.LState) int {
		d := directional(L, 1)
		L.Push(lua.LNumber(d.Direction[0]))
		L.Push(lua.LNumber(d.Direction[1]))
		L.Push(lua.LNumber(d.Direction[2]))
		return 3
	})
	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		d := directional(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "color", "Color":
			L.Push(vec3LuaTable(L, d.Color[0], d.Color[1], d.Color[2]))
		case "intensity", "Intensity":
			L.Push(lua.LNumber(d.Intensity))
		case "enabled", "Enabled":
			L.Push(lua.LBool(d.Enabled))
		case "direction", "Direction":
			L.Push(vec3LuaTable(L, d.Direction[0], d.Direction[1], d.Direction[2]))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int { L.Push(lua.LString("DirectionalLight")); return 1 }))
}

func (b *LuaBridge) registerSunLightType() {
	mt := b.L.NewTypeMetatable(luaSunLightTypeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }
	sun := func(L *lua.LState, idx int) *components.SunLightComponent { return checkSunLight(L, idx) }

	set("SetColor", func(L *lua.LState) int {
		s := sun(L, 1)
		s.SetColor(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4)))
		return 0
	})
	set("GetColor", func(L *lua.LState) int {
		s := sun(L, 1)
		L.Push(lua.LNumber(s.Color[0]))
		L.Push(lua.LNumber(s.Color[1]))
		L.Push(lua.LNumber(s.Color[2]))
		return 3
	})
	set("SetIntensity", func(L *lua.LState) int { sun(L, 1).SetIntensity(float32(L.CheckNumber(2))); return 0 })
	set("GetIntensity", func(L *lua.LState) int { L.Push(lua.LNumber(sun(L, 1).Intensity)); return 1 })
	set("SetEnabled", func(L *lua.LState) int { sun(L, 1).SetEnabled(L.CheckBool(2)); return 0 })
	set("IsEnabled", func(L *lua.LState) int { L.Push(lua.LBool(sun(L, 1).Enabled)); return 1 })
	set("SetTimeOfDay", func(L *lua.LState) int {
		sun(L, 1).SetTimeOfDay(float32(L.CheckNumber(2)))
		return 0
	})
	set("GetTimeOfDay", func(L *lua.LState) int { L.Push(lua.LNumber(sun(L, 1).GetTimeOfDay())); return 1 })
	set("SetTimeScale", func(L *lua.LState) int {
		sun(L, 1).SetTimeScale(float32(L.CheckNumber(2)))
		return 0
	})
	set("GetTimeScale", func(L *lua.LState) int { L.Push(lua.LNumber(sun(L, 1).GetTimeScale())); return 1 })
	set("AdvanceTime", func(L *lua.LState) int {
		sun(L, 1).AdvanceTime(float32(L.CheckNumber(2)))
		return 0
	})
	set("IsDaytime", func(L *lua.LState) int { L.Push(lua.LBool(sun(L, 1).IsDaytime())); return 1 })

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		s := sun(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "color", "Color":
			L.Push(vec3LuaTable(L, s.Color[0], s.Color[1], s.Color[2]))
		case "intensity", "Intensity":
			L.Push(lua.LNumber(s.Intensity))
		case "enabled", "Enabled":
			L.Push(lua.LBool(s.Enabled))
		case "direction", "Direction":
			L.Push(vec3LuaTable(L, s.Direction[0], s.Direction[1], s.Direction[2]))
		case "time_of_day", "TimeOfDay":
			L.Push(lua.LNumber(s.TimeOfDay))
		case "time_scale", "TimeScale":
			L.Push(lua.LNumber(s.TimeScale))
		case "sunrise_hour", "SunriseHour":
			L.Push(lua.LNumber(s.SunriseHour))
		case "sunset_hour", "SunsetHour":
			L.Push(lua.LNumber(s.SunsetHour))
		case "dawn_color", "DawnColor":
			L.Push(vec3LuaTable(L, s.DawnColor[0], s.DawnColor[1], s.DawnColor[2]))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString("SunLight"))
		return 1
	}))
}

func (b *LuaBridge) registerLightType(typeName string, base func(*lua.LState, int) *components.LightBase, isSpot bool) {
	mt := b.L.NewTypeMetatable(typeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }

	set("SetColor", func(L *lua.LState) int {
		l := base(L, 1)
		l.SetColor(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4)))
		return 0
	})
	set("GetColor", func(L *lua.LState) int {
		l := base(L, 1)
		L.Push(lua.LNumber(l.Color[0]))
		L.Push(lua.LNumber(l.Color[1]))
		L.Push(lua.LNumber(l.Color[2]))
		return 3
	})
	set("SetIntensity", func(L *lua.LState) int {
		base(L, 1).SetIntensity(float32(L.CheckNumber(2)))
		return 0
	})
	set("GetIntensity", func(L *lua.LState) int {
		L.Push(lua.LNumber(base(L, 1).Intensity))
		return 1
	})
	set("SetEnabled", func(L *lua.LState) int {
		base(L, 1).SetEnabled(L.CheckBool(2))
		return 0
	})
	set("IsEnabled", func(L *lua.LState) int {
		L.Push(lua.LBool(base(L, 1).Enabled))
		return 1
	})
	set("SetRange", func(L *lua.LState) int {
		base(L, 1).Range = float32(L.CheckNumber(2))
		return 0
	})
	set("GetRange", func(L *lua.LState) int {
		L.Push(lua.LNumber(base(L, 1).Range))
		return 1
	})
	if isSpot {
		set("SetConeAngles", func(L *lua.LState) int {
			s := checkSpotLight(L, 1)
			s.InnerConeAngle = float32(L.CheckNumber(2))
			s.OuterConeAngle = float32(L.CheckNumber(3))
			return 0
		})
		set("GetDirection", func(L *lua.LState) int {
			s := checkSpotLight(L, 1)
			L.Push(lua.LNumber(s.Direction[0]))
			L.Push(lua.LNumber(s.Direction[1]))
			L.Push(lua.LNumber(s.Direction[2]))
			return 3
		})
		set("SetDirection", func(L *lua.LState) int {
			s := checkSpotLight(L, 1)
			s.Direction = [3]float32{float32(L.CheckNumber(2)), float32(L.CheckNumber(3)), float32(L.CheckNumber(4))}
			return 0
		})
	}

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		l := base(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "color", "Color":
			L.Push(vec3ToTable(L, engine.NewVector3(l.Color[0], l.Color[1], l.Color[2])))
		case "intensity", "Intensity":
			L.Push(lua.LNumber(l.Intensity))
		case "range", "Range":
			L.Push(lua.LNumber(l.Range))
		case "enabled", "Enabled":
			L.Push(lua.LBool(l.Enabled))
		case "cast_shadows", "CastShadows":
			L.Push(lua.LBool(l.CastShadows))
		default:
			if isSpot {
				s := checkSpotLight(L, 1)
				switch key {
				case "inner_cone_angle", "InnerConeAngle":
					L.Push(lua.LNumber(s.InnerConeAngle))
					return 1
				case "outer_cone_angle", "OuterConeAngle":
					L.Push(lua.LNumber(s.OuterConeAngle))
					return 1
				case "direction", "Direction":
					L.Push(vec3ToTable(L, engine.NewVector3(s.Direction[0], s.Direction[1], s.Direction[2])))
					return 1
				}
			}
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString(typeName))
		return 1
	}))
}

func (b *LuaBridge) registerMaterialComponentType() {
	mt := b.L.NewTypeMetatable(luaMaterialTypeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }
	set("GetID", func(L *lua.LState) int {
		m := checkMaterialComponent(L, 1)
		L.Push(lua.LString(m.MaterialID))
		return 1
	})
	set("GetDensity", func(L *lua.LState) int {
		L.Push(lua.LNumber(checkMaterialComponent(L, 1).GetDensity()))
		return 1
	})
	set("GetFriction", func(L *lua.LState) int {
		L.Push(lua.LNumber(checkMaterialComponent(L, 1).GetFriction()))
		return 1
	})
	set("GetFuelValue", func(L *lua.LState) int {
		L.Push(lua.LNumber(checkMaterialComponent(L, 1).GetFuelValue()))
		return 1
	})
	set("HasTag", func(L *lua.LState) int {
		L.Push(lua.LBool(checkMaterialComponent(L, 1).HasCraftingTag(L.CheckString(2))))
		return 1
	})
	set("has_tag", func(L *lua.LState) int {
		L.Push(lua.LBool(checkMaterialComponent(L, 1).HasCraftingTag(L.CheckString(2))))
		return 1
	})
	set("get_density", func(L *lua.LState) int {
		L.Push(lua.LNumber(checkMaterialComponent(L, 1).GetDensity()))
		return 1
	})
	set("GetTint", func(L *lua.LState) int {
		tint, _, _ := checkMaterialComponent(L, 1).RenderTint()
		L.Push(lua.LNumber(tint[0]))
		L.Push(lua.LNumber(tint[1]))
		L.Push(lua.LNumber(tint[2]))
		return 3
	})
	set("SetTint", func(L *lua.LState) int {
		checkMaterialComponent(L, 1).SetTint(
			float32(L.CheckNumber(2)),
			float32(L.CheckNumber(3)),
			float32(L.CheckNumber(4)),
		)
		return 0
	})
	set("ClearTint", func(L *lua.LState) int {
		checkMaterialComponent(L, 1).ClearTint()
		return 0
	})
	set("SetAlpha", func(L *lua.LState) int {
		m := checkMaterialComponent(L, 1)
		m.Alpha = float32(L.CheckNumber(2))
		m.HasAlpha = true
		return 0
	})
	set("GetAlpha", func(L *lua.LState) int {
		m := checkMaterialComponent(L, 1)
		a, _, _ := m.RenderAlpha()
		L.Push(lua.LNumber(a))
		return 1
	})
	set("SetEmissive", func(L *lua.LState) int {
		checkMaterialComponent(L, 1).Emissive = float32(L.CheckNumber(2))
		return 0
	})
	set("GetEmissive", func(L *lua.LState) int {
		L.Push(lua.LNumber(checkMaterialComponent(L, 1).Emissive))
		return 1
	})
	set("SetTwoSided", func(L *lua.LState) int {
		checkMaterialComponent(L, 1).TwoSided = L.CheckBool(2)
		return 0
	})

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		m := checkMaterialComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "id", "ID", "material_id":
			L.Push(lua.LString(m.MaterialID))
		case "density", "Density":
			L.Push(lua.LNumber(m.GetDensity()))
		case "friction", "Friction":
			L.Push(lua.LNumber(m.GetFriction()))
		case "fuel_value", "FuelValue":
			L.Push(lua.LNumber(m.GetFuelValue()))
		case "has_tint", "HasTint":
			L.Push(lua.LBool(m.HasTint))
		case "alpha", "Alpha":
			alpha, _, _ := m.RenderAlpha()
			L.Push(lua.LNumber(alpha))
		case "transmission", "Transmission":
			L.Push(lua.LNumber(m.Transmission))
		case "two_sided", "TwoSided":
			L.Push(lua.LBool(m.TwoSided))
		case "emissive", "Emissive":
			L.Push(lua.LNumber(m.Emissive))
		case "tint", "Tint":
			tint, _, _ := m.RenderTint()
			L.Push(vec3LuaTable(L, tint[0], tint[1], tint[2]))
		case "display_name", "DisplayName", "name", "Name":
			if m.Material != nil {
				L.Push(lua.LString(m.Material.DisplayName))
			} else {
				L.Push(lua.LNil)
			}
		case "roughness", "Roughness":
			if m.Material != nil {
				L.Push(lua.LNumber(m.Material.Visual.Roughness))
			} else {
				L.Push(lua.LNil)
			}
		case "metallic", "Metallic":
			if m.Material != nil {
				L.Push(lua.LNumber(m.Material.Visual.Metallic))
			} else {
				L.Push(lua.LNil)
			}
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
}

func (b *LuaBridge) registerConstraintComponentType() {
	mt := b.L.NewTypeMetatable(luaConstraintTypeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }
	vecArg := func(L *lua.LState, idx int) engine.Vector3 {
		if idx <= L.GetTop() {
			if tbl, ok := L.Get(idx).(*lua.LTable); ok {
				return tableToVec3(L, tbl)
			}
			if L.GetTop() >= idx+2 {
				return engine.NewVector3(
					float32(L.CheckNumber(idx)),
					float32(L.CheckNumber(idx+1)),
					float32(L.CheckNumber(idx+2)),
				)
			}
		}
		return engine.NewVector3(0, 0, 0)
	}

	set("SetPrismaticAxis", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetPrismaticAxis(vecArg(L, 2))
		return 0
	})
	set("SetHingeAxis", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetHingeAxis(vecArg(L, 2))
		return 0
	})
	set("SetAnchor", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetAnchor(vecArg(L, 2))
		return 0
	})
	set("SetLimits", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetLimits(float32(L.CheckNumber(2)), float32(L.CheckNumber(3)))
		return 0
	})
	set("SetFriction", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetFriction(float32(L.CheckNumber(2)))
		return 0
	})
	set("SetBreakForce", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetBreakForce(float32(L.CheckNumber(2)))
		return 0
	})
	set("SetBreakTorque", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetBreakTorque(float32(L.CheckNumber(2)))
		return 0
	})
	set("Attach", func(L *lua.LState) int {
		c := checkConstraintComponent(L, 1)
		parent := checkGameObject(L, 2)
		if err := c.Attach(parent); err != nil {
			L.Push(lua.LFalse)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LTrue)
		return 1
	})
	set("SetMotor", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetMotor(
			L.CheckInt(2),
			float32(L.CheckNumber(3)),
			float32(L.CheckNumber(4)),
		)
		return 0
	})
	set("SetSpring", func(L *lua.LState) int {
		checkConstraintComponent(L, 1).SetSpring(
			float32(L.CheckNumber(2)),
			float32(L.CheckNumber(3)),
		)
		return 0
	})
	set("Break", func(L *lua.LState) int {
		L.Push(lua.LBool(checkConstraintComponent(L, 1).Break()))
		return 1
	})
	set("IsBroken", func(L *lua.LState) int {
		L.Push(lua.LBool(checkConstraintComponent(L, 1).IsBroken()))
		return 1
	})

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		c := checkConstraintComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "kind", "Kind":
			if c.Kind == spatial.JointHinge {
				L.Push(lua.LString("hinge"))
			} else {
				L.Push(lua.LString("slider"))
			}
		case "axis", "Axis":
			L.Push(vec3ToTable(L, c.Axis))
		case "anchor", "Anchor":
			L.Push(vec3ToTable(L, c.Anchor))
		case "min_limit", "MinLimit":
			L.Push(lua.LNumber(c.MinLimit))
		case "max_limit", "MaxLimit":
			L.Push(lua.LNumber(c.MaxLimit))
		case "friction", "Friction", "max_friction", "MaxFriction":
			L.Push(lua.LNumber(c.MaxFriction))
		case "break_force", "BreakForce":
			L.Push(lua.LNumber(c.BreakForce))
		case "break_torque", "BreakTorque":
			L.Push(lua.LNumber(c.BreakTorque))
		case "motor_state", "MotorState":
			L.Push(lua.LNumber(c.MotorState))
		case "motor_target", "MotorTarget":
			L.Push(lua.LNumber(c.MotorTarget))
		case "motor_max_force", "MotorMaxForce":
			L.Push(lua.LNumber(c.MotorMaxForce))
		case "spring_frequency", "SpringFrequency":
			L.Push(lua.LNumber(c.SpringFrequency))
		case "spring_damping", "SpringDamping":
			L.Push(lua.LNumber(c.SpringDamping))
		case "broken", "Broken":
			L.Push(lua.LBool(c.IsBroken()))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString("Constraint"))
		return 1
	}))
}

func (b *LuaBridge) registerCharacterControllerType() {
	mt := b.L.NewTypeMetatable(luaCharacterTypeName)
	methods := b.L.NewTable()
	set := func(name string, fn lua.LGFunction) { b.L.SetField(methods, name, b.L.NewFunction(fn)) }
	vecArg := func(L *lua.LState, idx int) engine.Vector3 {
		if idx <= L.GetTop() {
			if tbl, ok := L.Get(idx).(*lua.LTable); ok {
				return tableToVec3(L, tbl)
			}
			if L.GetTop() >= idx+2 {
				return engine.NewVector3(float32(L.CheckNumber(idx)), float32(L.CheckNumber(idx+1)), float32(L.CheckNumber(idx+2)))
			}
		}
		return engine.Vector3{}
	}
	set("SetDesiredVelocity", func(L *lua.LState) int {
		checkCharacterController(L, 1).SetDesiredVelocity(vecArg(L, 2))
		return 0
	})
	set("Jump", func(L *lua.LState) int {
		checkCharacterController(L, 1).Jump(float32(L.CheckNumber(2)))
		return 0
	})
	set("SetPosition", func(L *lua.LState) int {
		checkCharacterController(L, 1).SetPosition(vecArg(L, 2))
		return 0
	})
	set("GetPosition", func(L *lua.LState) int {
		p := checkCharacterController(L, 1).GetPosition()
		L.Push(lua.LNumber(p.X))
		L.Push(lua.LNumber(p.Y))
		L.Push(lua.LNumber(p.Z))
		return 3
	})
	set("IsGrounded", func(L *lua.LState) int {
		L.Push(lua.LBool(checkCharacterController(L, 1).IsGrounded()))
		return 1
	})
	set("GroundState", func(L *lua.LState) int {
		L.Push(lua.LString(characterGroundStateName(checkCharacterController(L, 1).GroundState())))
		return 1
	})
	set("SetMaxSlopeAngle", func(L *lua.LState) int {
		checkCharacterController(L, 1).Config.MaxSlopeAngleDeg = float32(L.CheckNumber(2))
		return 0
	})
	set("SetStepUpHeight", func(L *lua.LState) int {
		checkCharacterController(L, 1).Config.StepUpHeight = float32(L.CheckNumber(2))
		return 0
	})
	set("SetStickToFloorStepDown", func(L *lua.LState) int {
		checkCharacterController(L, 1).Config.StickToFloorStepDown = float32(L.CheckNumber(2))
		return 0
	})

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		c := checkCharacterController(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "radius", "Radius":
			L.Push(lua.LNumber(c.Config.Radius))
		case "half_height", "HalfHeight":
			L.Push(lua.LNumber(c.Config.HalfHeight))
		case "max_slope_angle", "MaxSlopeAngle", "MaxSlopeAngleDeg":
			L.Push(lua.LNumber(c.Config.MaxSlopeAngleDeg))
		case "mass", "Mass":
			L.Push(lua.LNumber(c.Config.Mass))
		case "gravity", "Gravity":
			L.Push(lua.LNumber(c.Config.Gravity))
		case "step_up_height", "StepUpHeight":
			L.Push(lua.LNumber(c.Config.StepUpHeight))
		case "stick_to_floor_step_down", "StickToFloorStepDown":
			L.Push(lua.LNumber(c.Config.StickToFloorStepDown))
		case "grounded", "Grounded", "IsGrounded":
			L.Push(lua.LBool(c.IsGrounded()))
		case "ground_state", "GroundState":
			L.Push(lua.LString(characterGroundStateName(c.GroundState())))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		L.Push(lua.LString("CharacterController"))
		return 1
	}))
}

func characterGroundStateName(s spatial.CharacterGroundState) string {
	switch s {
	case spatial.GroundOnGround:
		return "ground"
	case spatial.GroundOnSteepGround:
		return "steep"
	case spatial.GroundNotSupported:
		return "unsupported"
	default:
		return "air"
	}
}

func resolveComponentAlias(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "transform", "transformcomponent", "*engine.transformcomponent":
		return "Transform"
	case "mesh", "meshcomponent", "*engine.meshcomponent":
		return "Mesh"
	case "meshrenderable", "mesh_renderable", "*engine.meshrenderable":
		return "MeshRenderable"
	case "renderable", "*engine.renderable":
		return "Renderable"
	case "renderable2d", "*engine.renderable2d":
		return "Renderable2D"
	case "rigidbody", "rigidbodycomponent", "*spatial.rigidbody":
		return "RigidBody"
	case "charactercontroller", "*spatial.charactercontroller":
		return "CharacterController"
	case "interactive", "interactivecomponent", "*spatial.interactivecomponent":
		return "InteractiveComponent"
	case "interactableproxy", "interactiveproxy", "interactable_proxy", "*spatial.interactableproxy":
		return "InteractableProxy"
	case "fracture", "fracturecomponent", "*spatial.fracturecomponent":
		return "FractureComponent"
	case "script", "scriptcomponent", "*luabridge.scriptcomponent":
		return "ScriptComponent"
	case "pointlight", "pointlightcomponent", "*components.pointlightcomponent":
		return "PointLight"
	case "spotlight", "spotlightcomponent", "*components.spotlightcomponent":
		return "SpotLight"
	case "material", "materialcomponent", "*components.materialcomponent":
		return "Material"
	case "constraint", "constraintcomponent", "*components.constraintcomponent":
		return "Constraint"
	default:
		return strings.TrimSpace(name)
	}
}

func componentReflectType(name string) reflect.Type {
	switch resolveComponentAlias(name) {
	case "Transform":
		return reflect.TypeOf((*engine.TransformComponent)(nil))
	case "Mesh":
		return reflect.TypeOf((*engine.MeshComponent)(nil))
	case "MeshRenderable":
		return reflect.TypeOf((*engine.MeshRenderable)(nil))
	case "Renderable":
		return reflect.TypeOf((*engine.Renderable)(nil))
	case "Renderable2D":
		return reflect.TypeOf((*engine.Renderable2D)(nil))
	case "RigidBody":
		return reflect.TypeOf((*spatial.RigidBody)(nil))
	case "CharacterController":
		return reflect.TypeOf((*spatial.CharacterController)(nil))
	case "InteractiveComponent":
		return reflect.TypeOf((*spatial.InteractiveComponent)(nil))
	case "InteractableProxy":
		return reflect.TypeOf((*spatial.InteractableProxy)(nil))
	case "FractureComponent":
		return reflect.TypeOf((*spatial.FractureComponent)(nil))
	case "ScriptComponent":
		return reflect.TypeOf((*ScriptComponent)(nil))
	case "PointLight":
		return reflect.TypeOf((*components.PointLightComponent)(nil))
	case "SpotLight":
		return reflect.TypeOf((*components.SpotLightComponent)(nil))
	case "DirectionalLight":
		return reflect.TypeOf((*components.DirectionalLightComponent)(nil))
	case "SunLight":
		return reflect.TypeOf((*components.SunLightComponent)(nil))
	case "Material":
		return reflect.TypeOf((*components.MaterialComponent)(nil))
	case "Constraint":
		return reflect.TypeOf((*components.ConstraintComponent)(nil))
	default:
		return nil
	}
}

func componentCanonicalName(comp engine.Component) string {
	switch c := comp.(type) {
	case *engine.TransformComponent:
		return "Transform"
	case *engine.MeshComponent:
		return "Mesh"
	case *engine.MeshRenderable:
		return "MeshRenderable"
	case *engine.Renderable:
		return "Renderable"
	case *engine.Renderable2D:
		return "Renderable2D"
	case *spatial.RigidBody:
		return "RigidBody"
	case *spatial.CharacterController:
		return "CharacterController"
	case *spatial.InteractiveComponent:
		return "InteractiveComponent"
	case *spatial.InteractableProxy:
		return "InteractableProxy"
	case *spatial.FractureComponent:
		return "FractureComponent"
	case *ScriptComponent:
		return "ScriptComponent"
	case *components.PointLightComponent:
		return "PointLight"
	case *components.SpotLightComponent:
		return "SpotLight"
	case *components.DirectionalLightComponent:
		return "DirectionalLight"
	case *components.SunLightComponent:
		return "SunLight"
	case *components.MaterialComponent:
		return "Material"
	case *components.ConstraintComponent:
		return "Constraint"
	case *LuaComponent:
		return c.TypeName
	default:
		return reflect.TypeOf(comp).String()
	}
}

func pushEngineComponent(L *lua.LState, comp engine.Component) bool {
	switch c := comp.(type) {
	case *engine.TransformComponent:
		pushTransformComponent(L, c)
		return true
	case *engine.MeshComponent:
		pushMeshComponent(L, c)
		return true
	case *engine.MeshRenderable:
		pushMeshRenderable(L, c)
		return true
	case *engine.Renderable:
		pushRenderable(L, c)
		return true
	case *engine.Renderable2D:
		pushRenderable2D(L, c)
		return true
	case *spatial.RigidBody:
		pushRigidBody(L, c)
		return true
	case *spatial.CharacterController:
		pushCharacterController(L, c)
		return true
	case *spatial.InteractiveComponent:
		pushInteractive(L, c)
		return true
	case *spatial.InteractableProxy:
		pushInteractableProxy(L, c)
		return true
	case *spatial.FractureComponent:
		pushFracture(L, c)
		return true
	case *ScriptComponent:
		pushScriptComponent(L, c)
		return true
	case *components.PointLightComponent:
		pushPointLight(L, c)
		return true
	case *components.SpotLightComponent:
		pushSpotLight(L, c)
		return true
	case *components.DirectionalLightComponent:
		pushDirectionalLight(L, c)
		return true
	case *components.SunLightComponent:
		pushSunLight(L, c)
		return true
	case *components.MaterialComponent:
		pushMaterialComponent(L, c)
		return true
	case *components.ConstraintComponent:
		pushConstraintComponent(L, c)
		return true
	case *LuaComponent:
		pushLuaComponent(L, c)
		return true
	default:
		L.Push(lua.LNil)
		return false
	}
}

func (b *LuaBridge) registerMeshComponentType() {
	mt := b.L.NewTypeMetatable(luaMeshTypeName)
	methods := b.L.NewTable()
	b.L.SetField(methods, "Load", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		if err := mc.Load(L.CheckString(2)); err != nil {
			L.Push(lua.LFalse)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LTrue)
		L.Push(lua.LNil)
		return 2
	}))
	b.L.SetField(methods, "GetPath", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		L.Push(lua.LString(mc.FilePath))
		return 1
	}))
	b.L.SetField(methods, "GetTriangleCount", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		L.Push(lua.LNumber(mc.TriangleCount()))
		return 1
	}))
	b.L.SetField(methods, "GetBounds", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		bounds := mc.Bounds()
		tbl := L.NewTable()
		L.SetField(tbl, "min", vec3ToTable(L, bounds.Min))
		L.SetField(tbl, "max", vec3ToTable(L, bounds.Max))
		L.Push(tbl)
		return 1
	}))

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "file_path", "FilePath":
			L.Push(lua.LString(mc.FilePath))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		mc := checkMeshComponent(L, 1)
		L.Push(lua.LString(SerializeComponentJSON(mc)))
		return 1
	}))
}

func (b *LuaBridge) registerMeshRenderableType() {
	mt := b.L.NewTypeMetatable(luaMeshRenderableTypeName)
	methods := b.L.NewTable()
	b.L.SetField(methods, "SetVisible", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		mr.Visible = L.CheckBool(2)
		return 0
	}))
	b.L.SetField(methods, "IsVisible", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		L.Push(lua.LBool(mr.Visible))
		return 1
	}))
	b.L.SetField(methods, "SetWireframe", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		mr.Wireframe = L.CheckBool(2)
		return 0
	}))
	b.L.SetField(methods, "IsWireframe", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		L.Push(lua.LBool(mr.Wireframe))
		return 1
	}))
	b.L.SetField(methods, "SetOutlined", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		mr.SetOutlined(L.CheckBool(2))
		return 0
	}))
	b.L.SetField(methods, "IsOutlined", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		L.Push(lua.LBool(mr.IsOutlined()))
		return 1
	}))
	b.L.SetField(methods, "SetOutlineColor", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		mr.SetOutlineColor(engine.Color{
			R: luaChannelToByte(float64(L.CheckNumber(2))),
			G: luaChannelToByte(float64(L.CheckNumber(3))),
			B: luaChannelToByte(float64(L.CheckNumber(4))),
			A: luaChannelToByte(float64(L.OptNumber(5, 1.0))),
		})
		return 0
	}))
	b.L.SetField(methods, "ValidateConstraint", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		if err := mr.ValidateConstraint(); err != nil {
			L.Push(lua.LFalse)
			L.Push(lua.LString(err.Error()))
			return 2
		}
		L.Push(lua.LTrue)
		L.Push(lua.LNil)
		return 2
	}))
	b.L.SetField(methods, "GetTransform", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		if mr.Owner != nil {
			pushTransformComponent(L, mr.Owner.GetTransformComponent())
			return 1
		}
		L.Push(lua.LNil)
		return 1
	}))
	b.L.SetField(methods, "GetMesh", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		if mr.Owner != nil {
			pushMeshComponent(L, mr.Owner.GetMeshComponent())
			return 1
		}
		L.Push(lua.LNil)
		return 1
	}))

	b.L.SetField(mt, "__index", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		key := L.CheckString(2)
		if fn := L.GetField(methods, key); fn != lua.LNil {
			L.Push(fn)
			return 1
		}
		switch key {
		case "visible", "Visible":
			L.Push(lua.LBool(mr.Visible))
		case "wireframe", "Wireframe":
			L.Push(lua.LBool(mr.Wireframe))
		case "outlined", "Outlined":
			L.Push(lua.LBool(mr.Outlined))
		case "outline_width", "OutlineWidth":
			L.Push(lua.LNumber(mr.OutlineWidth))
		default:
			L.Push(lua.LNil)
		}
		return 1
	}))
	b.L.SetField(mt, "__tostring", b.L.NewFunction(func(L *lua.LState) int {
		mr := checkMeshRenderable(L, 1)
		L.Push(lua.LString(SerializeComponentJSON(mr)))
		return 1
	}))
}

func pushMeshComponent(L *lua.LState, mc *engine.MeshComponent) {
	if mc == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = mc
	L.SetMetatable(ud, L.GetTypeMetatable(luaMeshTypeName))
	L.Push(ud)
}

func checkMeshComponent(L *lua.LState, idx int) *engine.MeshComponent {
	ud := L.CheckUserData(idx)
	if mc, ok := ud.Value.(*engine.MeshComponent); ok && mc != nil {
		return mc
	}
	L.ArgError(idx, "Mesh component expected")
	return nil
}

func pushMeshRenderable(L *lua.LState, mr *engine.MeshRenderable) {
	if mr == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = mr
	L.SetMetatable(ud, L.GetTypeMetatable(luaMeshRenderableTypeName))
	L.Push(ud)
}

func checkMeshRenderable(L *lua.LState, idx int) *engine.MeshRenderable {
	ud := L.CheckUserData(idx)
	if mr, ok := ud.Value.(*engine.MeshRenderable); ok && mr != nil {
		return mr
	}
	L.ArgError(idx, "MeshRenderable component expected")
	return nil
}

func findComponentByName(obj *engine.GameObject, name string) engine.Component {
	if obj == nil {
		return nil
	}
	rt := componentReflectType(name)
	if rt != nil {
		return obj.GetComponent(rt)
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return nil
	}
	for _, c := range obj.Components {
		if lc, ok := c.(*LuaComponent); ok && lc.TypeName == trimmed {
			return lc
		}
	}
	for _, c := range obj.Components {
		if lc, ok := c.(*LuaComponent); ok && strings.EqualFold(lc.TypeName, trimmed) {
			return lc
		}
	}
	return nil
}

func transformComponentToLua(L *lua.LState, tc *engine.TransformComponent) lua.LValue {
	if tc == nil {
		return lua.LNil
	}
	ud := L.NewUserData()
	ud.Value = tc
	L.SetMetatable(ud, L.GetTypeMetatable(luaTransformTypeName))
	return ud
}

func pushTransformComponent(L *lua.LState, tc *engine.TransformComponent) {
	if tc == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = tc
	L.SetMetatable(ud, L.GetTypeMetatable(luaTransformTypeName))
	L.Push(ud)
}

func checkTransformComponent(L *lua.LState, idx int) *engine.TransformComponent {
	ud := L.CheckUserData(idx)
	if tc, ok := ud.Value.(*engine.TransformComponent); ok && tc != nil {
		return tc
	}
	L.ArgError(idx, "Transform component expected")
	return nil
}

func pushRigidBody(L *lua.LState, rb *spatial.RigidBody) {
	if rb == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = rb
	L.SetMetatable(ud, L.GetTypeMetatable(luaRigidBodyTypeName))
	L.Push(ud)
}

func checkRigidBody(L *lua.LState, idx int) *spatial.RigidBody {
	ud := L.CheckUserData(idx)
	if rb, ok := ud.Value.(*spatial.RigidBody); ok && rb != nil {
		return rb
	}
	L.ArgError(idx, "RigidBody expected")
	return nil
}

func pushScriptComponent(L *lua.LState, sc *ScriptComponent) {
	if sc == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = sc
	L.SetMetatable(ud, L.GetTypeMetatable(luaScriptComponentTypeName))
	L.Push(ud)
}

func checkScriptComponent(L *lua.LState, idx int) *ScriptComponent {
	ud := L.CheckUserData(idx)
	if sc, ok := ud.Value.(*ScriptComponent); ok && sc != nil {
		return sc
	}
	L.ArgError(idx, "ScriptComponent expected")
	return nil
}

func checkPointLight(L *lua.LState, idx int) *components.PointLightComponent {
	ud := L.CheckUserData(idx)
	if p, ok := ud.Value.(*components.PointLightComponent); ok && p != nil {
		return p
	}
	L.ArgError(idx, "PointLight expected")
	return nil
}

func checkSpotLight(L *lua.LState, idx int) *components.SpotLightComponent {
	ud := L.CheckUserData(idx)
	if s, ok := ud.Value.(*components.SpotLightComponent); ok && s != nil {
		return s
	}
	L.ArgError(idx, "SpotLight expected")
	return nil
}

func checkMaterialComponent(L *lua.LState, idx int) *components.MaterialComponent {
	ud := L.CheckUserData(idx)
	if m, ok := ud.Value.(*components.MaterialComponent); ok && m != nil {
		return m
	}
	L.ArgError(idx, "Material expected")
	return nil
}

func pushDirectionalLight(L *lua.LState, d *components.DirectionalLightComponent) {
	if d == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = d
	L.SetMetatable(ud, L.GetTypeMetatable(luaDirectionalLightTypeName))
	L.Push(ud)
}

func pushSunLight(L *lua.LState, s *components.SunLightComponent) {
	if s == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = s
	L.SetMetatable(ud, L.GetTypeMetatable(luaSunLightTypeName))
	L.Push(ud)
}

func checkSunLight(L *lua.LState, idx int) *components.SunLightComponent {
	ud := L.CheckUserData(idx)
	if s, ok := ud.Value.(*components.SunLightComponent); ok && s != nil {
		return s
	}
	L.ArgError(idx, "SunLight expected")
	return nil
}

func checkDirectionalLight(L *lua.LState, idx int) *components.DirectionalLightComponent {
	ud := L.CheckUserData(idx)
	if d, ok := ud.Value.(*components.DirectionalLightComponent); ok && d != nil {
		return d
	}
	L.ArgError(idx, "DirectionalLight expected")
	return nil
}

func pushPointLight(L *lua.LState, p *components.PointLightComponent) {
	if p == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = p
	L.SetMetatable(ud, L.GetTypeMetatable(luaPointLightTypeName))
	L.Push(ud)
}

func pushSpotLight(L *lua.LState, s *components.SpotLightComponent) {
	if s == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = s
	L.SetMetatable(ud, L.GetTypeMetatable(luaSpotLightTypeName))
	L.Push(ud)
}

func pushMaterialComponent(L *lua.LState, m *components.MaterialComponent) {
	if m == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = m
	L.SetMetatable(ud, L.GetTypeMetatable(luaMaterialTypeName))
	L.Push(ud)
}

func pushConstraintComponent(L *lua.LState, c *components.ConstraintComponent) {
	if c == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = c
	L.SetMetatable(ud, L.GetTypeMetatable(luaConstraintTypeName))
	L.Push(ud)
}

func pushCharacterController(L *lua.LState, c *spatial.CharacterController) {
	if c == nil {
		L.Push(lua.LNil)
		return
	}
	ud := L.NewUserData()
	ud.Value = c
	L.SetMetatable(ud, L.GetTypeMetatable(luaCharacterTypeName))
	L.Push(ud)
}

func checkCharacterController(L *lua.LState, idx int) *spatial.CharacterController {
	ud := L.CheckUserData(idx)
	if c, ok := ud.Value.(*spatial.CharacterController); ok && c != nil {
		return c
	}
	L.ArgError(idx, "CharacterController expected")
	return nil
}

func checkConstraintComponent(L *lua.LState, idx int) *components.ConstraintComponent {
	ud := L.CheckUserData(idx)
	if c, ok := ud.Value.(*components.ConstraintComponent); ok && c != nil {
		return c
	}
	L.ArgError(idx, "Constraint expected")
	return nil
}
