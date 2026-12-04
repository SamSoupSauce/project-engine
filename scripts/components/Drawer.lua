-- @component: Drawer
-- Data-driven sliding drawer. Replaces the old Go DrawerComponent.
local Drawer = Component("Drawer", {
    slide_axis = { 0, 0, 1 },
    max_travel = 0.35,
    open_speed = 1.2,
    close_speed = 1.5,
    current_ext = 0,
    state = 0, -- 0 closed, 1 opening, 2 open, 3 closing
    locked = false,
    base_local_position = { 0, 0, 0 },
    open_sound = "",
    close_sound = "",
}, {
    ["Tick"] = { "number" },
})

local function axis_components(axis)
    if type(axis) == "table" then
        return axis[1] or axis.x or 0, axis[2] or axis.y or 0, axis[3] or axis.z or 0
    end
    return 0, 0, 1
end

local function ensure_parent_proxy(owner)
    if owner == nil then return end
    if owner:GetComponent("InteractableProxy") ~= nil then return end
    local parent = owner:GetParent()
    if parent == nil then return end
    local target_id = parent.id or parent.name
    if target_id ~= nil and target_id ~= "" then
        owner:AddComponent("InteractableProxy", {
            target_id = target_id,
            highlight_on_focus = true,
        })
    end
end

function Drawer:Init(owner)
    ensure_parent_proxy(owner)
    local tr = owner:GetComponent("Transform")
    if tr ~= nil then
        local x, y, z = tr:GetPosition()
        self.base_local_position = { x, y, z }
    end
    local ax, ay, az = axis_components(self.slide_axis)
    local len = math.sqrt(ax * ax + ay * ay + az * az)
    if len < 1e-6 then
        ax, ay, az = 0, 0, 1
    else
        ax, ay, az = ax / len, ay / len, az / len
    end
    self.slide_axis = { ax, ay, az }
    if (self.max_travel or 0) <= 0 then self.max_travel = 0.35 end
    if (self.open_speed or 0) <= 0 then self.open_speed = 1.2 end
    if (self.close_speed or 0) <= 0 then self.close_speed = 1.5 end
    self.current_ext = math.max(0, math.min(self.current_ext or 0, self.max_travel))
    if self.current_ext >= self.max_travel and self.max_travel > 0 then
        self.state = 2
    end
    self:apply_offset()
end

function Drawer:apply_offset()
    local owner = self:GetOwner()
    if owner == nil then return end
    local tr = owner:GetComponent("Transform")
    if tr == nil then return end
    local ax, ay, az = axis_components(self.slide_axis)
    local base = self.base_local_position or { 0, 0, 0 }
    tr:SetPosition(
        (base[1] or 0) + ax * (self.current_ext or 0),
        (base[2] or 0) + ay * (self.current_ext or 0),
        (base[3] or 0) + az * (self.current_ext or 0)
    )
    self:sync_body()
end

function Drawer:sync_body()
    local owner = self:GetOwner()
    if owner == nil then return end
    local rb = owner:GetComponent("RigidBody")
    if rb == nil then return end
    -- BodyKinematic == 1 in the engine enum.
    if rb:GetBodyType() ~= 1 then return end
    local wt = owner:GetWorldTransform()
    local p = wt and wt.position
    if p ~= nil then
        rb:SetPosition(p.x, p.y, p.z)
    end
end

function Drawer:Tick(dtMs)
    ensure_parent_proxy(self:GetOwner())
    local dt = (dtMs or 10) / 1000.0
    if self.state == 1 then
        self.current_ext = self.current_ext + self.open_speed * dt
        if self.current_ext >= self.max_travel then
            self.current_ext = self.max_travel
            self.state = 2
        end
        self:apply_offset()
    elseif self.state == 3 then
        self.current_ext = self.current_ext - self.close_speed * dt
        if self.current_ext <= 0 then
            self.current_ext = 0
            self.state = 0
        end
        self:apply_offset()
    end
end

function Drawer:Toggle()
    if self.locked then return end
    if self.state == 0 or self.state == 3 then
        self.state = 1
    else
        self.state = 3
    end
end

function Drawer:Open()
    if not self.locked and self.state ~= 2 then self.state = 1 end
end

function Drawer:Close()
    if not self.locked and self.state ~= 0 then self.state = 3 end
end

function Drawer:IsOpen()
    return self.state == 2 or self.state == 1
end

function Drawer:IsLocked()
    return self.locked == true
end

function Drawer:SetLocked(locked)
    self.locked = locked == true
end

function Drawer:GetNormalized()
    if (self.max_travel or 0) <= 0 then return 0 end
    return (self.current_ext or 0) / self.max_travel
end

function Drawer:GetCurrentExt()
    return self.current_ext or 0
end

function Drawer:GetState()
    return self.state or 0
end

return Drawer
