# Ticket 0029: Prop Assembly Schema, Archetype Registry, and Deterministic Assembler

## Overview
This is phase 1 of the GameObject-first prop architecture described in the supplied ticket 0031 specification. Today there are two unrelated prop systems: `engine/prop.go` resolves a node/pool tree into `ResolvedLeaf{Model, Material}` values (no GameObjects), and `pkg/props/factory.go` spawns one flat GameObject from a Lua manifest. Neither can express a prop as an assembly of nested GameObjects with sockets, tags, transforms, and per-slot component overrides.

Phase 1 adds the declarative JSON schema, an archetype registry, a seeded assembler that instantiates a real `engine.GameObject` tree, and the `SocketMountComponent` that records socket state. It deliberately stops before Lua/CLI/GUI wiring (tickets 0030 and 0031).

## Current State (grounded in code)
- `engine/prop.go`: `Prop`, `Node`, `Pool`, `PoolOption`, `OptionPayload{Model, Material, SubPools}`, `ResolvedLeaf{NodeID, Model, Material}`, `Resolve`, `ValidateProp`, `FindNode`, `SetOption`, `SetSelection`, `CloneProp`, `Prop.Pinned`, `SavePropManifest` / `LoadPropManifest`. There is no transform, tag, override, or GameObject in this model.
- `pkg/props/factory.go`: `PropRegistry` loads `scripts/props/*.lua` manifests (`PropManifest{ID, ModelPath, Material, Table}`) and `SpawnProp` creates a single `GameObject` with `TransformComponent`, `MeshRendererComponent`, `RigidBodyComponent`, and `ConstraintComponent`. No child objects, sockets, or archetype pool.
- `engine/game_object.go`: `Children`, `AddChild`, `RemoveChild`, `GetWorldTransform`, `EnsureTransform`, `Dispatch*`. `engine/transform_component.go` stores local position/rotation/scale and composes world transforms through the parent chain (`TransformComponent.WorldTransform`).
- Real component names: `TransformComponent`, `MeshRendererComponent` (`MeshRendererComponent.LoadGLTF`, `SetMesh`, `SetMaterialOverride`), `Renderable`, `Renderable2D`, `RigidBodyComponent` (`SetMass`, `SetMaterial`, `SetShape` with `box` / `convex_hull` / `sphere` only), `ConstraintComponent`, `InteractiveComponent`, `FractureComponent`, `HazardComponent`. There is **no** `ModelRenderer`, `JoltCollider`, `LightEmitter`, or `SocketMount` type in the repo.
- `engine/scene.go:248`: `BaseScene.AddObject` registers a GameObject (scene may already be loaded).
- `pkg/luabridge/prefab.go` already serializes/spawns GameObject trees (`PrefabSpec`, `SaveGameObjectAsPrefab`, `instantiateSpecRecursive`) and can be reused in ticket 0030 for persistence.

## Functional Requirements

### 1. Declarative JSON schema (`pkg/props/archetype.go`)
- `PropArchetype` JSON:
  ```json
  {
    "id": "lamp_table_ceramic",
    "tags": ["lamp", "ceramic", "lootable"],
    "root": {
      "name": "Lamp",
      "components": {
        "Transform": {},
        "MeshRenderer": { "model": "models/props/lamp_base.glb", "material": "ceramic" },
        "RigidBody": { "mass": 2.5, "material": "ceramic", "shape": "box", "motion_type": "dynamic" },
        "Interactive": { "verbs": ["pickup", "toggle_power"] }
      },
      "sockets": [
        {
          "id": "socket_bulb",
          "offset": [0.0, 0.42, 0.0],
          "rotation": [0.0, 0.0, 0.0],
          "accepts_tags": ["lamp_screw_e26"],
          "optional": true,
          "empty_chance": 0.2,
          "child_pool": [
            { "archetype": "bulb_e26", "weight": 80, "overrides": { "RigidBody": { "mass": 0.1 } } }
          ]
        }
      ]
    }
  }
  ```
- Map the supplied spec's names to real code: `ModelRenderer` → `MeshRenderer`, `JoltCollider` → `RigidBody` (`shape` limited to box/sphere/convex_hull unless shape support is extended), `Interactive` → `InteractiveComponent`, `Destructible` → `FractureComponent`, `LightEmitter` has no engine component and must be either rejected with a clear error or added later.
- `ComponentSpec` is `map[string]map[string]any` so scalar, array, and nested values survive `json.RawMessage` round-trips and deep merging.
- Unknown component names fail validation (no silent typo).
- Socket transforms are local-space (position/rotation/scale) and become the child's `TransformComponent` values relative to the parent GameObject.

### 2. Archetype registry (`pkg/props/registry.go`)
- `ArchetypeRegistry` loads `archetypes/props/*.json` and `archetypes/items/*.json` (configurable roots), indexes by ID and tag, and returns validation errors for: duplicate IDs, missing `id`, unresolved `child_pool[].archetype`, non-positive weights, `empty_chance` outside `[0,1]`, duplicate socket IDs within a root, and archetype cycles.
- `List(filterTag string) []ArchetypeSummary`, `Get(id string)`, `Validate() error`.
- Loading is atomic: a bad file leaves the previous registry state untouched.

### 3. Deterministic assembler (`pkg/props/assembler.go`)
- `Assembler{Registry, Scene, World}` with `Assemble(archetypeID string, opts AssembleOptions) (*Assembly, error)` where `AssembleOptions{Seed int64, Position engine.Vector3, Name string, Overrides map[string]map[string]any}`.
- Uses a per-call `math/rand` seeded by `Seed`; traversal order is deterministic (sorted socket IDs, depth-first) so the same seed yields an identical tree.
- For each socket: skip when `optional` and the `empty_chance` roll hits; otherwise pick a `child_pool` entry by weight (deterministic weighted selection), recurse into that archetype, apply the socket's local transform to the child root, and deep-merge `overrides` over the child archetype's component spec.
- `Assembly{Root *engine.GameObject, ArchedID string, Seed int64, Objects []*engine.GameObject, Sockets map[string]*SocketState}`; every object (root, child, grandchild) is a distinct `engine.GameObject` added to the scene via `BaseScene.AddObject` (through an `AddObject(*GameObject)` interface so tests can use a fake scene).
- The root and each child receive the components declared by their archetype, in deterministic order; component construction reuses existing constructors (`components.NewTransformComponent`, `NewMeshRendererComponent`, `NewRigidBodyComponent`, `NewConstraintComponent`, `spatial.NewInteractiveComponent`, `FractureComponent`, etc.).
- `MeshRenderer` `model` is loaded with `LoadGLTF`; a missing model is an assembly error that destroys any objects created so far (no partial tree leaks).
- Deep-merge semantics: nested maps merge recursively; arrays/scalars replace; `null` removes an override. Document this in the package comment and test it.

### 4. Socket state (`pkg/props/socket_mount.go`)
- `SocketMountComponent` implements `engine.Component` and holds `[]SocketState{Spec SocketSpec, ChildID string, Child *engine.GameObject, Filled bool, Roll float64}`.
- `GetSocket(name)`, `Sockets()`, `AttachState`, and `SetChild` are the only mutation surface phase 1 needs; attach/detach behavior (hooks, physics mode changes) belongs to ticket 0030.
- The component is attached to the **parent** GameObject and exposes child IDs by socket name.

### 5. Tests
- Deterministic assembly: same archetype + seed produces the same object names, IDs, child set, and component values; different seeds vary optional sockets/pool choices.
- Overrides: a `child_pool` override changes `RigidBody.mass` and `MeshRenderer.material` on the child, not on siblings.
- Nested sockets: a lamp → bulb → shade chain creates three GameObject levels with correct local transforms and world transforms.
- Optional/empty: `empty_chance: 1.0` always skips; `0.0` always fills.
- Validation: cycles, bad weights, unknown component, duplicate socket IDs, unknown archetype reference.
- Cleanup: a failed assembly leaves the scene object count unchanged.
- `go test ./pkg/props` with `-race` passes.

## Verification & Acceptance Criteria
- [ ] `archetypes/props/example_prop.json` (or a test fixture) loads and validates.
- [ ] `Assemble("lamp_table_ceramic", {Seed: 42})` twice yields identical trees; a different seed changes at least one optional/pool result.
- [ ] Every part is a distinct `engine.GameObject` in the scene, not a mesh leaf.
- [ ] Socket local offsets/rotations produce the expected world transform on the child.
- [ ] Child component overrides apply without mutating the sibling/archetype defaults.
- [ ] Invalid archetypes are rejected with actionable errors; no partial objects remain.
- [ ] `go build ./...` and `go test ./pkg/props -race` pass.

## Dependencies
- Uses `engine.GameObject`, `TransformComponent`, `MeshRendererComponent`, `RigidBodyComponent`, `ConstraintComponent`, and spatial components.
- Does not depend on tickets 0030/0031; those consume this package.
- The supplied 0031 spec's `ModelRenderer`/`JoltCollider`/`LightEmitter` names are normalized in section 1; any new component (e.g. light emission) must be added deliberately rather than assumed.

---
### Clarification Log
- **Source:** supplied `tickets/0031.md` specification from the design assistant.
- **Scope decision:** split into 0029 (schema/registry/assembler), 0030 (runtime control and persistence), 0031 (GUI and legacy migration) so each ticket is independently testable.
