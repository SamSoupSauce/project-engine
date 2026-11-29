-- scripts/side_table.lua
-- Default interaction glue for the ticket 0034 side-table prefab.
-- The prefab's InteractiveComponent points at OnSideTableInteract.

function OnSideTableInteract(self, actor, hitSubmeshId)
    local drawerObj = nil
    for _, child in ipairs(self:GetChildren()) do
        if child.id == hitSubmeshId or child.name == hitSubmeshId then
            drawerObj = child
            break
        end
    end
    if drawerObj == nil then
        return
    end

    local drawer = drawerObj:GetComponent("Drawer")
    if drawer == nil or drawer:IsLocked() then
        return
    end

    drawer:Toggle()
    if drawer:IsOpen() then
        self:CallHook("OnDrawerOpen", drawer:GetNormalized())
    else
        self:CallHook("OnDrawerClose")
    end
end
