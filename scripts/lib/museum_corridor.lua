-- Procedural museum corridor. The corridor is sized from the number of
-- registered props; no room dimensions are hard-coded in the scene script.
local Corridor = {}

local BLOCK = "museum/block"
local SPACING = 2.6
local WIDTH = 7.6
local HEIGHT = 3.0
local START_Z = 4.0

local function spawn_block(id, pos, half)
    local obj = Engine.Instantiate(BLOCK, {
        id = id,
        position = { pos[1], pos[2], pos[3] },
    })
    if obj == nil then return nil end
    local tr = obj:GetComponent("Transform")
    if tr ~= nil then
        tr:SetScale(half[1] * 2, half[2] * 2, half[3] * 2)
    end
    obj:AddComponent("RigidBody", {
        body_type = 0,
        half_extents = half,
        friction = 0.8,
        restitution = 0.0,
    })
    return obj
end

-- Corridor.prop_position(i) places prop i in a bay along the corridor.
function Corridor.prop_position(i)
    local z = START_Z - (i - 1) * SPACING
    -- Keep both prop lanes outside the player's central walking line; the
    -- centre of the corridor stays clear for the FPS character capsule.
    local x = (i % 2 == 0) and 2.4 or -2.4
    return { x, 0.0, z }
end

function Corridor.length(count)
    return math.max(1, count) * SPACING
end

function Corridor.spawn(count)
    count = math.max(1, count or 1)
    local tiles = {}
    local halfW = WIDTH * 0.5
    local halfH = HEIGHT * 0.5
    for i = 1, count do
        local z = START_Z - (i - 0.5) * SPACING
        local floor = spawn_block("museum_floor_" .. i, { 0, -0.05, z }, { halfW, 0.05, SPACING * 0.5 })
        local ceiling = spawn_block("museum_ceiling_" .. i, { 0, HEIGHT + 0.05, z }, { halfW, 0.05, SPACING * 0.5 })
        local left = spawn_block("museum_wall_left_" .. i, { -halfW, halfH, z }, { 0.10, halfH, SPACING * 0.5 })
        local right = spawn_block("museum_wall_right_" .. i, { halfW, halfH, z }, { 0.10, halfH, SPACING * 0.5 })
        for _, obj in ipairs({ floor, ceiling, left, right }) do
            if obj ~= nil then tiles[#tiles + 1] = obj end
        end
    end
    -- End caps are part of the procedural shell, not a fixed room.
    local endZ = START_Z - count * SPACING
    local endCap = spawn_block("museum_end_wall", { 0, halfH, endZ }, { halfW, halfH, 0.10 })
    local startCap = spawn_block("museum_start_wall", { 0, halfH, START_Z + 0.10 }, { halfW, halfH, 0.10 })
    if endCap ~= nil then tiles[#tiles + 1] = endCap end
    if startCap ~= nil then tiles[#tiles + 1] = startCap end
    return tiles
end

function Corridor.tile_count(count)
    return math.max(1, count or 1) * 4 + 2
end

function Corridor.start_position()
    return { 0, 0, START_Z - 0.7 }
end

return Corridor
