-- @data: {"angle":0,"speed":45,"dir":1}
-- @hooks: {"Tick":["number"]}
-- @component: CC
CC = Component("CC", { angle = 0, speed = 45, dir = 1 }, { ["Tick"] = { "number" } })
-- @end-component

-- Demo behavior: slowly pitch the owning GameObject back and forth between
-- 0 and 180 degrees on the Y axis, driven strictly by the fixed Tick(dtMs) step.
function CC:Tick(dtMs)
  local dt = (dtMs or 10) / 1000.0
  self.angle = (self.angle or 0) + (self.speed or 45) * (self.dir or 1) * dt
  if self.angle >= 180 then
    self.angle = 180
    self.dir = -1
  elseif self.angle <= 0 then
    self.angle = 0
    self.dir = 1
  end

  local owner = self:GetOwner()
  if owner == nil then
    return
  end
  local tr = owner:GetComponent("Transform")
  if tr == nil then
    return
  end
  tr:SetRotation(0, self.angle, 0)
end
