-- @component: LODContainerGater
-- Data-driven proximity/drawer gater. Replaces the old Go LODContainerGater.
local ContainerGater = Component("LODContainerGater", {
    wake_radius = 1.0,
    drawer_component = "Drawer",
    player_id = "player",
    contents = {},
}, {
    ["Tick"] = { "number" },
})

function ContainerGater:Init(owner)
    self.spawned = self.spawned or {}
    if (self.wake_radius or 0) <= 0 then self.wake_radius = 1.0 end
end

function ContainerGater:player_distance()
    local owner = self:GetOwner()
    if owner == nil then return math.huge end
    local player = Engine.FindGameObject(self.player_id or "player")
    if player == nil then return math.huge end
    local a = owner:GetWorldTransform().position
    local b = player:GetWorldTransform().position
    local dx, dy, dz = a.x - b.x, a.y - b.y, a.z - b.z
    return math.sqrt(dx * dx + dy * dy + dz * dz)
end

function ContainerGater:is_awake()
    local owner = self:GetOwner()
    if owner == nil then return false end
    local drawer = owner:GetComponent(self.drawer_component or "Drawer")
    if drawer ~= nil and drawer:IsOpen() then return true end
    return self:player_distance() <= (self.wake_radius or 1.0)
end

function ContainerGater:Tick(dtMs)
    if type(self.contents) ~= "table" then return end
    local awake = self:is_awake()
    for i, content in ipairs(self.contents) do
        if type(content) == "table" and content.prefab ~= nil then
            if awake and self.spawned[i] == nil then
                local pos = content.local_pos or { 0, 0, 0 }
                local obj = spawn_prefab(content.prefab, {
                    position = { pos[1] or 0, pos[2] or 0, pos[3] or 0 },
                })
                self.spawned[i] = obj
            elseif not awake and self.spawned[i] ~= nil then
                Engine.DestroyGameObject(self.spawned[i])
                self.spawned[i] = nil
            end
        end
    end
end

return ContainerGater
