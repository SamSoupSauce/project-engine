-- Procedural lamp definition: JSON catalog + Lua assembly.
local PropAssembly = dofile(workspace_paths().scripts .. "/lib/prop_assembly.lua")

local Lamp = {}
local CATALOG_PATH = "assets/props/lamp.json"
local PREFAB_BASE = "props/lamp_parts/"
local catalog = nil
local random_lamp = nil
local ceiling_anchors = {}

local function load_catalog()
    if catalog == nil then
        catalog = Engine.ReadJSON(CATALOG_PATH)
    end
    return catalog
end

local function find_by_id(list, id)
    for _, item in ipairs(list or {}) do
        if item.id == id then return item end
    end
    return nil
end

local function pick_part(list, accepted_tags)
    local pool = PropAssembly.compatible(list, accepted_tags)
    if #pool == 0 then return nil end
    return PropAssembly.weighted_pick(pool)
end

local function ensure_lamp_break()
    if LampBreak ~= nil then return LampBreak end
    local path = workspace_paths().scripts .. "/components/LampBreak.lua"
    local ok = pcall(dofile, path)
    if ok and LampBreak ~= nil then return LampBreak end
    return nil
end

local function ensure_lamp_interact()
    if LampInteract ~= nil then return LampInteract end
    local path = workspace_paths().scripts .. "/components/LampInteract.lua"
    local ok = pcall(dofile, path)
    if ok and LampInteract ~= nil then return LampInteract end
    return nil
end

local function attach_ceiling_swing(root)
    if root == nil then return nil end
    local p = root:GetWorldTransform().position
    local anchor = Engine.CreateGameObject("Lamp Ceiling Anchor", {
        id = tostring(root.id or "lamp") .. "_ceiling_anchor",
        position = { p.x, p.y, p.z },
    })
    if anchor == nil then return nil end
    anchor:AddComponent("RigidBody", {
        body_type = 0,
        mass = 0,
        half_extents = { 0.04, 0.04, 0.04 },
        friction = 0.0,
        restitution = 0.0,
    })
    local joint = root:AddComponent("Constraint", {
        kind = "hinge",
        axis = { 1, 0, 0 },
        anchor = { x = p.x, y = p.y, z = p.z },
        min_limit = -1.25,
        max_limit = 1.25,
        friction = 0.02,
        break_force = 0,
        break_torque = 0,
    })
    if joint == nil then
        Engine.DestroyGameObject(anchor)
        return nil
    end
    local ok, err = joint:Attach(anchor)
    if ok ~= true then
        print("[Lamp] hinge attach failed: " .. tostring(err))
        Engine.DestroyGameObject(anchor)
        return nil
    end
    ceiling_anchors[tostring(root.id or "")] = anchor
    return joint, anchor
end

local function attach_part(root, part, socket)
    if part == nil then return nil end
    local obj = PropAssembly.spawn(PREFAB_BASE .. part.id)
    if obj == nil then return nil end
    PropAssembly.attach(root, obj, socket or { 0, 0, 0 })
    if part.color ~= nil then
        local mat = obj:GetComponent("Material")
        if mat ~= nil then
            mat:SetTint(part.color[1], part.color[2], part.color[3])
        end
    end
    return obj
end

function Lamp.spawn(opts)
    opts = opts or {}
    local cat = load_catalog()
    local bodies = cat.bodies or {}
    local body = nil
    if opts.body ~= nil then
        body = find_by_id(bodies, opts.body)
    end
    if body == nil then
        body = PropAssembly.weighted_pick(bodies)
    end
    if body == nil then return nil end

    local root = PropAssembly.spawn(PREFAB_BASE .. body.id, {
        position = opts.position or { 0, 0, 0 },
        id = opts.id,
    })
    if root == nil then return nil end

    local shade = opts.shade ~= nil and find_by_id(cat.shades or {}, opts.shade) or nil
    if shade == nil then
        shade = pick_part(cat.shades or {}, body.accepted_shade_tags)
    end
    local bulb = opts.bulb ~= nil and find_by_id(cat.bulbs or {}, opts.bulb) or nil
    if bulb == nil then
        bulb = pick_part(cat.bulbs or {}, body.accepted_bulb_tags)
    end
    local shade_obj = attach_part(root, shade, body.shade_socket)
    local bulb_obj = attach_part(root, bulb, body.bulb_socket)
    if shade_obj ~= nil and bulb_obj ~= nil then
        -- The shade owns the visible halo; a hard-edged bulb mesh inside it
        -- reads as an icon rather than a real incandescent source.
        local bulb_renderable = bulb_obj:GetComponent("MeshRenderable")
        if bulb_renderable ~= nil then
            bulb_renderable:SetVisible(false)
        end
    end
    local break_def = ensure_lamp_break()
    if break_def ~= nil then
        root:AddComponent(break_def, {
            break_force = tonumber(cat.shade_break_force) or 4.0,
            shade_prefab = shade ~= nil and (PREFAB_BASE .. shade.id) or "",
            bulb_prefab = bulb ~= nil and (PREFAB_BASE .. bulb.id) or "",
            shade_id = shade ~= nil and shade.id or "",
            bulb_id = bulb ~= nil and bulb.id or "",
        })
    end
    local ic = root:GetComponent("InteractiveComponent")
    if ic == nil then
        ic = root:AddComponent("InteractiveComponent", body.display_name or body.id or "Lamp", false)
    end
    local interact_def = ensure_lamp_interact()
    if interact_def ~= nil then
        root:AddComponent(interact_def, {})
    end
    if body.mount == "ceiling" then
        attach_ceiling_swing(root)
    end
    _ = shade_obj
    _ = bulb_obj
    return root
end

function Lamp.spawn_defaults()
    -- Explicit styles keep the showcase lamps visually distinct instead of
    -- letting weighted random picks collapse onto the same shade silhouette.
    return {
        Lamp.spawn({
            body = "lamp_table_ceramic", position = { -3.35, 0.55, 0.5 },
            shade = "lamp_shade_globe_frosted", bulb = "lamp_bulb_e26_warm",
        }),
        Lamp.spawn({
            body = "lamp_floor_steel", position = { 3.45, 0.0, 0.5 },
            shade = "lamp_shade_drum_cream", bulb = "lamp_bulb_e27_globe",
        }),
        Lamp.spawn({
            body = "lamp_pendant_brass", position = { 0.2, 2.45, -1.8 },
            shade = "lamp_shade_cone_black", bulb = "lamp_bulb_e26_clear",
        }),
    }
end

function Lamp.spawn_random(previous)
    local cat = load_catalog()
    local body = nil
    for _, candidate in ipairs(cat.bodies or {}) do
        if candidate.mount == "ceiling" then
            body = candidate
            break
        end
    end
    if body == nil then return nil end
    local sockets = cat.ceiling_sockets or { { -1.8, 2.45, 0.8 }, { 1.6, 2.45, 0.8 } }
    local socket = sockets[math.random(#sockets)]
    return Lamp.spawn({ body = body.id, position = socket })
end

function SpawnLamps()
    math.randomseed(os.time())
    return Lamp.spawn_defaults()
end

function SpawnRandomLamp()
    if random_lamp ~= nil then
        local old_id = tostring(random_lamp.id or "")
        local old_anchor = ceiling_anchors[old_id]
        if old_anchor ~= nil then
            Engine.DestroyGameObject(old_anchor)
            ceiling_anchors[old_id] = nil
        end
        Engine.DestroyGameObject(random_lamp)
        random_lamp = nil
    end
    random_lamp = Lamp.spawn_random(random_lamp)
    return random_lamp
end

return Lamp
