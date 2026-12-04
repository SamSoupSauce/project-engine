# Ticket 0042: Explicit InteractableProxy Component and Targeted Hook Forwarding

## Status: Complete
**Branch:** `0042-interactable-proxy-forwarding`  
**Depends On:** `0035-lua-fps-controller.complete.md`, `0036-compound-props.complete.md`

---

## 1. Objective
Introduce an explicit `InteractableProxy` component to forward raycast focus, activation hooks, and wireframe highlights from child/sub-objects up to a target governing `GameObject` (the host `Interactable`). This allows compound props (e.g., standing floor lamps, multi-part machinery, side tables) to be interacted with via any designated child collider while preserving exact target metadata.

---

## 2. Technical Specification

### 2.1 Component Definitions

#### `InteractableProxy` (`pkg/components/interactable_proxy.go`)
An explicit forwarding link attached to descendant `GameObject` nodes:
```go
type InteractableProxy struct {
    TargetEntityID uint64 // Instance ID of the governing GameObject
    HighlightOnFocus bool   // If true, this sub-object participates in wireframe highlighting
}

```

* **No Magic Upward Crawl:** The engine remains unopinionated. Props, builders, or Lua scripts explicitly attach `InteractableProxy` only to the sub-objects intended to route interaction.
* **Target Resolution:** Points directly to the target `GameObject`'s instance ID.

### 2.2 Raycast & Interaction Flow

```
[ Player Raycast ]
       │
       ▼
[ Hits Child Node (e.g., "shade") ]
       │
       ├── Has `Interactable`? ──────────────> Execute directly
       │
       └── Has `InteractableProxy`?
                 │
                 ├── Target = scene.GetEntity(proxy.TargetEntityID)
                 │
                 ├── Focus / Wireframe Pass:
                 │     - Trigger `OnRayFocusEnter` on Target's `Interactable`
                 │     - If proxy.HighlightOnFocus == true:
                 │         Set wireframe/outline on this sub-object
                 │
                 └── Action / Activation (`E` key / click):
                       - Forward `OnInteract(initiator, context)` to Target

```

### 2.3 Context Payload

When forwarding an interaction to the target `Interactable`, the context struct/table must include the exact identity of the child entity struck by the raycast:

```go
type InteractContext struct {
    InitiatorID   uint64    // Player/entity triggering the interact
    HitEntityID   uint64    // Instance ID of the exact sub-object struck
    HitEntityName string    // GameObject.Name (type/kind identifier of the struck sub-object)
    HitPoint      mgl32.Vec3
    HitNormal     mgl32.Vec3
}

```

* In Lua, this exposes `context.hit_entity_id` and `context.hit_entity_name` (e.g., `"lamp_shade"`, `"lamp_pole"`).
* The target entity's `OnInteract` script can inspect `context.hit_entity_name` if distinct behaviors are needed per part, or ignore it if the prop behaves as a uniform unit.

### 2.4 Wireframe Highlighting Mechanics

* When raycast focus enters an entity with an `InteractableProxy`:
1. Notify the host `Interactable` that it has gained focus.
2. Inspect all sibling/descendant proxies registered to that same `TargetEntityID`: for every node where `HighlightOnFocus == true`, activate the highlight/wireframe pass on its mesh renderer.


* When raycast leaves the compound bounds, clear the highlight on all associated proxies.

---

## 3. Implementation Steps

1. **`pkg/components/interactable_proxy.go`:**
* Define `InteractableProxy` struct, registration with component registry, and Lua binding methods (`SetTarget`, `SetHighlight`).


2. **`pkg/interaction/raycast.go` (or player interaction query system):**
* Update hit evaluation to check for `InteractableProxy` if direct `Interactable` is absent.
* Resolve target entity and construct `InteractContext` populated with `HitEntityID` and `HitEntityName` (`hitObj.Name`).


3. **`pkg/render/highlight.go`:**
* Wire `HighlightOnFocus` evaluation to toggle outline/wireframe states on participating sub-meshes.


4. **Lua API Bindings (`pkg/scripting/lua_interact.go`):**
* Bind `InteractContext` table conversion for Lua callbacks (`OnInteract(self, initiator, context)`).



---

## 4. Verification & Acceptance Criteria

* **Go Unit Tests:**
* `TestInteractableProxy_Resolution`: Verify that querying an entity with `InteractableProxy` correctly resolves to the host entity's `Interactable`.
* `TestInteractableProxy_ContextPayload`: Ensure `HitEntityName` matches the child's `GameObject.Name` and `HitEntityID` matches its instance ID.
* `TestInteractableProxy_HighlightFilter`: Verify that sub-objects with `HighlightOnFocus = true` receive highlight state on focus, while sub-objects with `HighlightOnFocus = false` (under the same host) remain unhighlighted.


* **Build & Test Suite:**
```bash
go test ./pkg/... -count=1
go build ./cmd/demo

```


* **Git Artifact:**
* Branch: `0042-interactable-proxy-forwarding`
* Complete when pushed and renamed to `tickets/0042-interactable-proxy-forwarding.complete.md`.



---

## 5. Completion Summary

* Added stable numeric scene identity via `engine.EntityID`, `GameObject.InstanceID`/`EntityID()`, and `BaseScene.FindByEntityID`/`GetEntity`.
* Added `spatial.InteractableProxy` (also aliased from `pkg/components`) with `TargetEntityID`, `TargetID`, optional direct `Target`, and `HighlightOnFocus`; `SetTarget` accepts a GameObject or numeric/string ID.
* Added explicit proxy-first resolution through `spatial.ResolveInteractiveHit` with **no implicit parent-chain crawl**. An entity must own an enabled `InteractiveComponent` or an explicit `InteractableProxy` to resolve. `ResolveInteractiveHitTargets` keeps its three-value signature.
* Added `spatial.InteractContext` and controller `HoveredProxy`/`HoverContext` propagation, including the exact hit child ID/name and ray point/normal.
* Added proxy-filtered highlighting: every sibling/descendant proxy pointing at the same host is considered, but only owners with `HighlightOnFocus == true` are outlined.
* Added Lua support: `InteractableProxy` component class and userdata (`SetTarget`, `SetTargetEntityID`, `SetTargetID`, `GetTarget`, `SetHighlight`, property access), prefab/serialization/search/help registration, and a `context` table appended to `Interact` hooks. Existing `(target, actor)` hooks remain backward compatible.
* Added explicit `OnInteractProxy(self, target, actor, context)` child hooks (Lua components and global fallback). A truthy return consumes the interaction; false/nil falls through to the host `Interact`/named hook.
* Updated compound content: `LampInteract` attaches proxies to lamp renderable/rigidbody descendants; side-table drawers, cabinet door, and breakable panel carry proxies targeting their host; prefab `target_id` also resolves by host name for static prefab instances.
* Added tests `TestInteractableProxy_Resolution`, `TestInteractableProxy_ContextPayload`, `TestInteractableProxy_HighlightFilter`, strict no-crawl coverage, controller focus/context coverage, Lua proxy-context forwarding coverage, prefab drawer proxy resolution, and `TestLuaOnInteractProxyInterceptsAndFallsThrough`.

Verification:
* `go test ./... -count=1` — pass (13 packages).
* `go test ./pkg/... -count=1` — pass.
* `go build ./cmd/demo` — pass.

## Clarification Questions / Defaults

These points are underspecified against the current tree; implementation uses the defaults below unless a design decision arrives.

1. **Numeric ID.** The current scene graph exposes `GameObject.ID` as a string and has no numeric instance ID. Default: add `engine.EntityID(name)` and `GameObject.EntityID()` as stable FNV-1a IDs, add `BaseScene.FindByEntityID`, and keep `InteractableProxy.TargetEntityID` numeric while also supporting an explicit `Target` pointer and `TargetID` string fallback.
2. **Package path.** The ticket names `pkg/components`, but the existing generic interaction component lives in `engine/spatial` and the repo has no `pkg/components`. Default: implement the proxy in `engine/spatial/interactable_proxy.go` to avoid an import cycle and keep it generic.
3. **Lua callback shape.** Existing Lua `Interact` hooks are `(self, target, actor)`. Default: preserve that contract and append the context table as a fourth argument (`self, target, actor, context`), rather than replacing it with `OnInteract(self, initiator, context)`.
4. **Legacy parent lookup.** Original implementation retained upward lookup for compatibility. Refinement: removed completely; current compound content now attaches explicit proxies (lamp parts, side-table drawers, cabinet door, breakable panel).
5. **Highlight ownership.** Default: for a proxy hit, only proxy owners with `HighlightOnFocus = true` receive the outline; the host's `HighlightWholeTree` applies to direct host hits, not to proxy-filtered hits.
6. **Hit name.** Default: `HitEntityName` is the exact hit child's `GameObject.Name`, and `HitEntityID` is its stable `EntityID()` hash.

7. **Proxy interception hook.** Default: `OnInteractProxy(self, target, actor, context)` receives the host target GameObject, actor, and the same context table; truthy return consumes, false/nil forwards. This was added after the initial completion to satisfy the explicit proxy decoupling refinement.
