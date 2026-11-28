# Ticket 0016: Script Instances and Dynamic Hook Dispatch

## Status
Completed in 0.1.0 (supersedes the earlier "deferred to v0.2.0" note). `ScriptContainerComponent`, `GameObject:AddScript`, and `CallHook` dispatch across script instances now ship; the isolated `ScriptComponent` and `LuaComponent` hook machinery from Tickets 0009, 0015, and 0017 are reused.

## Description
Implement a lightweight Script Container Component (`ScriptContainerComponent`) and a dynamic Entity Hook Dispatcher in `project-engine` (`engine/components/script.go`, `pkg/luabridge/hooks.go`). Any entity can host arbitrary independent Lua scripts. Scripts are plain tables with their own state. Hooks allow both internal engine events and external game code to broadcast named events across an entity's scripts without strict interface definitions.

## Architectural Design

### 1. Script Instance Lifecycle
When a script is attached to an entity:
1. `entity:AddScript(path_or_factory, [config_table])` loads the chunk.
2. A unique instance table is created and stored in the entity's `ScriptContainerComponent`.
3. If the script defines an `init(self, entity, config)` method, it is executed immediately.
4. The instance is registered with the entity's hook table for fast dispatch.

### 2. Dynamic Hook Dispatcher (`entity:CallHook(hook_name, ...)`)
- **Fast Table Lookup:** When `CallHook` is triggered, the engine loops over attached script instances.
- **Duck-Typing Execution:** Checks if `rawget(script_instance, hook_name)` is a function.
  - If `true`, invokes: `script_instance[hook_name](script_instance, entity, ...)`.
  - If `false`, silently continues with zero penalty.
- **Return Value Handling:** If a hook returns a value (e.g., returning `true` to cancel an action like `OnDoorOpen`), the dispatcher can short-circuit and propagate the cancelation back to the caller.

### 3. Example: Composable Script Behaviors

#### Script A: `scripts/props/destructible.lua`
```lua
local Destructible = {}

function Destructible:init(entity, config)
    self.hp = config.hp or 50
    self.fracture_threshold = config.fracture_threshold or 15.0
end

-- Hook: Responds to physics impacts
function Destructible:OnPhysicsImpact(entity, impulse, normal, hit_point)
    if impulse >= self.fracture_threshold then
        self.hp = self.hp - (impulse * 2)
        print(string.format("Prop took %f damage! Remaining HP: %f", impulse * 2, self.hp))
        
        if self.hp <= 0 then
            entity:CallHook("OnBreak", hit_point)
        end
    end
end

-- Hook: Responds to broken state
function Destructible:OnBreak(entity, hit_point)
    print("Shattering into pieces!")
    Engine.Destroy(entity)
end

return Destructible
```

---
### Clarification Log
- *Requirements were already fully specified by the ticket; the remaining deferred `ScriptContainerComponent` / `AddScript` sugar was implemented as written. No blocking questions.*

---
### Completion Summary
- **Ticket:** 0016-script-instances-and-dynamic-hook-dispatch
- **Branch:** 0016-script-instances-and-dynamic-hook-dispatch
- **Method:** Strict RED→GREEN TDD. `TestTicket16AddScriptContainerDispatchAndConfig` first failed with `attempt to index a non-table object(nil) with key 'AddScript'`, then passed after implementation.
- **Summary of Changes:**
  - Added `ScriptContainerComponent` (`pkg/luabridge/script_container.go`): hosts any number of isolated `ScriptComponent` instances on one entity, forwards `engine.ScriptLifecycle` and render hooks to every script, resolves paths against the effective `scripts/` directory (`.lua` optional), and attaches lazily through `ensureScriptContainer`.
  - Added `GameObject:AddScript(path, [config])` (`pkg/luabridge/userdata.go`), returning the new `ScriptComponent`; a missing path raises a Lua error without attaching anything.
  - Added `ScriptComponent.callScriptHook` / `callInit` (`pkg/luabridge/script_component.go`) using the `fn(self, entity, ...)` convention; `init(self, entity, config)` runs immediately on `AddScript`.
  - Extended `callObjectHook` (`pkg/luabridge/lua_component.go`) so `CallHook` dispatches to every attached script (direct or container-owned) as well as registered `LuaComponent` listeners, and counts every invoked handler.
  - Documented the API in the runtime `hooks` docs topic and `skills/use-project-engine/SKILL.md` section 4c.
- **Files Modified / Added:**
  - `pkg/luabridge/script_container.go` (new), `pkg/luabridge/ticket16_script_container_test.go` (new)
  - `pkg/luabridge/script_component.go`, `pkg/luabridge/userdata.go`, `pkg/luabridge/lua_component.go`, `pkg/luabridge/docs_registry.go`
  - `skills/use-project-engine/SKILL.md`
- **Verification Results:**
  - `go build ./...` — PASS
  - `go test ./pkg/luabridge -run TestTicket16AddScriptContainerDispatchAndConfig` — PASS (two scripts on one entity, isolated state, init config, `CallHook` entity-first dispatch to all, tick forwarding, missing-path error without attaching)
  - `go test ./...` — PASS except the 5 pre-existing `TestThemeFFI_*` failures from uncommitted theme work, which were left untouched
  - `gofmt -w` applied to all changed Go files
  - Live RPC on the rebuilt headless engine: `engine.console_exec` created an entity, called `AddScript("scripts/_live16_probe.lua", {hp=3})`, and `CallHook("Ping","x")` returned `1|3|live16|x` (invoked count 1, config hp 3, owning entity id `live16`, trailing arg `x`)
- **Note:** Pre-existing uncommitted theme work (`engine/imgui_theme.go`, `pkg/luabridge/theme_*.go`, `scripts/theme.lua`, modified `luajit.go` / `lua_component.go` hunks) was preserved and not staged.

