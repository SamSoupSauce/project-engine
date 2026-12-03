# Ticket 0037: Presentation Polish, Lua FPS Default, Dynamic Museum Corridor, & Stick Figure Ragdoll

## Context & Objectives
Now that `kitchen_sink` instantiates props procedurally from Lua (Ticket 0036), we need to polish scene presentation, lock in the first-person control defaults, and replace static test geometry with an exact-fit procedural showcase hallway and a functional ragdoll player model.

## Requirements

### 1. Semitransparent Lamp Shades & Transmission Lighting
- Update the desk lamp material and shader parameters:
  - Lamp shades must use alpha blending/semitransparency rather than an opaque forward Blinn-Phong material.
  - Enable light transmission / back-face lighting so the parented point light illuminates the shade interior, passes through the translucent geometry, and properly casts illumination into the surrounding room.

### 2. Default to Lua FPS Controller Everywhere
- Set the default engine player controller to the Lua-driven FPS controller (implemented in Ticket 0035):
  - Must be active by default on game launch and scene boot, specifically including `kitchen_sink`.
  - Camera must bind directly to the player entity transform, pitch clamped to [-89°, 89°].
  - Default input handling must route through `OnInput` and `OnMouseMove` hooks with cursor capture enabled by default.

### 3. Procedural "Museum Corridor" for Kitchen Sink
- Remove fixed room dimensions from `scripts/scenes/kitchen_sink.lua`.
- Dynamically calculate the hallway dimensions based on `#Props` registered in the catalogue:
  - Generate a procedural hallway layout with floor, walls, and ceiling sized *only and exactly* to fit the instantiated props with uniform spacing (e.g., dedicated showcase alcoves or pedestals along the corridor).
  - Adding or removing a prop from the Lua registration table must automatically expand or contract the hallway length/tile count on scene generation.

### 4. Anthropomorphic Stick Figure Player Model with Ragdoll
- Create a basic procedural/primitive anthropomorphic stick figure model:
  - Standard humanoid hierarchy: Head, Torso, Upper/Lower Arms, Hands, Upper/Lower Legs, Feet.
  - Standard kinematic animation / transform sync when controlled by the Lua FPS controller (first-person shadow / third-person visibility).
- Rig the stick figure with a Jolt physics ragdoll:
  - Connected via `ConstraintComponent` / generic constraints (hinges for knees/elbows, ball-socket/cone limits for shoulders, hips, and neck).
  - Expose an activation hook in Lua (e.g., `Player.Ragdoll()`) that disables kinematic controller locks, unclamps limbs, and lets the body dynamically collapse under gravity and impulse.

### FPS aiming crosshair

- The `FPSController` enables a screen-center reticle while it owns the mouse (cursor lock), so the player can see the camera aim point before anything is hovered.
- The reticle is four white ticks around a small center dot, with a dark outline pass for readability against bright walls. It is drawn in the ImGui foreground pass and is hidden again when the cursor is released.
- The controller's existing `hud_crosshair` HUD object is kept as the scene-space reticle anchor; the overlay path guarantees the center cross remains visible in the running demo.

### Lamp interaction and subtree selection

- Added `scripts/components/LampInteract.lua`, shared by every procedural lamp body and both ceramic lamp prefabs. Its `Interact(target, actor)` hook accepts `"default"` or `"toggle"` and switches every `PointLight`/`SpotLight` in the lamp subtree while preserving each light's original intensity.
- Every lamp root now owns an `InteractiveComponent` with the `Interact` default verb; the Lua dispatcher passes the interaction target string and the player GameObject. `InteractionController.Actor` resolves the scene's `player` object.
- Fixed the demo input path so `E` press/release is routed through `InteractionController` (press starts the tap, release executes the default verb) instead of the old drawer-only shortcut that bypassed lamp interaction.
- Added `InteractiveComponent.SetHighlightWholeTree`/`HighlightWholeTree`; lamps enable it so hovering any part outlines every `Renderable`/`MeshRenderable` in the entire lamp, and looking away clears the whole set. Non-compound props retain the previous single-part hover behavior.

## Verification & Invariants
- `./bin/project-engine.exe --headless --scene=kitchen_sink --ticks=120` must exit 0 with zero panics.
- Automated tests verifying:
  - Hallway tile count scales deterministically with registered prop count.
  - Lamp shade alpha/material state registers as transparent with point-light transmission.
  - Player entity instantiates with standard Jolt ragdoll constraints intact.

---

## Clarification Log

- Ticket 0037's lamp-shade presentation requirement is being delivered in `bddd631` on the `0038-tilemap-grounding-stairs-lighting` branch because that branch is the current integration branch.
- Alpha/two-sided material state is declared in the lamp shade prefabs (`alpha`, `transmission`, `two_sided`) and consumed by the generic Material component; no lamp-specific Go rendering type was added.
- The renderer uses a second, back-to-front transparent pass after opaque geometry. Transparent draws disable depth writes and culling, then restore GL state. The forward shader flips normals on back faces and adds a bulb-to-shade transmission term.

## Completion

- Lamp shades now render with alpha blending and two-sided geometry.
- Parented point lights illuminate the inner shade surface; the shader's transmission term makes the bulb visibly glow through linen/cloth/glass shades.
- Added `SetAlpha`/`GetAlpha`/`SetTwoSided` Lua Material methods and prefab parsing support.
- Verified with `engine.capture_frame`: the frosted globe pendant shade is visible as a translucent, internally lit sphere; surrounding floor/wall fragments remain lit by the point light.
- Regression tests cover prefab alpha/two-sided state and shader ambient/point uniforms; package tests pass.

### Corridor, Stick Figure, and Ragdoll

- Added a `Props` registration table in `scripts/scenes/kitchen_sink.lua`; corridor bay count and dimensions derive from `#Props`.
- Added `scripts/lib/museum_corridor.lua`: floor, ceiling, side-wall, and end-cap blocks are instantiated from `museum/block`, each with a static Jolt collider. Removing one prop registration shrinks the corridor tile count from 38 to 34 for the current scene.
- Added `scripts/player/stick_figure.lua`: a procedural Head/Torso/Upper+Lower Arms/Hands/Upper+Lower Legs/Feet hierarchy under the player, with first-person body hiding and visible arms ahead of the near clip plane.
- Added `Player.Ragdoll()`: spawns dynamic Jolt parts with hinge constraints to the torso and disables the FPS walking tick.
- The legacy TMX remains queryable but is hidden in the kitchen scene so the procedural corridor is the visible room shell.

### Lamp shade bulb glow

- Bulb prefabs now carry a warm material tint and an `emissive` term; the generic `MaterialComponent`/`MeshRenderable` path uploads `uEmissive`, so bulbs read as light sources instead of dark glass.
- Bulb socket offsets now place the bulb inside the shade volume instead of above the shade apex.
- Lamp assembly keeps the bulb mesh visible; emissive bulbs are deferred until after translucent shades are drawn so the shade does not paint the bulb into a dark silhouette.
- The forward shader adds a view-aligned, distance-focused transmission lobe on translucent shades. It uses a warm transmission tint and a narrow near-bulb falloff, producing a shaped hotspot rather than a flat glowing shell.
- Shade materials retain their authored alpha/transmission values and render in the transparent pass; emissive bulbs are drawn afterward, preserving both the translucent glow and a clearly readable 3D bulb model.

### Destructible lamp tops

- Procedural lamp roots now receive a Lua `LampBreak` component with the catalog `shade_break_force` threshold.
- A hard velocity change breaks the top off: every light in the lamp subtree is disabled and its emissive term is cleared, then the original shade/bulb children are removed.
- The detached shade and bulb are spawned as separate scene-root props with their own dynamic `RigidBody` components; they are no longer children of the lamp body.
- The detached bulb carries `BulbBreak`; on first surface impact it is replaced by lightweight physical `glass_fragment` props using the `glass` material.
- Regression coverage: `TestLampBreakTopSeparatesShadeAndBulbAndTurnsBulbOff` verifies light-off state, separate props, and bulb-to-glass replacement.

### Lamp showcase visual pass

- Default showcase lamps now use explicit, distinct shade styles instead of independent weighted picks: frosted globe (table), cream drum (floor), black cone (pendant), and wide linen (desk).
- The steel floor lamp body is grounded at `y = 0` (its mesh origin is the base); the legacy ceramic lamp registration was also lowered so it no longer floats.
- Bulb meshes are hidden after assembly. The warm transmission/halo on the shade is now the only visible light source; detached bulbs stay hidden and their point lights are disabled immediately.
- Broken lamp tops receive opposite lateral offsets and impulses, so the shade and bulb become visibly separate props instead of falling as one stack.
- Regression coverage: `TestLampShowcaseGroundsFloorLampVariesShadesAndHidesBulbs` and the updated `TestLampBreakTopSeparatesShadeAndBulbAndTurnsBulbOff`.

### JointDisconnected hook

- `ConstraintComponent` now exposes `OnJointDisconnected(child, parent, pullVector)` and invokes it before the existing `OnJointBreak` callback when a breakable joint snaps.
- Lua constraints created through `AddComponent("Constraint", ...)` bind that callback to a `JointDisconnected` hook on the constrained GameObject, dispatched through the normal component/script hook path.
- Hook arguments are `(child, parent, pullVector)`; filters and listeners use the same `Component(...)`/script conventions as other lifecycle hooks.

### JointTranslate hook

- `ConstraintComponent` now records the GameObject its joint points to (`Target`) and exposes it through the engine-level `JointTargetProvider` interface.
- `TransformComponent.Translate` and the spawned-tree translation path notify every target once with `JointTranslate(sourceTransform, newPosition)`. Broken or destroyed constraints clear the target, so a released joint no longer emits translation hooks.
- Lua custom components and scripts receive the hook through `LuaComponent`, `ScriptComponent`, and `ScriptContainerComponent`; the hook accepts the source Transform and local position.
- Regression coverage: `TestTransformTranslateTriggersJointTranslateOnJointTarget`, `TestParentTranslateAlsoTriggersJointTranslate`, and `TestConstraintJointTranslateHookFiresOnJointTarget`.

### First-person player visibility

- The first-person FPS view now hides the entire procedural stick-figure model, including the previously visible viewmodel arms. The full rig is restored when `FPSController.first_person` is false (third-person toggle).
- Visibility is applied during `StickFigure` initialization as well as each tick, so the player body cannot flash for one frame at spawn.
- Regression coverage: `TestFirstPersonHidesEntirePlayerModel`.


### True 3D prop shells

- Regenerated all lamp shade assets as hollow shells instead of single open frustum sheets. `tools/gen_lamp_models.py` now emits an exterior wall, an interior wall, and annular top/bottom rim surfaces with a real wall thickness (`shell_frustum`), plus a hollow `shell_sphere` for the frosted globe.
- Shell normals are calculated per surface: exterior normals point out of the material, interior normals point into the cavity, and rim normals point through the annular faces. Triangle winding is checked against each face normal while generating the mesh, so back-face lighting and two-sided transmission read correctly.
- The transparent pass now keeps two-sided rendering enabled for thin-walled transmission shades, allowing the interior surface to catch the bulb falloff rather than appearing as a black hole through the outer shell.
- Regression coverage: `TestLampShadeAssetsAreHollowShellsWithCorrectNormals` verifies every generated shade has rolled-in interior and exterior normals and sufficient shell geometry.

### Lamp collision and hanging swing

- Tall lamps now have a dynamic root body shaped from the actual floor/base/pole
  extents (`half_extents` + `shape_offset`) instead of a generic cube at the
  origin. Every shade and bulb prefab carries a kinematic `follow_parent`
  collision body synchronized to its visual Transform each physics step.
- The FPS character now updates on `LayerPlayer`. Attachment parts live on a
  dedicated `LayerAttachment`; the pair filter lets the player and static world
  hit lamp parts while keeping lamp parts from colliding with their own dynamic
  lamp body.
- Ceiling lamps create a static ceiling anchor and low-friction hinge in
  `Lamp.spawn`, making the pendant a real pendulum. The anchor is scene-owned and
  cleaned up when a random lamp is replaced.
- Detached lamp parts remove their follow body before becoming independent
  dynamic debris.
- Verification: walking into the floor lamp stops the FPS character at the tall
  pole; walking into the pendant shade rotates the lamp around its ceiling hinge
  while the shade and bulb follow, then the lamp settles at the hinge limit.

### Interactive hover glow

- `applyOutlineToObject` now drives the modern `MeshRenderable` path (as well as the legacy `Renderable` path), so prefab props with a real mesh show the highlight.
- The mesh shader adds a view-dependent emissive rim (`uOutlineMode`/`uOutlineColor`) that lights the silhouette edge without repainting the whole object. `InteractiveComponent` supplies the cached amber `DefaultHighlightTint` and the controller clears it as soon as the reticle leaves the object.
- The KitchenSink scene now owns an `interaction.Controller`; each frame its reticle raycast sets `InteractiveComponent.Hovered`, which propagates to `MeshRenderable.SetOutlined`. The outline tint/width can also be driven from Lua with `MeshRenderable:SetOutlined`, `IsOutlined`, and `SetOutlineColor`.
- The FPS camera is used for the hover ray, so walking up to a prop and putting the reticle on it is enough to show the glow; looking away clears it.
- Regression coverage: the outline/rim draw path plus `TestInteractiveHoverOutlinesMeshRenderable` (hover state → MeshRenderable outline) and the existing interaction controller look-away test.

- Raycast resolution now also returns the concrete object hit by the ray. For a compound prop such as the side table, the interactive owner stays the root (so its Lua hook/menu still runs), but the hover outline is applied only to the hit drawer child. When the coarse parent body catches the ray instead of the drawer collider, resolution picks the nearest child mesh AABB to the hit point.
- The highlight is now a slightly expanded, fat wireframe of the hit part's own mesh, drawn after the lit object with `PolygonModeWireframe`, a 3px line width, and `LEQUAL` depth. The same model is reused (no replacement silhouette mesh), so every visible edge is traced without tinting the whole surface.
- `InteractionState.HoveredPart` carries the hit child through press/release, and the Lua verb dispatcher passes its id as the third hook argument. `OnSideTableInteract` now receives `drawer_top_1` / `drawer_bottom_3`, so top and bottom drawers toggle independently.
- Verified live: aiming at the top drawer draws the fat wireframe only over `drawer_top_1`; aiming at the bottom drawer (including a ray that hits the table root body) draws it only over `drawer_bottom_3`; the table root and other drawer remain normal. Calling `OnSideTableInteract` with each part id opens only that drawer.
