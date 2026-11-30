# Ticket 0038: Tilemap Collision Grounding, Step-Up Stair Traversal, & Light Pipeline Fixes

## Context & Objectives
The Lua FPS controller is functional, but movement is decoupled from actual environment geometry (relying on a fallback infinite/magic floor height plane), stairs block player velocity like vertical walls, and point/ambient light evaluation in the forward shader passes has regressed or is failing to bind uniform buffers.

## Requirements

### 1. Tilemap Physics Grounding (Kill the Magic Floor)
- Strip any hardcoded `floorY` clamps or plane-bound ground locks in `scripts/controllers/fps.lua` and Go controller logic.
- Ground detection and vertical support must run strictly against world collision shapes:
  - Configure the player's Jolt `CharacterVirtual` (or kinematic capsule body) to cast a shape downward against the static tilemap collision layer.
  - Compute ground normal, contact slope, and supported state directly from Jolt collision manifold contacts.
  - Gravity, jump impulse, and terminal velocity must integrate against actual mesh/box tile bounds.

### 2. Walkable Stairs (Step-Up Traversal)
- Player capsule must seamlessly navigate stair geometry without catching on horizontal step lips or treating each riser as a sheer wall:
  - Set Jolt `CharacterVirtual` `MaxSlopeAngle` to $\ge 45^\circ$ ($0.785\text{ rad}$) and configure `MaxStepHeight` (e.g., $0.25\text{m} - 0.35\text{m}$) to auto-step vertical risers.
  - Implement continuous collision step-up: if forward movement is impeded by a collision normal with height $\le \text{MaxStepHeight}$, smoothly project the capsule up and over the riser rather than killing forward linear velocity.
  - Ensure downward step-snapping prevents the player from floating or launching into freefall when running down stair sequences.

### 3. Lighting Pipeline Restoration
- Audit and restore the broken lighting pipeline:
  - **Light Registry & Uniforms:** Verify that spawned `PointLight` and `DirectionalLight` components register with the active render scene and populate the GPU lighting UBO/SSBO array (positions, radiuses, colors, intensities).
  - **Shader Attenuation:** Verify the forward/alpha shader passes sample light buffers correctly and calculate quadratic distance attenuation ($\frac{1}{1 + d^2}$) with non-zero falloff ranges.
  - **Parent Transform Sync:** Ensure parented lights (like the desk lamp's child point light) update their world positions whenever their parent transform moves or initial scene placement resolves.
  - **Ambient Floor:** Ensure minimum ambient term ($> 0.0$) is passed to prevent unlit scene fragments from crushing to pitch black.

## Verification & Invariants
- `./bin/project-engine.exe --headless --scene=kitchen_sink --ticks=180` exits 0 with zero panics.
- Automated tests verifying:
  - Player controller vertical position tracks varying tilemap elevation and drops into voids if tiles are removed.
  - Capsule ascends a multi-step stair prefab without forward velocity reduction.
  - Active light count $> 0$ in the render pass when a lamp/light prop is instantiated, with non-zero lighting contributions registered on nearby surface fragments.

---

## Clarification Log

- The repository already has `spatial.CharacterController` backed by Jolt `JPH_CharacterVirtual`; 0038 exposes it to Lua and makes the FPS controller use it instead of moving the player transform directly.
- The current lighting API is point/spot based. A `DirectionalLight` component was added and is instantiated as the museum key light; point/spot registry, uniform upload, ambient floor, and parented-light behavior are verified and covered by tests.
- The forward shader now uses exact `1/(1+d²)` point attenuation with a soft range edge; the previous near-field windowing was removed.

- The ambient term is now a real `uAmbient` uniform uploaded per draw (`0.18`) instead of a shader literal.
- Framebuffer sampling under the live `kitchen_sink` scene: with point lights enabled, sampled floor/wall pixels were `(85,90,95)` and `(110,56,19)`; after setting the four point-light intensities to zero, the same pixels fell to `(13,15,18)` and `(15,8,3)`, confirming non-zero fragment contribution from the light path (not just ambient). Intensities were restored afterward.


## Completion

- Added Lua `CharacterController` component support (`AddComponent` plus methods/fields).
- `scripts/controllers/fps.lua` now:
  - adds a Jolt `CharacterController` to the player;
  - drives only desired horizontal velocity;
  - lets `CharacterVirtual` resolve gravity, floor contact, slope, step-up, and downward floor snapping;
  - uses `cc:GetPosition()` for the camera and `cc:Jump()` for jumping;
  - keeps movement/camera math in Lua.
- Removed the transform-only fallback as the primary player path; the fallback remains only for content that deliberately omits a physics character.
- Configured FPS character defaults: capsule radius `0.35`, half-height `0.55`, max slope `45°`, step-up `0.35`, stick-to-floor `0.45`, gravity `-9.81`.
- Added regression coverage:
  - FPS test verifies grounding, W movement with physics stepping, camera look, and falling after the support floor is removed.
  - Existing `TestWorldMapStaticCompoundColliderAndCharacterStairsCorners` verifies capsule stair traversal without losing forward progress.
  - Lamp test now verifies a parented point light follows its owner transform.
  - Kitchen-sink runtime test verifies active lights are collected after procedural prop spawn.
- `./bin/project-engine.exe --headless --scene=kitchen_sink --ticks=180` exits 0.

### SunLight day/night cycle
- Added `SunLight` (`engine/components/sun_light.go`), a scene-wide directional light with `TimeOfDay` (0-24 hours), `TimeScale` (simulated hours per real second), `SunriseHour`, `SunsetHour`, and `DawnColor`.
- The cycle computes a normalized solar direction, a warm dawn/dusk color blend, and an intensity curve that is zero below the horizon. It uses the existing `LightKindDirectional` renderer path, so no second shader or light buffer was added.
- Exposed the component through `AddComponent`, prefab details, `GetComponent`, serialization, help/docs, and Lua controls: `SetTimeOfDay`, `GetTimeOfDay`, `SetTimeScale`, `GetTimeScale`, `AdvanceTime`, and `IsDaytime`.
- Kitchen sink's `museum_sun` now uses `SunLight` with a 24-hour cycle in eight real minutes; the point-light lamps remain independent night lighting.
- Verified a live noon frame and a midnight frame through `engine.capture_frame`; the sun contribution is present at noon and off at midnight while lamp lighting remains.

### ParentTranslate hook

- Added `GameObject.ParentTranslate(delta)` and `TransformComponent.ParentTranslate(delta)`.
- The call cascades through every spawned Transform in the object tree; unspawned nodes are ignored so prefab/editor instances do not move with runtime parents.
- `TransformComponent.Translate` now fires a `ParentTranslate(parent, newPosition)` hook recursively on descendant GameObjects that have a Transform. The hook receives the originating parent Transform component and its new local Vector3 position; objects without a Transform are filtered out but traversal continues through them.
- Exposed through Lua `GameObject:ParentTranslate(x, y, z)` and `Transform:ParentTranslate(x, y, z)`, plus `obj:CallHook("ParentTranslate", ...)`; components implementing `ParentTranslateHook.OnParentTranslate(parent, position)` are notified.
- Lua custom components/scripts can implement `ParentTranslate(parent, position)`; `LuaComponent`, `ScriptComponent`, and `ScriptContainerComponent` forward the hook with a Transform userdata and a `{x,y,z}` position table.
- Covered by `TestParentTranslateMovesSpawnedTreeOnly`, `TestParentTranslateDispatchesComponentHook`, and `TestParentTranslateLuaMovesSpawnedTree`.

### Recursive hook dispatch

- Added Lua `GameObject:CallHookTree(hookName, [filter_components], ...)` (alias `CallHookRecursive`) and Go `GameObject.WalkTree`.
- `CallHookTree` walks the receiver and all descendants in pre-order. A `nil` filter dispatches on every node; otherwise only nodes with at least one component from the supplied list receive the hook.
- Filters accept component-name strings, `ComponentClass` userdata, type tokens, and component instances; the return value is the number of hook handlers invoked.

### Showcase lighting brightness

- Raised the forward-pass ambient floor from `0.18` to `0.66`, the museum `SunLight` intensity from `0.72` to `2.0`, and the lamp point-light ranges/intensities so the corridor reads as a lit room rather than a black hallway.
- The shade transmission lobe remains the source of the visible bulb halo; the hidden bulb mesh never contributes a hard silhouette.


### Parent transform composition and recursive ParentTranslate

- `CombineTransforms` now applies the parent's rotation and scale to the child's local position before adding the parent position, and composes parent/child rotations through quaternions. A child Transform is now a true local offset after the parent Transform instead of being added in world space.
- Added `WorldToLocalTransform`, the inverse composition used by physics sync and `RigidBody.SetPosition`/`SetRotation`; parented bodies now keep local child Transforms while Jolt continues to report world-space poses.
- `GameObject.ParentTranslate` moves the spawned subtree once without firing duplicate callbacks, then dispatches `ParentTranslate` recursively to descendants with a Transform component. Direct `Transform.Translate` uses the same recursive dispatch.
- Regression coverage: `TestCombineTransformsAppliesParentRotationAndScale`, `TestWorldToLocalTransformRestoresChildOffset`, and `TestParentTranslateHookRecursesThroughTransformDescendants`.
