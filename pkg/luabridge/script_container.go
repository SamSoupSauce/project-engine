package luabridge

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/SamSoupSauce/project-engine/engine"
	lua "github.com/yuin/gopher-lua"
)

// ScriptContainerComponent lets a single GameObject host any number of independent
// Lua scripts. Each script runs in its own isolated environment (see ScriptComponent)
// and receives the same engine lifecycle hooks plus dynamic hooks dispatched through
// GameObject:CallHook.
type ScriptContainerComponent struct {
	Bridge *LuaBridge

	mu      sync.RWMutex
	owner   *engine.GameObject
	scripts []*ScriptComponent
}

// NewScriptContainerComponent creates an empty script container bound to bridge.
func NewScriptContainerComponent(bridge *LuaBridge) *ScriptContainerComponent {
	return &ScriptContainerComponent{Bridge: bridge}
}

// Init stores the owning GameObject and binds every already-attached script to it.
func (c *ScriptContainerComponent) Init(owner *engine.GameObject) {
	c.mu.Lock()
	c.owner = owner
	scripts := append([]*ScriptComponent(nil), c.scripts...)
	c.mu.Unlock()

	for _, sc := range scripts {
		sc.Init(owner)
	}
}

// OnParentTranslate forwards the translation to every hosted script.
func (c *ScriptContainerComponent) OnParentTranslate(parent *engine.TransformComponent, newPosition engine.Vector3) {
	for _, sc := range c.Scripts() {
		sc.OnParentTranslate(parent, newPosition)
	}
}

// OnJointTranslate forwards a joint-paired translation to every hosted script.
func (c *ScriptContainerComponent) OnJointTranslate(source *engine.TransformComponent, newPosition engine.Vector3) {
	for _, sc := range c.Scripts() {
		sc.OnJointTranslate(source, newPosition)
	}
}

// Update satisfies engine.Component; scripts tick through OnTick.
func (c *ScriptContainerComponent) Update(dt float32) {}

// Destroy unloads every attached script and releases ownership.
func (c *ScriptContainerComponent) Destroy() {
	c.mu.Lock()
	scripts := c.scripts
	c.scripts = nil
	c.owner = nil
	c.mu.Unlock()

	for _, sc := range scripts {
		sc.Destroy()
	}
}

// AddScript loads path into an isolated script instance, attaches it to the container,
// and (when the script declares it) invokes init(self, entity, config) immediately.
func (c *ScriptContainerComponent) AddScript(path string, config *lua.LTable) (*ScriptComponent, error) {
	if c == nil || c.Bridge == nil {
		return nil, fmt.Errorf("luabridge: script container requires a LuaBridge")
	}
	resolved := c.resolveScriptPath(path)
	sc, err := NewScriptComponent(c.Bridge, resolved)
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.scripts = append(c.scripts, sc)
	owner := c.owner
	c.mu.Unlock()

	if owner != nil {
		sc.Init(owner)
	}
	sc.callInit(config)
	return sc, nil
}

// Scripts returns a snapshot of the attached script instances.
func (c *ScriptContainerComponent) Scripts() []*ScriptComponent {
	if c == nil {
		return nil
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return append([]*ScriptComponent(nil), c.scripts...)
}

func (c *ScriptContainerComponent) forEachScript(fn func(*ScriptComponent)) {
	for _, sc := range c.Scripts() {
		fn(sc)
	}
}

// OnLoad forwards the scene load lifecycle to every script.
func (c *ScriptContainerComponent) OnLoad(scene engine.Scene) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnLoad(scene) })
}

// OnUnload forwards the scene unload lifecycle to every script.
func (c *ScriptContainerComponent) OnUnload(scene engine.Scene) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnUnload(scene) })
}

// OnSpawn forwards the spawn lifecycle to every script.
func (c *ScriptContainerComponent) OnSpawn(sender any) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnSpawn(sender) })
}

// OnEvent forwards entity events to every script.
func (c *ScriptContainerComponent) OnEvent(name string, sender *engine.GameObject, data any) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnEvent(name, sender, data) })
}

// OnTick forwards fixed-rate ticks to every script.
func (c *ScriptContainerComponent) OnTick(dtMs int) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnTick(dtMs) })
}

// OnDespawn forwards the despawn lifecycle to every script.
func (c *ScriptContainerComponent) OnDespawn(sender *engine.GameObject, data any) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnDespawn(sender, data) })
}

// OnRender forwards per-frame rendering to every script.
func (c *ScriptContainerComponent) OnRender(gfx *engine.Renderer) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnRender(gfx) })
}

// OnRenderWithScriptName forwards per-frame rendering with a script-name prefix override.
func (c *ScriptContainerComponent) OnRenderWithScriptName(gfx *engine.Renderer, scriptName string) {
	c.forEachScript(func(sc *ScriptComponent) { sc.OnRenderWithScriptName(gfx, scriptName) })
}

// resolveScriptPath honours absolute/relative paths first, then falls back to the
// bridge's effective scripts directory (adding .lua when the caller omitted it).
func (c *ScriptContainerComponent) resolveScriptPath(path string) string {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return trimmed
	}
	if filepath.IsAbs(trimmed) {
		return trimmed
	}
	if _, err := os.Stat(trimmed); err == nil {
		return trimmed
	}

	dir := c.Bridge.effectiveScriptsDir()
	candidate := filepath.Join(dir, trimmed)
	if _, err := os.Stat(candidate); err == nil {
		return candidate
	}
	if filepath.Ext(trimmed) == "" {
		withExt := candidate + ".lua"
		if _, err := os.Stat(withExt); err == nil {
			return withExt
		}
	}
	return trimmed
}

// ensureScriptContainer returns the entity's script container, creating and attaching
// one on first use.
func (b *LuaBridge) ensureScriptContainer(obj *engine.GameObject) *ScriptContainerComponent {
	if obj == nil || b == nil {
		return nil
	}
	containerType := reflect.TypeOf((*ScriptContainerComponent)(nil))
	if existing, ok := obj.GetComponent(containerType).(*ScriptContainerComponent); ok {
		return existing
	}
	container := NewScriptContainerComponent(b)
	obj.AddComponent(container)
	return container
}
