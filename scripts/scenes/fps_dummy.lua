-- Minimal walkable scene for exercising the Lua FPS controller without the
-- museum props. The tile-map floor is supplied by the base scene.
local fps = dofile(workspace_paths().scripts .. "/controllers/fps.lua")

local Dummy = {}

function SpawnScene()
    fps.SpawnFPPlayer({ id = "player", position = { 0, 0, 2 }, yaw = 0, pitch = 0 })
    return {}
end

return Dummy
