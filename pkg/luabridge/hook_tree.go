package luabridge

import (
	"fmt"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

// parseHookTreeFilter accepts nil, one component token, or an array/table of
// component tokens. Tokens may be strings, ComponentClass userdata, TypeToken
// userdata, or component instances.
func parseHookTreeFilter(L *lua.LState, idx int) ([]string, error) {
	if idx < 1 || idx > L.GetTop() {
		return nil, nil
	}
	value := L.Get(idx)
	if value == lua.LNil {
		return nil, nil
	}
	if tbl, ok := value.(*lua.LTable); ok {
		names := make([]string, 0, tbl.Len())
		var parseErr error
		tbl.ForEach(func(_, item lua.LValue) {
			if parseErr != nil {
				return
			}
			name, ok := hookTreeFilterName(item)
			if !ok {
				parseErr = fmt.Errorf("invalid component filter entry %s", item.Type().String())
				return
			}
			names = append(names, name)
		})
		return names, parseErr
	}
	name, ok := hookTreeFilterName(value)
	if !ok {
		return nil, fmt.Errorf("component filter must be a component name, class, instance, or table")
	}
	return []string{name}, nil
}

func hookTreeFilterName(value lua.LValue) (string, bool) {
	switch v := value.(type) {
	case lua.LString:
		name := strings.TrimSpace(string(v))
		if name == "" {
			return "", false
		}
		return resolveComponentAlias(name), true
	case *lua.LUserData:
		if v == nil || v.Value == nil {
			return "", false
		}
		switch token := v.Value.(type) {
		case *ComponentClass:
			return token.Name, true
		case *TypeToken:
			return token.Name, true
		case engine.Component:
			return componentCanonicalName(token), true
		case *LuaComponent:
			return token.TypeName, true
		}
	}
	return "", false
}

func hookTreeNodeMatches(node *engine.GameObject, filter []string) bool {
	if len(filter) == 0 {
		return true
	}
	for _, name := range filter {
		if findComponentByName(node, name) != nil {
			return true
		}
	}
	return false
}

func (b *LuaBridge) callHookTree(L *lua.LState, root *engine.GameObject, hookName string, filter []string, args []lua.LValue) (int, error) {
	if b == nil || root == nil {
		return 0, nil
	}
	count := 0
	var callErr error
	root.WalkTree(func(node *engine.GameObject) {
		if callErr != nil || node == nil {
			return
		}
		if !hookTreeNodeMatches(node, filter) {
			return
		}
		invoked, err := b.callObjectHook(L, node, hookName, args)
		count += invoked
		if err != nil {
			callErr = err
		}
	})
	return count, callErr
}
