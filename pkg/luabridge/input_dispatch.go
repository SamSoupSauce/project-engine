package luabridge

import (
	"sync"

	lua "github.com/yuin/gopher-lua"
)

// Input dispatch is deliberately content-neutral: Go owns the window and OS
// cursor lock, while scripts own all camera/player interpretation.
type inputDispatchState struct {
	mu         sync.Mutex
	lastX      float64
	lastY      float64
	hasLast    bool
	cursorLock func(bool)
}

func (b *LuaBridge) SetCursorLockHook(fn func(bool)) {
	if b == nil {
		return
	}
	b.input.mu.Lock()
	b.input.cursorLock = fn
	b.input.mu.Unlock()
}

func (b *LuaBridge) SetCursorLocked(locked bool) {
	if b == nil {
		return
	}
	b.input.mu.Lock()
	fn := b.input.cursorLock
	b.input.mu.Unlock()
	if fn != nil {
		fn(locked)
	}
}

// ResetMouseTracking prevents a cursor-lock transition from producing a large
// synthetic mouse delta on the next position callback.
func (b *LuaBridge) ResetMouseTracking() {
	if b == nil {
		return
	}
	b.input.mu.Lock()
	b.input.hasLast = false
	b.input.mu.Unlock()
}

// DispatchMousePosition converts absolute cursor positions into deltas and
// calls the Lua global OnMouseMove(dx, dy). It returns true when Lua handled it.
func (b *LuaBridge) DispatchMousePosition(x, y float64) bool {
	if b == nil || b.L == nil {
		return false
	}
	b.input.mu.Lock()
	dx, dy := 0.0, 0.0
	if b.input.hasLast {
		dx = x - b.input.lastX
		dy = y - b.input.lastY
	}
	b.input.lastX = x
	b.input.lastY = y
	b.input.hasLast = true
	b.input.mu.Unlock()

	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	fn, ok := b.L.GetGlobal("OnMouseMove").(*lua.LFunction)
	if !ok || fn == nil {
		return false
	}
	if err := b.L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, lua.LNumber(dx), lua.LNumber(dy)); err != nil {
		b.recordHookError("OnMouseMove", "input", err)
	}
	return true
}

// DispatchInputKey calls the Lua global OnInput({ key = ..., action = ... }).
// It returns true when Lua handled it.
func (b *LuaBridge) DispatchInputKey(key, action string) bool {
	return b.dispatchInputEvent(key, action)
}

// ResetInput tells Lua that all held keys should be released. Call this when
// the game window loses focus or input capture changes; otherwise a release
// event that was never delivered leaves a movement key stuck down.
func (b *LuaBridge) ResetInput() bool {
	return b.dispatchInputEvent("", "reset")
}

func (b *LuaBridge) dispatchInputEvent(key, action string) bool {
	if b == nil || b.L == nil {
		return false
	}
	b.stateMu.Lock()
	defer b.stateMu.Unlock()
	fn, ok := b.L.GetGlobal("OnInput").(*lua.LFunction)
	if !ok || fn == nil {
		return false
	}
	event := b.L.NewTable()
	event.RawSetString("key", lua.LString(key))
	event.RawSetString("action", lua.LString(action))
	if err := b.L.CallByParam(lua.P{Fn: fn, NRet: 0, Protect: true}, event); err != nil {
		b.recordHookError("OnInput", "input", err)
	}
	return true
}
