-- Kitchen-sink scene boot: every prop is instantiated at runtime through the
-- generic prefab/constraint APIs. There is no baked scene entity list here.
local lamp = dofile(workspace_paths().scripts .. "/props/lamp.lua")
local fps = dofile(workspace_paths().scripts .. "/controllers/fps.lua")
local corridor = dofile(workspace_paths().scripts .. "/lib/museum_corridor.lua")
local stick = dofile(workspace_paths().scripts .. "/player/stick_figure.lua")

local KitchenSink = {}
local desk_lamp = nil
local breakable = nil

-- The scene's prop registration table. The corridor length and tile count are
-- derived from #Props, not from a hard-coded room size.
local PROPS = {
    { id = "rainbow_cube",       prefab = "showcase/rainbow_cube",       position = { -1.8, 0.95, 0.2 } },
    { id = "kitchen_toaster",    prefab = "showcase/kitchen_toaster",    position = { -0.4, 0.55, 0.5 } },
    { id = "lamp_ceramic",       prefab = "showcase/lamp_ceramic",       position = { 0.9, 0.43, 0.5 } },
    { id = "nightstand_drawer",  prefab = "showcase/nightstand_drawer",  position = { 2.2, 0.55, 0.5 } },
    { id = "side_table_demo",    prefab = "furniture/side_table_01",     position = { 1.8, 0.0, -0.6 } },
    { id = "hinged_cabinet",     prefab = "furniture/cabinet_01",        position = { -2.4, 0.0, -0.2 } },
    { id = "breakable_assembly", prefab = "furniture/breakable_01",      position = { 2.5, 0.0, -0.8 } },
    { id = "desk_lamp",          prefab = "props/lamp_parts/lamp_table_ceramic", position = { 1.35, 0.0, 0.5 } },
    { id = "floor_lamp",         prefab = "props/lamp_parts/lamp_floor_steel",   position = { 3.45, 0.0, 0.5 } },
}
-- Resolve every registered prop into a uniform corridor bay. The table remains
-- the single source of count/layout; removing an entry shrinks the hall.
for i, prop in ipairs(PROPS) do
    local bay = corridor.prop_position(i)
    prop.position[1] = bay[1]
    prop.position[3] = bay[3]
end
KitchenSink.Props = PROPS
local function prop_position(id)
    for _, prop in ipairs(PROPS) do
        if prop.id == id then return prop.position end
    end
    return { 0, 0, 0 }
end
KitchenSink.corridorStart = corridor.start_position()
KitchenSink.corridorTileCount = function() return corridor.tile_count(#PROPS) end

local function child_by_id(root, id)
    if root == nil then return nil end
    for _, child in ipairs(root:GetChildren()) do
        if child.id == id or child.name == id then
            return child
        end
    end
    return nil
end

local function attach_interaction_proxy(child, root, highlight)
    if child == nil or root == nil then return end
    if child:GetComponent("InteractableProxy") ~= nil then return end
    local target_id = root.id or root.name
    if target_id == nil or target_id == "" then return end
    child:AddComponent("InteractableProxy", {
        target_id = target_id,
        highlight_on_focus = highlight ~= false,
    })
end

local function add_constraint(obj, parent, opts)
    if obj == nil or parent == nil then return nil end
    local constraint = obj:AddComponent("Constraint", opts)
    if constraint == nil then return nil end
    local ok, err = constraint:Attach(parent)
    if ok ~= true then
        print("[KitchenSink] constraint attach failed: " .. tostring(err))
        return nil
    end
    return constraint
end

local function spawn_side_table()
    local root = Engine.Instantiate("furniture/side_table_01", {
        id = "side_table_demo",
        position = prop_position("side_table_demo"),
    })
    local drawer = child_by_id(root, "Top Drawer")
    attach_interaction_proxy(drawer, root, true)
    attach_interaction_proxy(child_by_id(root, "Bottom Drawer"), root, true)
    add_constraint(drawer, root, {
        kind = "slider",
        axis = { 0, 0, 1 },
        min_limit = 0,
        max_limit = 0.35,
        friction = 0.2,
    })
    return root
end

local function spawn_cabinet()
    local root = Engine.Instantiate("furniture/cabinet_01", {
        id = "hinged_cabinet",
        position = prop_position("hinged_cabinet"),
    })
    local door = child_by_id(root, "Cabinet Door")
    if door ~= nil then
        attach_interaction_proxy(door, root, true)
        local wp = door:GetWorldTransform().position
        add_constraint(door, root, {
            kind = "hinge",
            axis = { 0, 1, 0 },
            anchor = { x = wp.x, y = wp.y + 0.76, z = wp.z },
            min_limit = -1.25,
            max_limit = 0.0,
            friction = 0.15,
            spring_frequency = 1.8,
            spring_damping = 0.35,
        })
    end
    return root
end

local function spawn_breakable()
    local root = Engine.Instantiate("furniture/breakable_01", {
        id = "breakable_assembly",
        position = prop_position("breakable_assembly"),
    })
    local panel = child_by_id(root, "Breakable Panel")
    attach_interaction_proxy(panel, root, true)
    breakable = add_constraint(panel, root, {
        kind = "slider",
        axis = { 0, 0, 1 },
        min_limit = -0.05,
        max_limit = 0.05,
        break_force = 8.0,
        break_torque = 2.0,
    })
    return root
end

local function spawn_desk_lamp()
    desk_lamp = lamp.spawn({
        body = "lamp_table_ceramic",
        id = "desk_lamp",
        position = prop_position("desk_lamp"),
        shade = "lamp_shade_linen_wide",
        bulb = "lamp_bulb_e26_warm",
    })
    -- Lamp.spawn attaches the shared LampInteract component (and its
    -- InteractiveComponent) for every body style, including this desk lamp.
    return desk_lamp
end

function KitchenSink.spawn_showcase()
    -- Explicit registration order; each registered prefab runs its real
    -- prefab/Lua lifecycle in the corridor bay assigned above.
    local roots = {}
    for _, prop in ipairs(PROPS) do
        if prop.prefab and prop.prefab:sub(1, 9) == "showcase/" then
            roots[#roots + 1] = Engine.Instantiate(prop.prefab, {
                id = prop.id,
                position = prop.position,
            })
        end
    end
    return roots
end

function SpawnShowcase()
    return KitchenSink.spawn_showcase()
end

function KitchenSink.spawn_lamps()
    return SpawnLamps()
end

function KitchenSink.spawn_random_lamp()
    return SpawnRandomLamp()
end

-- Full scene build from the scene's foundational state. This is the function
-- passed to Engine.Reload by tooling and tests.
function SpawnKitchenSink()
    -- The legacy TMX remains available for tile queries/debugging, but the
    -- visible/collidable room shell is the prop-count-derived corridor.
    local fixedRoom = Engine.FindGameObject("kitchen_sink_tiles")
    if fixedRoom ~= nil then fixedRoom:SetActive(false) end
    local corridorRoots = corridor.spawn(#PROPS)
    local sun = Engine.CreateGameObject("Museum Key Light", { id = "museum_sun", position = { 0, 4, 0 } })
    if sun ~= nil then
        sun:AddComponent("SunLight", {
            time_of_day = 9.0,
            time_scale = 0.05, -- 24h cycle in 8 real minutes
            intensity = 2.0,
            color = { 1.0, 0.94, 0.82 },
            dawn_color = { 1.0, 0.52, 0.28 },
        })
        corridorRoots[#corridorRoots + 1] = sun
    end
    local player = fps.SpawnFPPlayer({ id = "player", position = corridor.start_position(), yaw = 0, pitch = 0 })
    local roots = corridorRoots
    for _, root in ipairs(KitchenSink.spawn_showcase()) do
        roots[#roots + 1] = root
    end
    if player ~= nil then
        stick.attach(player)
    end
    roots[#roots + 1] = spawn_side_table()
    roots[#roots + 1] = spawn_cabinet()
    roots[#roots + 1] = spawn_breakable()
    roots[#roots + 1] = spawn_desk_lamp()
    local lampRoots = SpawnLamps()
    for _, root in ipairs(lampRoots or {}) do
        roots[#roots + 1] = root
    end
    return roots
end

-- Stable scene-boot entry point consumed by InitSceneScript.
function SpawnScene()
    return SpawnKitchenSink()
end

function ToggleDeskLamp()
    if desk_lamp == nil then return false end
    local changed = false
    for _, child in ipairs(desk_lamp:GetChildren()) do
        local light = child:GetComponent("PointLight")
        if light ~= nil then
            light:SetEnabled(not light:IsEnabled())
            changed = true
        end
    end
    return changed
end

function BreakBreakable()
    if breakable == nil then return false end
    return breakable:Break()
end

function OnHingedCabinetInteract(self)
    -- Doors keep their constraint; this hook exists so the prefab contract is
    -- observable from Lua and can be extended without Go changes.
    print("[KitchenSink] cabinet interaction: " .. tostring(self.id))
end

function ReloadKitchenSink()
    return Engine.Reload(SpawnKitchenSink)
end

_G.KitchenSink = KitchenSink
return KitchenSink
