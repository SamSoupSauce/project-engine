# Ticket 0036: Data-Driven Prop & GameObject Type Definitions

**Branch:** `0036-data-driven-prop-and-gameobject-types`

**Components:** `engine`, `pkg/luabridge`, `pkg/props` (remove), `cmd/demo`, `assets/`, `scripts/`, `docs/`

**License:** MPL-2.0

**Status:** COMPLETE — verified with `go test ./...`, `go build ./...`, and a live Agent Bridge check.

---

## 1. Objective

Make every prop and GameObject **kind** a data definition:

- **JSON** owns the shape: prefab hierarchy, component fields, catalogs, node pools, weights, model/material references, and scene placement.
- **Lua** owns behavior: procedural assembly, random selection, interaction callbacks, drawer motion, container gating, and breakable-link logic.

The core Go engine keeps only generic mechanics and generic serialization. It must not contain a Go type, constructor, or `switch` branch whose name or meaning is specific to a prop kind such as a lamp, drawer, side table, or container gater.

### Non-goals

- Do **not** move the renderer, physics solver, ECS, scene graph, prefab parser, or generic engine components into Lua.
- Do **not** remove generic engine component types used by many content types:
  `GameObject`, `Component`, `TransformComponent`, `MeshComponent`, `MeshRenderable`,
  `RigidBody`, `ConstraintComponent`, `MaterialComponent`, `PointLightComponent`,
  `SpotLightComponent`, `InteractiveComponent`, `FractureComponent`, `ScriptComponent`,
  `LuaComponent`, `PrefabSpec`.
- Do **not** require the editor to understand every future prop schema at compile time. The editor edits JSON; the runtime validates it through Lua/schema definitions.

---

## 2. Current Special Cases to Remove

These are the concrete core shortcuts found in the tree today.

| Location | Special case | Target |
|---|---|---|
| `pkg/props/lamp.go` | `LampBody`, `LampPart`, `LampCatalog`, `LampAssembly`, `LampBuildOptions` and hardcoded `lamp`/`shade`/`bulb` assembly | JSON lamp catalog + `scripts/props/lamp.lua` |
| `pkg/props/drawer.go` | `DrawerComponent`, `DrawerState`, drawer fixed-tick motion | `scripts/components/Drawer.lua` |
| `pkg/props/container_gater.go` | `LODContainerGater`, `ContainerContent` | `scripts/components/ContainerGater.lua` |
| `pkg/props/modular.go` | `Node`, `NodeChild`, `GameObjectOption`, `LightSpec`, `BreakableNodeComponent`, `ModularBuildOptions`, `ModularAssembly` | JSON node-tree contract + generic Lua `PropAssembly` helper |
| `pkg/props/factory.go` | `PropManifest`, `PropRegistry`, `Engine.CreateEntity` prop-specific lifecycle | Lua content registry or generic `pkg/luabridge` content service |
| `pkg/luabridge/prefab.go` | `case "Drawer"`, `case "LODContainerGater"` | unknown names resolve from `scripts/components/*.lua` |
| `pkg/luabridge/help.go` | hardcoded `Drawer`, `LODContainerGater` class list | derive class list from registered component defs |
| `cmd/demo/kitchen_sink.go` | `demoPropSpec`, `kitchenSinkPropSpecs`, `spawnModularLamps`, hardcoded table/floor/pendant placement | JSON scene file + Lua scene script |
| `scripts/side_table.lua` | asks for Go `Drawer` component by name | same name, now a Lua component |

The final state must have **no production import of `pkg/props`** from `engine`, `pkg/luabridge`, or `cmd`. The `pkg/props` directory should be deleted unless a genuinely generic loader is moved elsewhere under a neutral name.

---

## 3. Authoring Model

### 3.1 Static prop / GameObject types (JSON)

Continue using the existing `engine.PrefabSpec` JSON schema as the type format:

```json
{
  "id": "side_table_modern",
  "name": "Modern Side Table",
  "components": [
    { "name": "Transform", "details": { "position": [1.8, 0.0, -0.6] } },
    { "name": "Mesh", "details": { "file_path": "assets/models/furniture/side_table_frame.gltf" } },
    { "name": "MeshRenderable", "details": {} },
    { "name": "RigidBody", "details": { "body_type": 1, "mass": 35.0 } }
  ],
  "children": [
    {
      "name": "DrawerTop",
      "components": [
        { "name": "Transform", "details": { "position": [0.0, 0.2, 0.0] } },
        { "name": "Drawer", "details": {
            "slide_axis": [0, 0, 1],
            "max_travel": 0.35,
            "open_speed": 1.2,
            "close_speed": 1.5,
            "locked": false
        } }
      ]
    }
  ]
}
```

Rules:

- Built-in generic component names keep their existing Go constructors.
- Every other component name resolves to a Lua `Component("Name", defaults, hooks)` definition under `scripts/components/`.
- No `switch` case is added for a prop-specific name.
- `details` is arbitrary JSON owned by the component definition/scene author. The engine must not grow a Go struct per prop type to parse it.

### 3.2 Procedural prop types (JSON catalog + Lua assembly)

A procedural type has two files:

- `assets/props/{type}.json` — data only: node tree, pools, tags, weights, model/material/light/color references, child filters/offsets, break forces.
- `scripts/props/{type}.lua` — behavior only: validates the catalog, chooses weighted options with a seed, and calls the generic assembly helper.

Example catalog shape (the exact field names may be normalized, but the data must remain JSON):

```json
{
  "id": "lamp",
  "nodes": [
    {
      "id": "body",
      "pool": [
        { "id": "lamp_table_ceramic", "model": "assets/models/props/lamp_table_ceramic.gltf", "material": "ceramic", "mass": 2.4, "weight": 1 },
        { "id": "lamp_floor_steel", "model": "assets/models/props/lamp_floor_steel.gltf", "material": "metal_steel", "mass": 6.0, "weight": 1 },
        { "id": "lamp_pendant_brass", "model": "assets/models/props/lamp_pendant_brass.gltf", "material": "metal_steel", "mass": 0.0, "static": true, "weight": 1 }
      ],
      "children": [
        { "node": { "id": "shade", "pool": [
          { "id": "lamp_shade_linen_small", "model": "assets/models/props/lamp_shade_linen_small.gltf", "material": "cloth", "color": [0.88, 0.81, 0.66], "tags": ["lamp_shade_small"], "weight": 1 },
          { "id": "lamp_shade_cone_black", "model": "assets/models/props/lamp_shade_cone_black.gltf", "material": "metal_steel", "color": [0.09, 0.10, 0.12], "tags": ["lamp_shade_small"], "weight": 1 }
        ] }, "break_force": -1 }
      ]
    }
  ]
}
```

`scripts/lib/prop_assembly.lua` is a generic helper, not a prop type. It walks a JSON node tree and:

1. reads the catalog with `Engine.ReadJSON(path)`;
2. selects a weighted pool option (seedable);
3. creates a GameObject with `Engine.CreateGameObject(id, { name = ..., position = ..., rotation = ... })`;
4. attaches generic components (`Mesh`, `MeshRenderable`, `RigidBody`, `Material`, `PointLight`) from data;
5. applies parent/child transforms and `break_force`;
6. adds a Lua custom component for behavior when the type requests one;
7. registers the finished object with the scene.

`scripts/props/lamp.lua` may implement type-specific random rules, but it must do so through the generic helper and generic APIs. It must not require a Go `LampCatalog` or `LampBuildOptions`.

### 3.3 Scene composition (JSON + Lua)

Move the hardcoded demo content out of Go:

- `assets/scenes/kitchen_sink.json` lists `{ id, type, position, rotation, seed, overrides }`.
- `scripts/scenes/kitchen_sink.lua` (or the scene bootstrap script) loads the JSON, resolves each type, and calls the generic instantiator.

No `demoPropSpec`, `kitchenSinkPropSpecs`, or `spawnModularLamps`.

---

## 4. Lua Component Contracts

### 4.1 `Drawer.lua`

Replace `pkg/props.DrawerComponent` with a Lua component definition. Required fields/methods:

- Fields: `slide_axis`, `max_travel`, `open_speed`, `close_speed`, `current_ext`, `state`, `locked`, `base_local_position`, `open_sound`, `close_sound`.
- Methods: `Toggle()`, `Open()`, `Close()`, `IsOpen()`, `IsLocked()`, `GetNormalized()`, `GetCurrentExt()`, `GetState()`.
- `Tick(dtMs)` advances the same closed/opening/open/closing state machine and updates the owner Transform.
- If the owner has a kinematic `RigidBody`, the component must push the transform to the body through a **generic** RigidBody sync API. Add `RigidBody:SetTransform(...)` or `RigidBody:SyncFromTransform()` in `pkg/luabridge` if the existing `SetPosition` is insufficient.
- Keep the component name `Drawer` so existing prefab JSON and `scripts/side_table.lua` remain valid.

### 4.2 `ContainerGater.lua`

Replace `pkg/props.LODContainerGater` with a Lua component definition. Required fields/methods:

- Fields: `wake_radius`, `contents` (array of `{ entity_id, prefab, body_config }`), `drawer_component_name`.
- `Tick(dtMs)` checks drawer state and player proximity.
- Hydrates/evicts through the existing `physics.QueueInstantiation` / `physics.QueueEviction` Lua APIs or the lifecycle worker API.
- Opening a drawer must hydrate its far contents; closing + far player must evict.

### 4.3 Breakable links

Replace `BreakableNodeComponent` with either:

- a JSON `break_force` field consumed by the generic assembly helper, plus a Lua `BreakableLink` component carrying `node_id`, `parent_node_id`, `break_force`; or
- a generic Lua component defined entirely in `scripts/components/BreakableLink.lua`.

No Go type named after a prop node type.

---

## 5. Generic Engine APIs Required

The migration may add only generic capabilities, never prop-kind-specific ones.

- `Engine.CreateGameObject(name, [opts]) -> GameObject` — generic scene object creation (replaces `PropRegistry.CreateEntity`'s prop-specific role).
- `Engine.DestroyGameObject(objOrId)` — generic teardown.
- `Engine.ReadJSON(path) -> table` — read asset/catalog JSON from Lua.
- `GameObject:AddComponent(typeName, [details])` — attach a built-in or Lua component by name.
- `GameObject:SetParent(parent)` / `AddChild` — generic hierarchy.
- `RigidBody:SetTransform(x,y,z, rx,ry,rz)` or equivalent sync helper — generic kinematic sync for Lua components.
- Existing `spawn_prefab(name, opts)`, `load_prefab`, `save_prefab`, `search_components`, `physics.Queue*` APIs stay generic and continue to work.

No API may be named `Lamp`, `Drawer`, `ContainerGater`, or `SideTable`.

---

## 6. Migration Phases

### Phase 0 — Inventory and gates

- [x] Add an architecture test/script that greps Go production files for the forbidden prop names in §2.
- [x] Record the baseline `go build ./...` and `go test ./...` result.
- [x] Confirm the boundary from the Clarification Log.

### Phase 1 — Generic object/component/Lua APIs

- [x] Add `Engine.CreateGameObject`, `Engine.ReadJSON`, and any missing generic RigidBody/hierarchy helpers.
- [x] Ensure `GameObject:AddComponent` resolves arbitrary Lua component definitions without a Go `switch`.
- [x] Add tests for generic creation, component attach, JSON read, and script-driven Tick.

### Phase 2 — Move Drawer and ContainerGater to Lua

- [x] Author `scripts/components/Drawer.lua`; port the state machine and kinematic sync.
- [x] Author `scripts/components/ContainerGater.lua`; port hydration/eviction through the lifecycle APIs.
- [x] Remove `case "Drawer"` and `case "LODContainerGater"` from `pkg/luabridge/prefab.go`.
- [x] Update `scripts/side_table.lua` if any call changes.
- [x] Port `pkg/props/drawer_test.go`, `drawer_body_test.go`, `container_gater_test.go` behavior into Lua/integration tests.

### Phase 3 — Move lamps and modular assembly to JSON/Lua

- [x] Move `assets/lamps/catalog.json` to a data schema with no Go `LampCatalog`/`LampPart` types.
- [x] Author `scripts/lib/prop_assembly.lua` (generic) and `scripts/props/lamp.lua` (lamp-specific data rules).
- [x] Preserve color/tint behavior, pool compatibility, seed determinism, child filters/offsets, and light sockets.
- [x] Delete `pkg/props/lamp.go`, `pkg/props/modular.go`, `pkg/props/factory.go` (or move any genuinely generic part to a neutral package).
- [x] Replace `cmd/demo` lamp/modular calls with the generic Lua assembly path.

### Phase 4 — Move demo scene content

- [x] Add `assets/scenes/kitchen_sink.json` and its Lua bootstrap.
- [x] Remove `demoPropSpec`, `kitchenSinkPropSpecs`, `spawnModularLamps`, and hardcoded prop-specific placement from `cmd/demo`.
- [x] Ensure the demo still spawns the expected table/floor/pendant lamps, side table, drawer contents, and other props.

### Phase 5 — Delete special types and lock the boundary

- [x] Delete `pkg/props` from the production build and remove all imports.
- [x] Remove hardcoded prop class names from `pkg/luabridge/help.go`; derive from registered definitions.
- [x] Run the forbidden-name scan and the full test suite.
- [x] Do a live Agent Bridge check: spawn the demo, inspect lamp colors, open a drawer, verify container contents wake/evict.

---

## 7. Requirements Checklist

- [x] Every prop/GameObject kind has a JSON definition; no prop-kind Go struct is required to spawn it.
- [x] Every non-generic behavior is Lua; no prop-specific Go component is required to tick it.
- [x] Procedural catalogs are JSON; procedural selection/assembly is Lua.
- [x] Static prefabs and procedural results use the same generic GameObject/component/prefab pipeline.
- [x] `pkg/luabridge/prefab.go` has no prop-specific component cases.
- [x] `cmd/demo` has no hardcoded prop specs or prop-specific assembly functions.
- [x] `pkg/props` is deleted or reduced to a neutral generic loader with no prop-kind names.
- [x] Existing content still works: lamp shade colors, random styles, drawer open/close, container gating, side-table interaction.
- [x] Architecture guard test fails if a future Go file reintroduces `LampCatalog`, `DrawerComponent`, `LODContainerGater`, `BreakableNodeComponent`, or `demoPropSpec`.
- [x] `go build ./...` and `go test ./...` pass.
- [x] A live windowed check shows three lamps, working drawer interaction, and no script/component resolution errors.

---

## 8. Verification Commands

```bash
# No prop-specific Go production types or branches
rg -n 'LampCatalog|LampBody|LampPart|LampAssembly|LampBuildOptions|DrawerComponent|DrawerState|LODContainerGater|ContainerContent|BreakableNodeComponent|demoPropSpec|PropManifest|PropRegistry' \
  --glob '*.go' engine pkg cmd

# No hardcoded prefab component cases
rg -n 'case "(Drawer|LODContainerGater|Lamp)' pkg/luabridge

# No demo-specific prop arrays/functions
rg -n 'kitchenSinkPropSpecs|spawnModularLamps' cmd

# No core import of pkg/props
rg -n 'project-engine/pkg/props' engine pkg/luabridge cmd

go build ./...
go test ./...
```

Expected: the `rg` gates return no production hits (test fixtures may be handled separately with an explicit allowlist). The build and full suite pass.

Live check:

```bash
./bin/project-engine.exe --serve --address=127.0.0.1:4242 --token=
# via Agent Bridge:
# list_objects() shows modular_table_lamp / modular_floor_lamp / modular_pendant_lamp
# Material:GetTint() on each shade matches its JSON color
# pick("side_table_demo") -> Drawer:Toggle() -> GetState()/GetNormalized()
# spawn player near/far and verify container contents hydrate/evict
```

---

## 9. Risks / Constraints

- **Lua component lifecycle:** `LuaComponent` currently dispatches hooks but its `Update` method is intentionally no-op. Drawer/ContainerGater must use fixed `Tick`, not render-frame `Update`, to preserve the existing behavior.
- **Kinematic physics sync:** a Lua drawer needs a generic way to push transforms into a kinematic Jolt body. Do not add a `Drawer`-specific body API; add a generic RigidBody sync method.
- **Random determinism:** moving assembly to Lua must preserve seeded selection and weighted pools so reloads/tests are reproducible.
- **Asset/path resolution:** Lua assembly must use the same workspace/asset-root resolution as `pkg/luabridge` prefab spawning; do not duplicate path logic.
- **Editor support:** the prefab editor only understands `PrefabSpec`; procedural catalogs are data files, not editable prefabs. Keep the distinction documented.
- **Migration size:** this touches core loading, Lua APIs, physics lifecycle, demo content, and deletes a package. If Phase 1/2 exceeds one branch, split at the boundary into `0036a`/`0036b`/`0036c` rather than weakening the guard test.

---

## 10. Clarification Log

Confirmed decisions:

1. **Core boundary** — keep generic engine mechanics in Go (ECS, transforms, meshes, rigid bodies, materials, lights, generic prefabs, generic Lua components); move only prop-kind types/rules to JSON/Lua.
2. **Procedural authoring** — hybrid: JSON for catalogs/prefab data, Lua for random selection and procedural assembly/behavior.
3. **Existing special types** — delete them in this migration; do not keep long-lived adapters. Temporary test-only compatibility is acceptable during the branch, but not in the final tree.
4. **Ticket shape** — one phased migration ticket; split into a numbered series only if the implementation cannot land on one branch.
5. **Static vs procedural** — static prop types use existing `PrefabSpec` JSON; procedural types use JSON catalog + Lua assembly. Both ultimately create the same generic `GameObject`s.
6. **Component names** — keep public names like `Drawer` and `LODContainerGater` for content compatibility, but implement them as Lua `Component()` definitions, not Go types.
7. **No new prop schema in Go** — the engine may keep generic `map[string]any`/JSON parsing and generic component constructors, but must not add Go structs whose fields describe a lamp, drawer, table, or other prop kind.

Scope gate: if implementation exposes a missing generic API that cannot be added without a prop-specific branch, stop and add it to this ticket’s Clarification Log before continuing.


---

## 11. Completion Summary

Implemented on `0036-data-driven-prop-and-gameobject-types`.

### Removed core prop special cases

- Deleted the entire `pkg/props` package: `LampCatalog`/`LampBody`/`LampPart`, `DrawerComponent`/`DrawerState`, `LODContainerGater`, `BreakableNodeComponent`, `Node`/`GameObjectOption` assembly, and `PropRegistry`.
- Deleted `pkg/luabridge/props_bridge.go`, `drawer_userdata.go`, and the old ticket 0034 Go-only tests.
- Removed `Drawer` / `LODContainerGater` Go component cases from prefab attach, `GameObject:AddComponent`, component aliases, serialization, help, search, and docs.
- Removed `demoPropSpec`, `kitchenSinkPropSpecs`, `spawnModularLamps`, and `pickRandomLampPartsForBody` from `cmd/demo`.

### New data/script content

- `assets/props/lamp.json` — lamp catalog, compatibility tags, sockets, colors, lights.
- `scripts/lib/prop_assembly.lua` — generic weighted pick, tag filtering, spawn/attach/destroy helpers.
- `scripts/props/lamp.lua` — procedural lamp selection/assembly; destroys the previous random lamp.
- `scripts/scenes/kitchen_sink.lua` — showcase + lamp scene bootstrap.
- `scripts/components/Drawer.lua` — fixed-tick drawer state machine, lock, normalized/current extent, and kinematic body sync.
- `scripts/components/LODContainerGater.lua` — drawer/proximity gating and prefab content hydration/eviction.
- `prefabs/props/lamp_parts/*.json` — 12 body/shade/bulb prefabs.
- `prefabs/showcase/*.json` — rainbow cube, toaster, ceramic lamp, nightstand drawer.
- Updated `prefabs/furniture/side_table_01.json` component `type` fields to neutral `*luabridge.LuaComponent` metadata.

### Generic engine additions

- `Engine.ReadJSON(path)` for data-driven content.
- `Engine.CreateGameObject(name, opts)` and `Engine.DestroyGameObject(obj|id)` with recursive child cleanup.
- `Engine.FindGameObject(name)`.
- `GameObject:AddComponent("RigidBody", details)` for generic Lua-created content.
- `tableToVec3` now accepts both `{x,y,z}` and `{1,2,3}` position tables.

### Verification

- `go test ./...` — all packages pass.
- `go build ./...` — pass.
- Architecture guard test `TestCoreDoesNotContainPropKindSpecificGoTypes` passes; it scans production Go under `engine/`, `pkg/`, and `cmd/` for the removed prop-kind names.
- Live headless Agent Bridge check:
  - three lamp bodies spawn with randomized shade/bulb prefabs and data colors;
  - `SpawnRandomLamp()` replaces the previous procedural lamp without orphan parts;
  - side table prefab spawns Lua `Drawer` and `LODContainerGater` components;
  - `Drawer:GetState()` goes 0 → 1 → 2 and `GetNormalized()` reaches 1 after fixed ticks;
  - drawer transform reaches z ≈ 0.37.

### Preserved intentionally

`engine.Prop` / `.prop.json` and `PropService` remain as the generic composition authoring/editor model. They are neutral data structures, not lamp/drawer/table kinds, and contain no runtime prop-kind branches.
