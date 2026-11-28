# Ticket 0031: ImGui Prop Browser, 3D Socket Viewer/Editor, and Legacy Prop Migration

## Overview
Final phase of the GameObject-first prop architecture. Tickets 0029 and 0030 deliver the schema, deterministic assembler, Lua/CLI control, physics/interaction routing, and persistence. This ticket delivers the authoring surface in Dear ImGui — browser, live 3D viewer with socket gizmos, hierarchy/socket editor — and retires the legacy prop paths that bypass GameObject composition.

## Current State (grounded in code)
- `engine/imgui_prop_editor.go` (304 lines) is a `PropBrowserWindow` backed by `PropBrowserBackend`: prop list, search, seed slider, resolution preview, and a node/pool tree editor added in ticket 0027. It edits the legacy `engine.Prop` node/pool model, not GameObject assemblies.
- `engine/imgui_overlay.go` owns the ImGui context and `DrawUI func()`; there is no offscreen render target. `engine/gl_context.go` only exposes the window framebuffer (`FramebufferW/H`), and `engine/renderer.go` submits draw commands for the main pass. A live 3D preview inside an ImGui window therefore needs a new offscreen color+depth target and a preview camera.
- `engine/picking.go` has `Camera3D`, `ScreenPointToRay`, and bounds estimation, which can be reused for socket picking/gizmo hit-testing.
- Legacy paths to retire or bridge:
  - `engine/prop.go`: `Resolve` → `ResolvedLeaf{Model, Material}` (leaves are not GameObjects).
  - `pkg/props/factory.go`: `PropRegistry.LoadDirectory` reads `scripts/props/*.lua`, `SpawnProp` creates one flat GameObject with a hardcoded `MeshRendererComponent`/`RigidBodyComponent`, and Lua manifests expose `on_spawn`/`on_collision`/`on_joint_break`.
  - `pkg/luabridge/prop_service.go` + `prop_lua.go` author the node/pool model (`prop_select`, `prop_clone`, etc.).
- `pkg/luabridge/prefab.go` provides GameObject-tree JSON save/spawn used by ticket 0030.

## Functional Requirements

### 1. Prop browser tab (extend `engine/imgui_prop_editor.go`)
- Two sections: **Archetypes** (filter by tag, search by id/name) and **Instances** (live assembled props with root object id).
- Selecting an archetype shows tags, socket count, child-pool summary, and a "Spawn" button.
- Selecting an instance shows its root, object count, seed, and a "Save as JSON" button.
- Backend interface additions implemented by an adapter in `pkg/luabridge` (engine must not import `pkg/props`): `ListArchetypes(tag)`, `ListInstances()`, `SpawnArchetype(id)`, `InstanceSummary(id)`, `SaveInstance(id, path)`, `OpenTarget(target)`.

### 2. Live 3D viewport with socket gizmos
- Add an offscreen preview target (`engine/preview_target.go`): FBO color+depth, resize to the ImGui pane, render only the selected prop subtree through the existing `Renderer` with a dedicated orbit camera.
- Controls: left-drag orbit, middle/right-drag pan, wheel zoom, double-click to frame the selection. Camera state persists per selected prop.
- Socket gizmos: draw each socket's local axes and a wireframe bounding box at its world transform in the viewport using the ImGui draw list projected through the preview camera. Gizmo hit-testing selects the socket in the hierarchy panel.
- Render only when the tab is visible; restore the main GL viewport/state after the preview pass (the overlay already backs up GL state).
- Headless mode: the viewport is a no-op with a clear placeholder; all editor operations remain testable headlessly.

### 3. Hierarchy and socket editor
- Tree view: root GameObject → socket children → nested sockets, with component badges and object ids.
- Socket editing: add/remove socket, edit `offset` (Vec3), `rotation` (Vec3), `accepts_tags`, `optional`, `empty_chance`, and `child_pool` entries (archetype, weight, overrides JSON).
- "Test roll" button re-assembles the selected archetype with a chosen seed and shows the resulting tree without saving.
- Component overrides editor: key/value fields per component, validated against the registry before applying.
- Toolbar: New archetype, Save (validated JSON, atomic write), Save As, Delete with confirmation.
- All writes go through the 0029 registry/assembler validation; invalid JSON is never persisted.

### 4. Legacy migration and removal
- Define a conversion path: `engine.Prop` node/pool manifests and `scripts/props/*.lua` manifests become `archetypes/props/*.json` (one archetype per prop, each pool option mapped to a child-pool entry).
- Keep a read-only compatibility shim for one release: `props.list/resolve` may read legacy manifests, but new spawn paths must use the GameObject assembler. Emit a deprecation warning naming the replacement.
- Remove the hardcoded single-mesh spawn path in `pkg/props/factory.go` (`SpawnProp` must delegate to the assembler) and the `ResolvedLeaf` preview in the ImGui editor.
- Update `engine.json`/workspace docs for `archetypes_dir`; update `skills/use-project-engine/SKILL.md` with the new `prop` command and archetype schema.
- Add a migration check to CI or a test that fails if a prop is spawned without a GameObject tree.

### 5. Tests
- Headless ImGui tests: browser lists archetypes/instances, selecting/expanding the tree works, add/remove socket mutates the in-memory archetype, save writes valid JSON, invalid overrides are rejected.
- Viewport math: socket gizmo projection matches the expected screen positions for a known camera; headless mode does not require a GL context.
- Migration: a legacy node/pool manifest converts to an equivalent JSON archetype, and spawning the converted archetype produces the same model/material choices for a fixed seed.
- No legacy leaf spawn remains: a test asserts `SpawnProp` returns a root with children (or an explicit "not an assembly" error) and never a bare mesh leaf.

## Verification & Acceptance Criteria
- [ ] Browser tab lists archetypes by tag and live instances; spawn and save buttons work.
- [ ] Viewport renders the selected prop with orbit/pan/zoom and draws socket axes/boxes at correct projected positions.
- [ ] Hierarchy/socket editor adds, removes, and edits sockets and pool weights; save produces valid JSON accepted by the 0029 registry.
- [ ] "Test roll" shows deterministic results for a seed without persisting.
- [ ] Legacy `scripts/props/*.lua` and `engine.Prop` authoring paths are either converted or clearly deprecated; no new spawn uses a flat mesh leaf.
- [ ] `go build ./...`, `go test ./engine ./pkg/luabridge ./pkg/props` pass; headless tests do not need a display.
- [ ] `docs`/skill documentation covers the new schema, `prop` command, and editor.

## Dependencies
- Requires tickets 0029 (registry/assembler/SocketMount) and 0030 (runtime service, Lua/CLI, persistence).
- Adds an offscreen preview target to `engine`, which is independent of the main window pass.
- The supplied 0031 spec's "Prop Browser, Viewer & Editor GUI" and "Overrides Legacy Model Nodes" sections are implemented here; its schema/assembler/runtime sections are split into 0029/0030.

---
### Clarification Log
- **Source:** supplied design-assistant specification for the composable prop architecture.
- **Split:** 0029 = schema/registry/assembler; 0030 = runtime Lua/CLI/physics/persistence; 0031 = GUI + legacy migration.
- **Known gap:** the engine has no offscreen render target or light component; the live viewport work and any `LightEmitter` support must add them rather than assume they exist.
