package luabridge

import (
	"testing"
)

func TestFirstPersonHidesEntirePlayerModel(t *testing.T) {
	bridge, _, world, _ := newKitchenSinkTestScene(t)
	defer bridge.Close()
	defer world.Destroy()

	if err := bridge.L.DoString(`
		FPS = dofile(workspace_paths().scripts .. "/controllers/fps.lua")
		STICK = dofile(workspace_paths().scripts .. "/player/stick_figure.lua")
		player = FPS.spawn({ id = "visibility_player", position = { 0, 0, 0 } })
		STICK.attach(player)
		player:CallHook("Tick", 10)
		local hidden = true
		for _, child in ipairs(player:GetChildren()) do
			if child.id:sub(1, 6) == "stick_" and child.active then
				hidden = false
			end
		end
		assert(hidden, "first-person player model should be hidden")
		FPS.active.first_person = false
		player:CallHook("Tick", 10)
		local visible = 0
		for _, child in ipairs(player:GetChildren()) do
			if child.id:sub(1, 6) == "stick_" and child.active then
				visible = visible + 1
			end
		end
		assert(visible > 0, "third-person player model should be visible")
	`); err != nil {
		t.Fatalf("player visibility test: %v", err)
	}
}
