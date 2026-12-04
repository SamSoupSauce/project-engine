-- @component: LampInteract
-- Shared interaction component for every lamp body style. It accepts the
-- engine's "default" and "toggle" interaction targets and switches every light
-- in the lamp subtree, including lights mounted on the shade/bulb children.
LampInteract = Component("LampInteract", {
    lit = true,
    lights = {},
}, {
    Interact = { "string", "GameObject" },
})

local function collect_lights(obj, out)
    if obj == nil then return end
    local point = obj:GetComponent("PointLight")
    if point ~= nil then
        out[#out + 1] = {
            light = point,
            intensity = point:GetIntensity(),
        }
    end
    local spot = obj:GetComponent("SpotLight")
    if spot ~= nil then
        out[#out + 1] = {
            light = spot,
            intensity = spot:GetIntensity(),
        }
    end
    for _, child in ipairs(obj:GetChildren()) do
        collect_lights(child, out)
    end
end


local function attach_interaction_proxies(owner, target_id)
    if owner == nil or target_id == nil or target_id == "" then return end
    for _, child in ipairs(owner:GetChildren()) do
        if child:GetComponent("InteractableProxy") == nil then
            local rb = child:GetComponent("RigidBody")
            local mr = child:GetComponent("MeshRenderable")
            if rb ~= nil or mr ~= nil then
                child:AddComponent("InteractableProxy", {
                    target_id = target_id,
                    highlight_on_focus = true,
                })
            end
        end
        attach_interaction_proxies(child, target_id)
    end
end

function LampInteract:Init(owner)
    if owner == nil then
        owner = self:GetOwner()
    end
    if owner == nil then return end

    self.lights = {}
    collect_lights(owner, self.lights)

    -- A legacy showcase lamp may be a single mesh with no light child. Give it
    -- a warm point light so the shared toggle remains meaningful there too.
    if #self.lights == 0 then
        local point = owner:AddComponent("PointLight", {
            color = { 1.0, 0.78, 0.5 },
            intensity = 2.4,
            range = 4.0,
        })
        if point ~= nil then
            self.lights[1] = {
                light = point,
                intensity = point:GetIntensity(),
            }
        end
    end

    local ic = owner:GetComponent("InteractiveComponent")
    if ic == nil then
        ic = owner:AddComponent("InteractiveComponent", owner.name or "Lamp", false)
    end
    if ic ~= nil then
        ic:SetDefaultVerb(InteractionVerb.ToggleState, "Toggle Lamp", "Interact")
        -- A lamp is one assembly: hovering its body, shade, or bulb should
        -- outline every renderable in the lamp, not just the raycast child.
        ic:SetHighlightWholeTree(true)
    end

    -- Compound lamp parts are explicit interaction proxies. The root remains
    -- directly interactive; shade/bulb/body child colliders route to it.
    attach_interaction_proxies(owner, owner.id or owner.name)
    self.lit = false
    for _, entry in ipairs(self.lights) do
        if entry.light:IsEnabled() then
            self.lit = true
            break
        end
    end
end

function LampInteract:toggle_lights()
    if self.lights == nil or #self.lights == 0 then
        return false
    end

    local turn_on = not self.lit
    for _, entry in ipairs(self.lights) do
        local light = entry.light
        light:SetEnabled(turn_on)
        if turn_on then
            light:SetIntensity(entry.intensity or 1.0)
        else
            light:SetIntensity(0.0)
        end
    end
    self.lit = turn_on
    return true
end

-- The engine calls this with a target string and the player GameObject. Both
-- "default" (primary tap) and "toggle" (state toggle) mean the same thing for
-- a lamp; unknown targets are ignored.
function LampInteract:Interact(target, actor)
    if target ~= "default" and target ~= "toggle" then
        return false
    end
    return self:toggle_lights()
end

-- Compatibility entry point for the dispatcher's global-hook fallback. The
-- component dispatch path is preferred, but a scene may attach the component
-- without registering its hook listener (for example a legacy prefab).
function Interact(self, target, actor)
    if self == nil then return false end
    local lamp = self:GetComponent("LampInteract")
    if lamp ~= nil then
        return lamp:Interact(target, actor)
    end
    return false
end

return LampInteract
