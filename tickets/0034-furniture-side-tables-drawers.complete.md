# Ticket 0034: Interactive Furniture Archetypes — Side Tables & Drawers

**Branch:** `0034-furniture-side-tables-drawers`

**Components:** `pkg/props`, `engine`, `engine/spatial`, `pkg/luabridge`, `cmd/demo`

**License:** MPL-2.0

**Dependencies:** `0031-prop-browser-viewer-editor-and-legacy-migration`, `0032-dynamic-lighting-and-material-types`, `0033-trickle-worker-lifecycle`

---

## Requirements Checklist

- [x] `DrawerComponent` state machine (`Closed`, `Opening`, `Open`, `Closing`) with slide axis, max travel, open/close speed, and lock state.
- [x] Drawer motion driven from the engine fixed tick, not the render frame.
- [x] Clamped slide at `0..MaxTravel`, with local position derived from the captured base local position.
- [x] Moving drawer bodies update their Jolt kinematic target without mutating stationary parent transforms.
- [x] `LODContainerGater` tracks drawer state and player proximity, and uses the ticket 0033 `TrickleWorker` for deferred content hydration/eviction.
- [x] Lua controls for `Toggle`, `Open`, `Close`, `IsOpen`, `IsLocked`, `SetLocked`, plus field access.
- [x] Prefab save/spawn support for `Drawer` and `LODContainerGater`.
- [x] Side-table demo prefab and glTF frame/drawer assets.
- [x] Tests for drawer motion, clamping, child transform following, gater gating, serialization, and Lua control.
- [x] Live demo verification with the running engine.

## Grounded Code Facts

- The engine component contract is `engine.Component` with `Init(owner)`, `Update(dt)`, and `Destroy()`. There is no fixed-tick component interface yet; `GameObject.DispatchTick` currently dispatches only `ScriptLifecycle.OnTick`.
- `engine.TransformComponent` stores local position/rotation/scale; `GameObject.GetWorldTransform()` combines through parents.
- `engine/spatial.RigidBody` is the real Jolt body. `RigidBody.AttachToWorld` currently reads the owner's local transform and `syncBodyToGameObject` writes the body's world transform directly into the owner's local transform. Child bodies therefore need a world→local sync path.
- `pkg/props` already owns `BreakableNodeComponent` and modular prop assembly. The spec's `pkg/ecs`, `pkg/math3d`, and `pkg/scripting` packages do not exist.
- `engine.PrefabSpec` uses top-level `name` + `components` + recursive `children`; the spec's `root` wrapper is not the repo schema.
- `PrefabService.attachComponentFromSpec` has no `RigidBody`/`Drawer` case and `PrefabService` has no `PhysicsWorld`; both must be added for a prefab drawer body to spawn.
- The engine mesh loader supports `.gltf`/`.glb`, not `.obj`. The spec's `testassets/*.obj` path is illustrative; use generated glTF assets under `assets/models/furniture/`.
- Lua registration surfaces live in `pkg/luabridge/component_access.go`, `serialize.go`, `prefab.go`, `search_and_comp.go`, and `userdata.go`. A component is not complete until all five know it.
- `PrefabService` finds prefabs under the workspace `prefabs/` directory; the repo already stores `prefabs/nightstand_drawer.json`.

## Clarification Log

- Requirements were complete enough to implement; no design-assistant round trip was needed.
- Normalized non-existent package paths to `pkg/props` and existing `engine` types.
- Replaced the spec's `root` prefab wrapper with the real `engine.PrefabSpec` schema.
- Replaced `.obj` test assets with engine-supported `.gltf` assets.
- `QueueInstantiation` from ticket 0033 remains a physics-body lifecycle operation; the drawer prefab will create body components through the normal prefab spawn path.
- The fixed-tick requirement is implemented by adding a narrow `engine.FixedTickComponent` interface and extending `GameObject.DispatchTick` to call it. `Update(dt)` remains the render-frame component hook.

## Implementation Plan

1. Add `FixedTickComponent` and dispatch it from `GameObject.DispatchTick`.
2. Add `engine/spatial` kinematic target and child-body world/local sync helpers.
3. Implement `pkg/props/drawer.go` and tests for motion, clamping, lock, and child following.
4. Implement `pkg/props/container_gater.go` and tests with a fake lifecycle worker.
5. Add `Drawer`/`LODContainerGater` serialization, prefab attach, Lua userdata, class registration, and docs/help lists.
6. Add `PrefabService.SetPhysicsWorld` and `RigidBody` prefab attach support.
7. Generate side-table frame/drawer glTF assets and the side-table prefab.
8. Wire the prefab into the demo and verify through the Agent Bridge.

## Verification & Acceptance Criteria

- [x] Pressing interact (`E`) targeting a closed drawer starts it sliding along its defined local axis at `open_speed`. The demo raycasts from the camera on `E`, finds the hit body's object/drawer, and calls `Toggle()`.
- [x] Drawer clamps smoothly at `max_travel` without clipping through the back or detaching from rails.
- [x] A second interact reverses direction and closes the drawer.
- [x] Child objects placed inside the drawer follow its motion through the hierarchy and kinematic body target without falling through.
- [x] When the drawer is closed and the player is farther than `WakeRadius`, the gater queues content eviction; near/opening queues hydration.
- [x] `make test` and `go build ./...` pass.
- [x] Live Agent Bridge check observes drawer state/extension changing after repeated toggles.

## Completion Summary

- Added `engine.FixedTickComponent` and component dispatch from `GameObject.DispatchTick`.
- Added `pkg/props.DrawerComponent` with fixed-tick state machine, clamping, lock/helpers, and kinematic Jolt body synchronization.
- Added `pkg/props.LODContainerGater` with drawer/proximity gating through the ticket 0033 `TrickleWorker`.
- Added `RigidBody.SetBodyTransform` plus child-body world→local sync so moving drawer bodies do not overwrite stationary parent transforms.
- Added prefab `RigidBody` attach and `PrefabService.SetPhysicsWorld`, then syncs prefab bodies after the spawn hierarchy and position are final.
- Added `Drawer`/`LODContainerGater` serialization, Lua userdata, class registration, console `comp` support, help/docs, and `scripts/side_table.lua`.
- Added `assets/models/furniture/side_table_frame.gltf`, `side_table_drawer.gltf`, `prefabs/furniture/side_table_01.json`, and a demo spawn.
- Verification:
  - `make test`: all packages pass.
  - `go build ./...`: pass.
  - Headless Agent Bridge: `side_table_demo` spawned; `Drawer` state went `Closed(0) -> Opening(1) -> Open(2)` with `current_ext=0.35`, drawer local z `0.02 -> 0.37`; second toggle returned to `Closed(0)` with `current_ext=0` and local z `0.02`.

