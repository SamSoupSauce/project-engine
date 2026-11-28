Here is the ticket ready for Hermes, rolling dynamic lighting and physical/crafting materials into your ECS pipeline.

```markdown
# Ticket 0032: Dynamic Lighting System and Unified Material Definition Pipeline

**Status: COMPLETE (target v0.1.3).** Implemented 16 point + 8 spot light forward Blinn-Phong pass, mesh normals, seven-material catalog (`wood`, `metal_steel`, `plastic_rigid`, `rock_granite`, `glass`, `cloth`, `ceramic`), auto-mass, Lua APIs, prefab serialization, and kitchen-sink point/spot lighting. Verified with `go test ./...` (all green) and a windowed demo frame at `C:\Users\samue\AppData\Local\hermes\cache\images\computer_use_efaca1c49cc2438ab140d04afe209709.png`.

## Summary
Implement dynamic real-time lighting components (`PointLightComponent`, `SpotLightComponent`) along with a data-driven `MaterialType` system. Materials define not only visual rendering properties (roughness, metallic, tint), but also intrinsic physical behavior (mass density, friction, restitution) and gameplay tags (burnability/fuel, crafting tags, acoustic impact signatures) for all `GameObject` instances and procedural props.

---

## 1. Dynamic Lighting System

### Components & Engine Types (`pkg/components/lighting.go`)
- **`PointLightComponent`**:
  - `Color`: `[3]float32` (RGB normalized, e.g., `[1.0, 0.85, 0.6]`)
  - `Intensity`: `float32` (lumens/candela or engine radiance units)
  - `Range`: `float32` (attenuation radius in meters)
  - `CastShadows`: `bool`
- **`SpotLightComponent`**:
  - Inherits point light fields (`Color`, `Intensity`, `Range`, `CastShadows`)
  - `InnerConeAngle`: `float32` (radians/degrees)
  - `OuterConeAngle`: `float32` (radians/degrees)
  - `Direction`: `[3]float32` (local forward offset, transformed by `Transform`)

### Renderer Pipeline Integration
- Integrate lights into the active forward/clustered scene pass via UBO/SSBO buffers.
- Support runtime toggling via Lua (`light:SetEnabled(bool)`, `light:SetColor(r, g, b)`, `light:SetIntensity(val)`).
- Ensure light sources can be attached as child `GameObject` nodes to sockets (e.g., bulbs in lamps, flashlights mounted on weapons, ceiling fixtures).

---

## 2. Unified Material System

A Material is a foundational data-driven catalog entry (`materials/*.json`) referenced by `MaterialComponent` or directly on `ModelRenderer`/`JoltCollider`. It bundles three distinct operational domains:

1. **Visual / Shader Properties:** Base tint, roughness, metallic factor, normal map bias.
2. **Physics / Jolt Properties:** Density ($kg/m^3$ for automatic mass calculation based on collider volume), friction coefficient, restitution (bounciness).
3. **Gameplay & Crafting Properties:** Flammability/fuel value, hardness/penetration resistance, acoustic impact sound tag, and crafting tags.

### Material Catalog Schema (`assets/materials/catalog.json`)
```json
{
  "materials": [
    {
      "id": "mat_wood_pine",
      "display_name": "Pine Wood",
      "visual": {
        "shading_model": "pbr_rough",
        "roughness": 0.85,
        "metallic": 0.0,
        "tint": [0.76, 0.60, 0.42]
      },
      "physics": {
        "density": 500.0,
        "friction": 0.6,
        "restitution": 0.15,
        "penetration_resistance": 20
      },
      "gameplay": {
        "fuel_value": 120.0,
        "ignition_temp_c": 300,
        "crafting_tags": ["wood", "plank", "combustible"],
        "impact_sound_tag": "sfx_impact_wood"
      }
    },
    {
      "id": "mat_metal_steel",
      "display_name": "Structural Steel",
      "visual": {
        "shading_model": "pbr_metallic",
        "roughness": 0.35,
        "metallic": 0.95,
        "tint": [0.8, 0.82, 0.85]
      },
      "physics": {
        "density": 7850.0,
        "friction": 0.4,
        "restitution": 0.05,
        "penetration_resistance": 150
      },
      "gameplay": {
        "fuel_value": 0.0,
        "ignition_temp_c": 0,
        "crafting_tags": ["metal", "hard_tool_source", "reinforcement"],
        "impact_sound_tag": "sfx_impact_metal"
      }
    },
    {
      "id": "mat_plastic_rigid",
      "display_name": "Hard Plastic",
      "visual": {
        "shading_model": "pbr_smooth",
        "roughness": 0.4,
        "metallic": 0.05,
        "tint": [0.9, 0.9, 0.9]
      },
      "physics": {
        "density": 1050.0,
        "friction": 0.35,
        "restitution": 0.3,
        "penetration_resistance": 10
      },
      "gameplay": {
        "fuel_value": 60.0,
        "ignition_temp_c": 250,
        "waterproof": true,
        "crafting_tags": ["plastic", "handle_material", "insulator"],
        "impact_sound_tag": "sfx_impact_plastic"
      }
    },
    {
      "id": "mat_rock_granite",
      "display_name": "Granite Rock",
      "visual": {
        "shading_model": "pbr_rough",
        "roughness": 0.95,
        "metallic": 0.0,
        "tint": [0.55, 0.55, 0.58]
      },
      "physics": {
        "density": 2700.0,
        "friction": 0.8,
        "restitution": 0.05,
        "penetration_resistance": 200
      },
      "gameplay": {
        "fuel_value": 0.0,
        "ignition_temp_c": 0,
        "crafting_tags": ["stone", "sharpening", "masonry", "blunt_weapon"],
        "impact_sound_tag": "sfx_impact_stone"
      }
    }
  ]
}

```

---

## 3. Integration & Lua API

### Go Implementation (`pkg/materials/`)

* **`Registry`**: Loads and caches all material JSON definitions at startup.
* **`MaterialComponent`**: Attaches to any `GameObject`. Exposes `MaterialID` and provides helper lookups:
* `GetDensity()`
* `GetFriction()`
* `HasCraftingTag(tag string) bool`
* `GetFuelValue() float32`


* **Jolt Mass Calculation**: When a `RigidBodyComponent` lacks an explicit manual mass override, auto-derive mass via `Volume * Material.Density`.

### Lua Bridge (`pkg/luabridge/materials.go`)

* Expose material queries to scripts:
* `mat = obj:GetMaterial()`
* `mat.name`, `mat.density`, `mat.fuel_value`
* `mat:has_tag("wood")`


* Expose dynamic lights:
* `light = obj:GetComponent("PointLight")`
* `light:SetIntensity(500)`
* `light:SetColor(1.0, 0.5, 0.2)`



---

## Acceptance Criteria

* [ ] `PointLightComponent` and `SpotLightComponent` serialize into prefabs and render with attenuation in the viewport.
* [ ] `assets/materials/catalog.json` loads without error, registering base materials (Wood, Metal, Plastic, Rock, Glass, Cloth).
* [ ] Attaching a `MaterialComponent` sets visual roughness/metallic values on the attached model/shader pass.
* [ ] Physics bodies derive realistic mass curves from collider volume $\times$ material density when mass is omitted.
* [ ] Lua scripts can query material crafting tags and fuel values for interaction loops (e.g., `Flammable` checking `material:has_tag("combustible")`).

```

```i
