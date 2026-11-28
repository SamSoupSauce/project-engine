# Ticket 0030: Prop Runtime Control — Lua API, `prop` CLI, Physics/Interaction, Persistence

## Overview
Phase 2 of the GameObject-first prop architecture. Ticket 0029 delivers the JSON archetype schema, registry, deterministic assembler, and `SocketMountComponent`. This ticket makes the assembled tree controllable at runtime: from Lua, from the developer console, over the Agent Bridge, and through the physics/interaction systems. It also makes an assembled instance durable through prefab JSON.

## Current State (grounded in code)
- `pkg/luabridge/prop_lua.go` already registers the `props` Lua namespace (`list`, `resolve`, `validate`, `get`, `pools`, `options`, `select`, `add_option`, `remove_option`, `clone`, `save`, `delete`) and single-token shell commands (`prop_get`, `prop_select`, `prop_clone`, `prop_save`, `prop_resolve`). Shell commands receive `ctx.Args` after the command name (`Output`/`ExecutionContext` in `pkg/luabridge/shell.go`), so a single `prop` command can parse subcommands.
- `pkg/luabridge/userdata.go` exposes `GameObject` methods including `AddChild`, `RemoveChild`, `GetChildren`, `CallHook`, `AddComponent`, `GetComponent`. There is no `GetChild(name)` or socket API yet.
- `engine/picking.go:163` `PickSceneObject` raycasts the whole scene and returns the hit `engine.GameObject`; `pkg/interaction/controller.go` resolves an `InteractiveComponent` from the hovered object. Because each assembled part will be a distinct scene object (ticket 0029), child hits work only if children are registered in the scene and have bounds/interactive components.
- `pkg/luabridge/prefab.go` already saves a `GameObject` tree to a `PrefabSpec` (`SaveGameObjectAsPrefab`), spawns it (`instantiateSpecRecursive`), and supports component details (`attachComponentFromSpec`). Socket/archetype metadata is not represented in `PrefabSpec` yet.
- `engine/components/components.go`: `RigidBodyComponent.SetKinematic`, `SetDynamic`, `SetMass`, `SetShape`; `ConstraintComponent` supports hinge/prismatic axes, limits, and break force/torque.
- Agent Bridge methods are registered in `pkg/luabridge/agent_server.go` (`engine.query_props`, `engine.resolve_prop`, `engine.query_prop`, `engine.get_prop`, `engine.set_prop_selection`, `engine.clone_prop`, `engine.query_prop_tree`); no archetype/instance methods yet.

## Functional Requirements

### 1. Props runtime service (`pkg/luabridge/prop_assembly_service.go`)
- `PropAssemblyService` owns an `ArchetypeRegistry`, an `Assembler`, and `instances map[string]*Assembly`; configured from workspace paths with `ArchetypesDir` (default `archetypes`, scanning `props/` and `items/`).
- `Spawn(archetypeID string, seed int64, pos engine.Vector3, name string) (instanceID string, err error)`; `ListArchetypes(tag)`, `ListInstances()`, `Instance(id)`, `View(id) string`, `SaveInstance(id, path)`, `LoadInstance(path, pos)`.
- Every instance is tracked and destroyed cleanly (`Destroy(id)`), removing the root and all descendants from scene/physics.
- Registration is lazy at `NewLuaBridge`/`SetWorkspacePaths`; a missing archetypes directory is not fatal (empty registry, diagnostic log).

### 2. Lua API
- Extend the existing `props` namespace without breaking it:
  - `props.archetypes([tag])` → array of `{id, tags}`.
  - `props.spawn(archetype, [seed], [x, y, z])` → instance id string; deterministic for a fixed seed.
  - `props.instances()` → array of instance ids with archetype and root object id.
  - `props.instance(id)` → root `GameObject` (same userdata metatable as other objects).
  - `props.view(id)` → human-readable hierarchy, sockets, and resolved children.
  - `props.save_instance(id, path)` / `props.load_instance(path, [x, y, z])`.
- `GameObject` methods:
  - `obj:GetSocket(name)` → socket handle table `{name, offset, rotation, child, filled}` or nil.
  - `obj:GetChild(name)` → child `GameObject` for a socket, or nil.
  - `obj:Attach(socketName, childObj)` → applies the socket local transform, parents the child, records it in `SocketMountComponent`, and dispatches `on_attach` through `CallHook` on the parent.
  - `obj:Detach(socketName)` → preserves the child's world transform, unparents it, clears socket state, and dispatches `on_detach`.
- Hooks: `on_attach(self, child)`, `on_detach(self, child)`, `on_child_destroyed(self, socketName, childID)` dispatched on the owning GameObject's scripts/components. Scripts attached with `AddScript` (ticket 0016) must receive them.

### 3. `prop` CLI command
Register one native command `prop` (single token; `ctx.Args` carries subcommands) in `pkg/luabridge/prop_lua.go`:
- `prop list [tag]` — archetypes and live instances.
- `prop spawn <archetype> [x y z] [--seed N]` — assemble at coordinates; print instance id.
- `prop view <instance>` — hierarchy + sockets + child ids.
- `prop edit <archetype|instance>` — open the ImGui editor/browser focused on the target (the editor UI itself is ticket 0031; phase 2 only wires the open request).
- `prop save <instance> <path.json>` — serialize the assembled tree to a prefab JSON.
- Keep the existing `prop_*` commands working for the node/pool authoring model until ticket 0031 removes it.

### 4. Physics and interaction routing
- On spawn, the root keeps its archetype body mode. Attached children with a `RigidBodyComponent` are set kinematic (or fixed to the parent via a constraint when `ConstraintComponent` is present), so they follow the root.
- `Detach` converts the child body to dynamic (`SetDynamic`) after preserving `GetWorldTransform` in its local transform, and adds it to the scene if needed.
- Child `InteractiveComponent`s remain independently targetable: `PickSceneObject` must return the child object, and `interaction.Controller` must hover/target that child. Add a test with a parent + child interactive object.
- Destroying a child (or the root) removes it from `SocketMountComponent` and must not leave dangling socket state.

### 5. Persistence
- `SaveInstance` serializes the root through `PrefabService.SaveGameObjectAsPrefab` (or a dedicated JSON writer) and adds an `archetype_id`/`seed`/`socket_mount` block so `LoadInstance` can restore the tree and socket state.
- `attachComponentFromSpec` learns to restore `SocketMountComponent` state (socket specs, child ids, filled flags) when loading.
- Round-trip test: spawn → save → destroy → load → same object/child counts, transforms, component values, and socket children.

### 6. Agent Bridge (consistency)
- Add `engine.query_prop_archetypes`, `engine.spawn_prop`, `engine.query_prop_instance`, `engine.save_prop_instance` mirroring the Lua/CLI operations, with `[agent:<id>]` console echo. Include them in the WS op map.

### 7. Tests
- Lua: deterministic `props.spawn` with fixed seed, `GetSocket`/`GetChild`, attach/detach preserving world transforms and dispatching hooks, view output contains the hierarchy.
- CLI: `prop list`, `prop spawn`, `prop view`, `prop save` return sensible output and mutate state.
- Physics: detached child becomes dynamic; attached child is kinematic/fixed.
- Interaction: child interactive object is picked independently of the parent.
- Persistence: save/load round-trip; invalid path errors cleanly.
- RPC: methods return the expected payloads and mirror to console.

## Verification & Acceptance Criteria
- [ ] `props.spawn("lamp_table_ceramic", 42, x, y, z)` creates one root + one GameObject per filled socket.
- [ ] `obj:GetChild("socket_bulb")` returns the child; `Detach` preserves its world position and makes it dynamic.
- [ ] `on_attach` / `on_detach` hooks fire on the owning object's `AddScript` instances.
- [ ] `prop list`, `prop spawn`, `prop view`, `prop save` work in the developer console.
- [ ] A child `InteractiveComponent` receives a reticle hit independently.
- [ ] Save → load restores the tree and socket state.
- [ ] Bridge methods return correct data and echo to console.
- [ ] `go build ./...`, `go test ./pkg/luabridge ./pkg/props ./pkg/interaction` pass.

## Dependencies
- Requires ticket 0029 (`pkg/props` archetype registry, assembler, `SocketMountComponent`).
- Reuses `pkg/luabridge/prefab.go`, `engine/picking.go`, `pkg/interaction`, and the existing `props` namespace.
- Leaves the ImGui browser/viewport/editor to ticket 0031.

---
### Clarification Log
- **Source:** supplied `tickets/0031.md` specification; phase 2 split decided in the ticket breakdown.
- **Spec mapping:** `prop:get_socket/get_child/attach/detach` maps to the Lua `GameObject` methods above; the `prop` console command is implemented as one command with subcommands because the shell parser accepts command arguments but not multi-word command names.
