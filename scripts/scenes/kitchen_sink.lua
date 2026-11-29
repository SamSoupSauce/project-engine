-- Kitchen-sink scene bootstrap: all content kinds come from JSON + Lua.
local lamp = dofile(workspace_paths().scripts .. "/props/lamp.lua")

local KitchenSink = {}

local SHOWCASE = {
    { id = "rainbow_cube", position = { -1.8, 0.95, 0.2 } },
    { id = "kitchen_toaster", position = { -0.4, 0.55, 0.5 } },
    { id = "lamp_ceramic", position = { 0.9, 0.55, 0.5 } },
    { id = "nightstand_drawer", position = { 2.2, 0.55, 0.5 } },
}

function KitchenSink.spawn_showcase()
    local roots = {}
    for _, spot in ipairs(SHOWCASE) do
        roots[#roots + 1] = spawn_prefab("showcase/" .. spot.id, {
            id = spot.id,
            position = spot.position,
        })
    end
    return roots
end

function SpawnShowcase()
    return KitchenSink.spawn_showcase()
end

function KitchenSink.spawn_lamps()
    return SpawnLamps()
end

function KitchenSink.spawn_random_lamp()
    return SpawnRandomLamp()
end

return KitchenSink
