-- @component: LampBreak
-- Detachable lamp top: a hard impact turns the shade and bulb into independent
-- physics props. The bulb is switched off immediately and shatters into glass
-- debris when it hits the floor.
local function find_part(root, part_id)
    if root == nil or part_id == nil then return nil end
    for _, child in ipairs(root:GetChildren()) do
        local cid = tostring(child.id or "")
        local cname = tostring(child.name or "")
        if cid == part_id or cname == part_id
            or cid:sub(1, #part_id) == part_id
            or cname:lower():find(part_id:lower(), 1, true) ~= nil then
            return child
        end
    end
    return nil
end

local function world_table(obj)
    if obj == nil then return nil end
    local wt = obj:GetWorldTransform()
    if wt == nil then return nil end
    return wt
end

-- Turn off every light in a lamp subtree, including lights that are not on
-- the bulb itself. A detached top must never leave the room lit.
local function deactivate_lights(obj)
    if obj == nil then return end
    local light = obj:GetComponent("PointLight")
    if light ~= nil then
        light:SetIntensity(0)
        light:SetEnabled(false)
    end
    local spot = obj:GetComponent("SpotLight")
    if spot ~= nil then
        spot:SetIntensity(0)
        spot:SetEnabled(false)
    end
    for _, child in ipairs(obj:GetChildren()) do
        deactivate_lights(child)
    end
end

-- BulbBreak: a detached bulb waits for its first surface impact, then turns into glass.
BulbBreak = Component("BulbBreak", {
    floor_y = 0.0,
    shattered = false,
    has_prev = false,
    prev_vy = 0,
    glass_prefab = "props/glass_fragment",
}, {
    Tick = { "number" },
})

function BulbBreak:Init(owner)
    if owner == nil then owner = self:GetOwner() end
end

function BulbBreak:shatter()
    if self.shattered then return false end
    local owner = self:GetOwner()
    if owner == nil then return false end
    self.shattered = true

    local wt = owner:GetWorldTransform()
    local p = wt and wt.position or { x = 0, y = 0, z = 0 }
    local count = 5
    for i = 1, count do
        local id = owner.id .. "_glass_" .. tostring(i)
        local shard = Engine.Instantiate(self.glass_prefab, {
            id = id,
            position = {
                p.x + ((i % 2 == 0) and 0.035 or -0.035),
                p.y + 0.02,
                p.z + ((i % 3 == 0) and 0.03 or -0.02),
            },
        })
        if shard ~= nil then
            local tr = shard:GetComponent("Transform")
            if tr ~= nil then
                local s = 2.0 + (i % 3) * 0.5
                tr:SetScale(s, s, s)
            end
            shard:AddComponent("RigidBody", {
                body_type = 2,
                mass = 0.025,
                half_extents = { 0.025, 0.005, 0.018 },
                friction = 0.6,
                restitution = 0.15,
            })
            local rb = shard:GetComponent("RigidBody")
            if rb ~= nil then
                rb:SetVelocity(
                    (i - 3) * 0.35,
                    1.0 + (i % 2) * 0.3,
                    ((i % 4) - 1.5) * 0.3
                )
            end
        end
    end
    Engine.DestroyGameObject(owner)
    return true
end

function BulbBreak:Tick(dtMs)
    if self.shattered then return end
    local owner = self:GetOwner()
    if owner == nil then return end
    local rb = owner:GetComponent("RigidBody")
    if rb == nil then return end

    local px, py, pz = rb:GetPosition()
    local vx, vy, vz = rb:GetVelocity()
    local landed = py <= (self.floor_y or 0.0) + 0.14
    local bounced = self.has_prev and self.prev_vy < -0.25 and vy > self.prev_vy + 0.3
    if landed or bounced then
        self:shatter()
        return
    end
    self.prev_vy = vy
    self.has_prev = true
end

LampBreak = Component("LampBreak", {
    break_force = 4.0,
    shade_prefab = "",
    bulb_prefab = "",
    shade_id = "",
    bulb_id = "",
    broken = false,
    prev_vx = 0,
    prev_vy = 0,
    prev_vz = 0,
    has_prev = false,
    grace_seconds = 1.0,
    grace_left = 1.0,
    shade = false,
    bulb = false,
}, {
    Tick = { "number" },
})

function LampBreak:Init(owner)
    if owner == nil then
        owner = self:GetOwner()
    end
    if owner == nil then return end
    self.shade = find_part(owner, self.shade_id)
    self.bulb = find_part(owner, self.bulb_id)
end

function LampBreak:spawn_part(prefab, id, source_world, half_x, half_y, half_z, mass, offset)
    if prefab == nil or prefab == "" or source_world == nil then return nil end
    local p = source_world.position or { x = 0, y = 0, z = 0 }
    local dx = offset and offset.x or 0
    local dy = offset and offset.y or 0
    local dz = offset and offset.z or 0
    local obj = Engine.Instantiate(prefab, {
        id = id,
        position = { p.x + dx, p.y + dy, p.z + dz },
    })
    if obj == nil then return nil end

    local tr = obj:GetComponent("Transform")
    local rot = source_world.rotation
    if tr ~= nil and rot ~= nil then
        tr:SetRotation(rot.x or rot[1] or 0, rot.y or rot[2] or 0, rot.z or rot[3] or 0)
    end
    local scale = source_world.scale
    if tr ~= nil and scale ~= nil then
        tr:SetScale(scale.x or scale[1] or 1, scale.y or scale[2] or 1, scale.z or scale[3] or 1)
    end

    -- Prefab lamp parts carry kinematic follow bodies so they collide while
    -- attached. The detached copy becomes an independent dynamic body; remove
    -- the follow body before installing the dynamic one.
    obj:RemoveComponent("RigidBody")
    obj:AddComponent("RigidBody", {
        body_type = 2, -- dynamic
        mass = mass or 0.2,
        half_extents = { half_x or 0.1, half_y or 0.1, half_z or 0.1 },
        friction = 0.45,
        restitution = 0.08,
    })
    return obj
end

function LampBreak:BreakTop()
    if self.broken then return false end
    local owner = self:GetOwner()
    if owner == nil then return false end

    local shade = self.shade
    local bulb = self.bulb
    if shade == nil then shade = find_part(owner, self.shade_id) end
    if bulb == nil then bulb = find_part(owner, self.bulb_id) end
    if shade == nil and bulb == nil then return false end

    self.broken = true
    local shade_world = world_table(shade)
    local bulb_world = world_table(bulb)

    -- Kill every light in the lamp subtree before the bulb becomes a loose
    -- prop. This also covers lights that are not parented to the bulb mesh.
    deactivate_lights(owner)

    -- Spawn the two halves with opposite lateral offsets and impulses.  The
    -- socket positions alone are nearly coincident, so without this the shade
    -- and bulb fall as one visual stack instead of separating.
    local shade_prop = self:spawn_part(
        self.shade_prefab,
        owner.id .. "_shade",
        shade_world,
        0.20, 0.16, 0.20, 0.35,
        { x = 0.28, y = 0.03, z = 0.10 }
    )
    if shade_prop ~= nil and shade ~= nil then
        local src = shade:GetComponent("Material")
        local dst = shade_prop:GetComponent("Material")
        if src ~= nil and dst ~= nil then
            local r, g, b = src:GetTint()
            dst:SetTint(r, g, b)
            if src.has_alpha then dst:SetAlpha(src:GetAlpha()) end
            dst:SetEmissive(0)
        end
        local shade_body = shade_prop:GetComponent("RigidBody")
        if shade_body ~= nil then
            shade_body:SetVelocity(1.25, 0.30, 0.55)
        end
    end
    local bulb_prop = self:spawn_part(
        self.bulb_prefab,
        owner.id .. "_bulb",
        bulb_world,
        0.06, 0.09, 0.06, 0.08,
        { x = -0.30, y = 0.0, z = -0.08 }
    )

    if bulb_prop ~= nil then
        local light = bulb_prop:GetComponent("PointLight")
        if light ~= nil then
            light:SetIntensity(0)
            light:SetEnabled(false)
        end
        local mat = bulb_prop:GetComponent("Material")
        if mat ~= nil then
            mat:SetEmissive(0)
        end
        local bulb_renderable = bulb_prop:GetComponent("MeshRenderable")
        if bulb_renderable ~= nil then
            bulb_renderable:SetVisible(false)
        end
        -- Give the detached bulb a downward nudge so it settles onto the
        -- nearest surface, then replace it with glass on the impact frame.
        local bulb_body = bulb_prop:GetComponent("RigidBody")
        if bulb_body ~= nil then
            bulb_body:SetVelocity(-1.55, -1.35, 0.35)
        end
        bulb_prop:AddComponent("BulbBreak", {
            floor_y = 0.0,
        })
    end

    -- Remove the visual originals only after the replacement props exist so a
    -- failed spawn never silently deletes the lamp top.
    if shade ~= nil then
        owner:RemoveChild(shade)
        Engine.DestroyGameObject(shade)
    end
    if bulb ~= nil then
        owner:RemoveChild(bulb)
        Engine.DestroyGameObject(bulb)
    end
    return shade_prop ~= nil or bulb_prop ~= nil
end

function LampBreak:Tick(dtMs)
    if self.broken then return end
    local owner = self:GetOwner()
    if owner == nil then return end
    local rb = owner:GetComponent("RigidBody")
    if rb == nil then return end

    local vx, vy, vz = rb:GetVelocity()
    if (self.grace_left or 0) > 0 then
        self.grace_left = math.max(0, (self.grace_left or 0) - (dtMs or 10) / 1000)
        self.prev_vx, self.prev_vy, self.prev_vz = vx, vy, vz
        self.has_prev = true
        return
    end
    if self.has_prev then
        local dvx = vx - self.prev_vx
        local dvy = vy - self.prev_vy
        local dvz = vz - self.prev_vz
        local dv = math.sqrt(dvx * dvx + dvy * dvy + dvz * dvz)
        -- Compare speed change, not momentum: a table lamp settling onto a
        -- table must not break, while a real bonk produces a sharp velocity jump.
        if dv >= (self.break_force or 4.0) then
            self:BreakTop()
            return
        end
    end
    self.prev_vx, self.prev_vy, self.prev_vz = vx, vy, vz
    self.has_prev = true
end

return LampBreak
