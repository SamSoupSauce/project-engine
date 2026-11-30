if _G.StickFigure ~= nil then
    return _G.StickFigure
end

-- Procedural stick-figure presentation rig.
--
-- The visual rig is deliberately primitive: every limb is the same neutral
-- block prefab, scaled and tinted by this module. It has no Go-side character
-- type and only uses the same public prefab/component APIs as other props.
local StickFigure = {}
local figures = {}

local BLOCK = "museum/block"

local PARTS = {
    { id = "torso",       pos = { 0.00, 1.15, 0.00 }, scale = { 0.42, 0.68, 0.24 }, tint = { 0.22, 0.25, 0.30 } },
    { id = "head",        pos = { 0.00, 1.78, 0.00 }, scale = { 0.26, 0.26, 0.26 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "upper_arm_l", pos = { -0.38, 1.38, 0.00 }, scale = { 0.13, 0.42, 0.13 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "lower_arm_l", pos = { -0.38, 1.02, 0.00 }, scale = { 0.11, 0.38, 0.11 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "hand_l",      pos = { -0.38, 0.80, 0.00 }, scale = { 0.12, 0.12, 0.12 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "upper_arm_r", pos = { 0.38, 1.38, 0.00 }, scale = { 0.13, 0.42, 0.13 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "lower_arm_r", pos = { 0.38, 1.02, 0.00 }, scale = { 0.11, 0.38, 0.11 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "hand_r",      pos = { 0.38, 0.80, 0.00 }, scale = { 0.12, 0.12, 0.12 }, tint = { 0.86, 0.66, 0.50 } },
    { id = "upper_leg_l", pos = { -0.16, 0.55, 0.00 }, scale = { 0.16, 0.52, 0.16 }, tint = { 0.18, 0.22, 0.28 } },
    { id = "lower_leg_l", pos = { -0.16, 0.20, 0.00 }, scale = { 0.14, 0.42, 0.14 }, tint = { 0.18, 0.22, 0.28 } },
    { id = "foot_l",      pos = { -0.16, 0.04, 0.08 }, scale = { 0.16, 0.10, 0.28 }, tint = { 0.12, 0.14, 0.18 } },
    { id = "upper_leg_r", pos = { 0.16, 0.55, 0.00 }, scale = { 0.16, 0.52, 0.16 }, tint = { 0.18, 0.22, 0.28 } },
    { id = "lower_leg_r", pos = { 0.16, 0.20, 0.00 }, scale = { 0.14, 0.42, 0.14 }, tint = { 0.18, 0.22, 0.28 } },
    { id = "foot_r",      pos = { 0.16, 0.04, 0.08 }, scale = { 0.16, 0.10, 0.28 }, tint = { 0.12, 0.14, 0.18 } },
}

local RAGDOLL = {
    { id = "torso",       pos = { 0.00, 1.15, 0.00 }, half = { 0.23, 0.34, 0.13 }, mass = 12 },
    { id = "head",        pos = { 0.00, 1.78, 0.00 }, half = { 0.14, 0.14, 0.14 }, mass = 4 },
    { id = "upper_arm_l", pos = { -0.38, 1.38, 0.00 }, half = { 0.08, 0.22, 0.08 }, mass = 2 },
    { id = "lower_arm_l", pos = { -0.38, 1.02, 0.00 }, half = { 0.07, 0.19, 0.07 }, mass = 1.5 },
    { id = "upper_arm_r", pos = { 0.38, 1.38, 0.00 }, half = { 0.08, 0.22, 0.08 }, mass = 2 },
    { id = "lower_arm_r", pos = { 0.38, 1.02, 0.00 }, half = { 0.07, 0.19, 0.07 }, mass = 1.5 },
    { id = "upper_leg_l", pos = { -0.16, 0.55, 0.00 }, half = { 0.10, 0.26, 0.10 }, mass = 3 },
    { id = "lower_leg_l", pos = { -0.16, 0.20, 0.00 }, half = { 0.08, 0.21, 0.08 }, mass = 2 },
    { id = "upper_leg_r", pos = { 0.16, 0.55, 0.00 }, half = { 0.10, 0.26, 0.10 }, mass = 3 },
    { id = "lower_leg_r", pos = { 0.16, 0.20, 0.00 }, half = { 0.08, 0.21, 0.08 }, mass = 2 },
}

local function spawn_part(owner, spec)
    local obj = Engine.Instantiate(BLOCK, {
        id = "stick_" .. spec.id,
        position = { 0, 0, 0 },
    })
    if obj == nil then return nil end
    owner:AddChild(obj)
    local tr = obj:GetComponent("Transform")
    if tr ~= nil then
        tr:SetPosition(spec.pos[1], spec.pos[2], spec.pos[3])
        tr:SetScale(spec.scale[1], spec.scale[2], spec.scale[3])
    end
    local mat = obj:GetComponent("Material")
    if mat ~= nil and spec.tint ~= nil then
        mat:SetTint(spec.tint[1], spec.tint[2], spec.tint[3])
    end
    return obj
end

local function add_dynamic_part(worldPos, spec, playerID)
    local obj = Engine.Instantiate(BLOCK, {
        id = "ragdoll_" .. playerID .. "_" .. spec.id,
        position = { worldPos.x + spec.pos[1], worldPos.y + spec.pos[2], worldPos.z + spec.pos[3] },
    })
    if obj == nil then return nil end
    local tr = obj:GetComponent("Transform")
    if tr ~= nil then
        tr:SetScale(spec.half[1] * 2, spec.half[2] * 2, spec.half[3] * 2)
    end
    local mat = obj:GetComponent("Material")
    if mat ~= nil then
        mat:SetTint(0.72, 0.48, 0.30)
    end
    obj:AddComponent("RigidBody", {
        body_type = 2,
        mass = spec.mass,
        half_extents = spec.half,
        friction = 0.7,
        restitution = 0.0,
    })
    return obj
end

--- Attach a procedural visual rig to a player GameObject.
function StickFigure.attach(player)
    if player == nil then return nil end
    local id = player.id or player:GetID()
    if figures[id] ~= nil then return figures[id] end
    player:AddComponent("StickFigure")
    return figures[id]
end

local StickFigureComponent = Component("StickFigure", {
    active = true,
}, {
    ["Tick"] = { "number" },
})

function StickFigureComponent:Init(owner)
    local id = owner.id
    local fig = { owner = owner, parts = {}, ragdoll = nil }
    for _, spec in ipairs(PARTS) do
        local obj = spawn_part(owner, spec)
        if obj ~= nil then
            fig.parts[spec.id] = obj
        end
    end
    figures[id] = fig
end

function StickFigureComponent:Tick(_)
    local id = self:GetOwner().id
    local fig = figures[id]
    if fig == nil then return end
    local fps = _G.FPS
    local firstPerson = fps == nil or fps.active == nil or fps.active.first_person ~= false
    local hidden = {
        torso = firstPerson,
        head = firstPerson,
        upper_leg_l = firstPerson, lower_leg_l = firstPerson, foot_l = firstPerson,
        upper_leg_r = firstPerson, lower_leg_r = firstPerson, foot_r = firstPerson,
    }
    for name, obj in pairs(fig.parts) do
        if obj ~= nil then
            obj:SetActive(not (hidden[name] or false))
        end
    end
    -- Keep the visible first-person arms ahead of the near clip plane.
    if firstPerson then
        local armPositions = {
            upper_arm_l = { -0.32, 1.38, -0.42 },
            lower_arm_l = { -0.32, 1.03, -0.42 },
            hand_l = { -0.32, 0.82, -0.42 },
            upper_arm_r = { 0.32, 1.38, -0.42 },
            lower_arm_r = { 0.32, 1.03, -0.42 },
            hand_r = { 0.32, 0.82, -0.42 },
        }
        for name, pos in pairs(armPositions) do
            local obj = fig.parts[name]
            local tr = obj and obj:GetComponent("Transform")
            if tr ~= nil then tr:SetPosition(pos[1], pos[2], pos[3]) end
        end
    end
end

--- Turn the attached visual figure into a free Jolt ragdoll.
function StickFigure.ragdoll(player)
    if player == nil then return false end
    local id = player.id or player:GetID()
    local fig = figures[id]
    if fig == nil or fig.ragdoll ~= nil then return false end
    local world = player:GetWorldTransform().position
    local bodies = {}
    for _, spec in ipairs(RAGDOLL) do
        local obj = add_dynamic_part(world, spec, id)
        if obj ~= nil then bodies[spec.id] = obj end
    end
    local torso = bodies["torso"]
    if torso ~= nil then
        for name, obj in pairs(bodies) do
            if name ~= "torso" then
                local p = obj:GetWorldTransform().position
                local c = obj:AddComponent("Constraint", {
                    kind = "hinge",
                    axis = { 1, 0, 0 },
                    anchor = { x = p.x, y = p.y, z = p.z },
                    min_limit = -1.1,
                    max_limit = 1.1,
                    friction = 0.05,
                })
                if c ~= nil then c:Attach(torso) end
            end
        end
    end
    for _, obj in pairs(fig.parts) do
        if obj ~= nil then obj:SetActive(false) end
    end
    local fps = _G.FPS
    if fps ~= nil then
        fps.ragdolled = true
        fps.keys = {}
    end
    fig.ragdoll = bodies
    return true
end

function StickFigure.isAttached(player)
    if player == nil then return false end
    local id = player.id or player:GetID()
    return figures[id] ~= nil
end

_G.StickFigure = StickFigure
_G.Player = {
    Ragdoll = function()
        local fps = _G.FPS
        if fps == nil or fps.active == nil then return false end
        return StickFigure.ragdoll(fps.active:GetOwner())
    end,
    Attach = StickFigure.attach,
}

return StickFigure
