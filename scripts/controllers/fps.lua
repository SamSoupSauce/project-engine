if _G.FPS ~= nil and _G.FPS.SpawnFPPlayer ~= nil then
    return _G.FPS
end

-- Pure-Lua first-person controller.
--
-- Go owns only the window, cursor capture, and raw input dispatch. All yaw,
-- pitch, movement, and camera math lives here.
local FPS = {
    active = nil,
    yaw = 0,
    pitch = 0,
    sensitivity = 0.12,
    move_speed = 2.5,
    eye_height = 1.65,
    first_person = true,
    cursor_locked = true,
    keys = {},
    ragdolled = false,
}

local FPSController = Component("FPSController", {
    yaw = 0,
    pitch = 0,
    sensitivity = 0.12,
    move_speed = 2.5,
    eye_height = 1.65,
    first_person = true,
    cursor_locked = true,
}, {
    ["Tick"] = { "number" },
})

local function clamp(v, lo, hi)
    if v < lo then return lo end
    if v > hi then return hi end
    return v
end

local function rad(deg)
    return deg * math.pi / 180.0
end

local function forward_from_angles(yaw_deg, pitch_deg)
    local yaw = rad(yaw_deg)
    local pitch = rad(pitch_deg)
    local cp = math.cos(pitch)
    return math.sin(yaw) * cp, math.sin(pitch), -math.cos(yaw) * cp
end

local function ensure_crosshair()
    -- The reticle lives in screen space, independent of the player Transform.
    -- A dot plus two bars reads as a conventional FPS crosshair while keeping
    -- the controller's camera/movement math entirely in Lua.
    local center = Engine.FindGameObject("hud_crosshair")
    if center == nil then
        center = Engine.CreateGameObject("Crosshair Center", { id = "hud_crosshair" })
    end
    local dot = center:GetComponent("Renderable2D")
    if dot == nil then
        dot = center:AddComponent("Renderable2D", 0, 4, 4)
    end
    dot:SetSize(4, 4)
    dot:SetAnchor(4) -- AnchorCenter
    dot:SetColor(255, 255, 255, 220)
    dot:SetZIndex(30)
    dot:SetVisible(true)

    local function bar(id, w, h)
        local obj = Engine.FindGameObject(id)
        if obj == nil then
            obj = Engine.CreateGameObject("Crosshair " .. id, { id = id })
        end
        local r = obj:GetComponent("Renderable2D")
        if r == nil then
            r = obj:AddComponent("Renderable2D", 0, w, h)
        end
        r:SetSize(w, h)
        r:SetAnchor(4) -- AnchorCenter
        r:SetColor(255, 255, 255, 235)
        r:SetZIndex(29)
        r:SetVisible(true)
        return obj
    end

    FPS.crosshair = center
    FPS.crosshair_h = bar("hud_crosshair_h", 18, 2)
    FPS.crosshair_v = bar("hud_crosshair_v", 2, 18)
end

function FPSController:Init(owner)
    self.yaw = self.yaw or FPS.yaw or 0
    self.pitch = self.pitch or FPS.pitch or 0
    self.sensitivity = self.sensitivity or FPS.sensitivity
    self.move_speed = self.move_speed or FPS.move_speed
    self.eye_height = self.eye_height or FPS.eye_height
    self.first_person = self.first_person ~= false
    FPS.active = self
    FPS.yaw = self.yaw
    FPS.pitch = self.pitch
    FPS.cursor_locked = true
    Engine.SetCursorLocked(true)
    ensure_crosshair()
    self:sync_camera()
end

function FPSController:set_position(x, y, z)
    local owner = self:GetOwner()
    local tr = owner and owner:GetComponent("Transform")
    if tr ~= nil then
        tr:SetPosition(x, y, z)
    end
end

function FPSController:position()
    local owner = self:GetOwner()
    local tr = owner and owner:GetComponent("Transform")
    if tr == nil then return 0, 0, 0 end
    return tr:GetPosition()
end

function FPSController:sync_camera()
    local x, y, z = self:position()
    local owner = self:GetOwner()
    local cc = owner and owner:GetComponent("CharacterController")
    if cc ~= nil then
        x, y, z = cc:GetPosition()
    end
    local fx, fy, fz = forward_from_angles(self.yaw, self.pitch)
    local ex, ey, ez = x, y + self.eye_height, z
    Engine.SetCameraPosition(ex, ey, ez)
    Engine.SetCameraTarget(ex + fx, ey + fy, ez + fz)
end

function FPSController:mouse_move(dx, dy)
    if self == nil or not self.cursor_locked then return end
    self.yaw = (self.yaw or 0) + (dx or 0) * (self.sensitivity or 0.12)
    self.pitch = clamp((self.pitch or 0) - (dy or 0) * (self.sensitivity or 0.12), -89.0, 89.0)
    FPS.yaw = self.yaw
    FPS.pitch = self.pitch
    self:sync_camera()
end

function FPSController:input(event)
    if type(event) ~= "table" then return end
    local key = event.key
    local action = event.action
    if action == "reset" then
        FPS.keys = {}
        return
    end
    if key == "space" and action == "press" then
        local cc = self:GetOwner() and self:GetOwner():GetComponent("CharacterController")
        if cc ~= nil then cc:Jump(5.0) end
        return
    end
    if key == "v" and action == "press" then
        self.first_person = not self.first_person
        return
    end
    if type(key) == "string" then
        FPS.keys[key] = (action ~= "release")
    end
end

function FPSController:Tick(dtMs)
    if FPS.ragdolled then
        return
    end
    local dt = (dtMs or 10) / 1000.0
    local fwd = 0
    local strafe = 0
    if FPS.keys["w"] then fwd = fwd + 1 end
    if FPS.keys["s"] then fwd = fwd - 1 end
    if FPS.keys["d"] then strafe = strafe + 1 end
    if FPS.keys["a"] then strafe = strafe - 1 end
    if fwd ~= 0 or strafe ~= 0 then
        local len = math.sqrt(fwd * fwd + strafe * strafe)
        fwd, strafe = fwd / len, strafe / len
    end
    local yaw = rad(self.yaw)
    local dx = (math.sin(yaw) * fwd + math.cos(yaw) * strafe) * self.move_speed * dt
    local dz = (-math.cos(yaw) * fwd + math.sin(yaw) * strafe) * self.move_speed * dt
    local owner = self:GetOwner()
    local cc = owner and owner:GetComponent("CharacterController")
    if cc ~= nil then
        -- CharacterVirtual owns gravity, floor contact, slope, and stair step-up.
        cc:SetDesiredVelocity(dx / math.max(dt, 1e-6), 0, dz / math.max(dt, 1e-6))
    else
        -- Fallback for content that explicitly opts out of a physics character.
        local x, y, z = self:position()
        self:set_position(x + dx, y, z + dz)
    end
    self:sync_camera()
end

function FPS.spawn(opts)
    opts = opts or {}
    local existing = Engine.FindGameObject(opts.id or "player")
    if existing ~= nil then
        Engine.DestroyGameObject(existing)
    end
    FPS.ragdolled = false
    FPS.keys = {}
    local player = Engine.CreateGameObject(opts.name or "Player", {
        id = opts.id or "player",
        position = opts.position or { 0, 0, 0 },
    })
    player:AddComponent("CharacterController", {
        radius = opts.radius or 0.35,
        half_height = opts.half_height or 0.55,
        max_slope_angle = 45.0,
        step_up_height = 0.35,
        stick_to_floor_step_down = 0.45,
        gravity = -9.81,
    })
    local controller = player:AddComponent("FPSController", {
        yaw = opts.yaw or 0,
        pitch = opts.pitch or 0,
        first_person = opts.first_person ~= false,
    })
    if controller ~= nil then
        FPS.active = controller
    end
    return player, controller
end

function SpawnFPPlayer(opts)
    return FPS.spawn(opts)
end

function OnMouseMove(dx, dy)
    if FPS.active ~= nil then
        FPS.active:mouse_move(dx, dy)
    end
end

function OnInput(event)
    if FPS.active ~= nil then
        FPS.active:input(event)
    end
end

FPS.SpawnFPPlayer = SpawnFPPlayer

_G.FPS = FPS

return FPS
