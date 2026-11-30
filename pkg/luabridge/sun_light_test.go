package luabridge

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestSunLightLuaComponentAndDayNightControls(t *testing.T) {
	bridge := NewLuaBridge()
	defer bridge.Close()

	obj := engine.NewGameObject("sun", "Sun")
	obj.AddComponent(engine.NewTransformComponent())
	pushGameObject(bridge.L, obj)
	bridge.L.SetGlobal("sun_obj", bridge.L.Get(-1))
	bridge.L.Pop(1)

	if err := bridge.L.DoString(`
		local sun = sun_obj:AddComponent("SunLight", {
			time_of_day = 9.0,
			time_scale = 0.05,
			intensity = 0.8,
			dawn_color = { 1.0, 0.5, 0.25 },
		})
		assert(sun ~= nil, "SunLight did not attach")
		assert(sun:GetTimeOfDay() == 9.0, "time_of_day was not read from details")
		assert(math.abs(sun:GetTimeScale() - 0.05) < 1e-5, "time_scale was not read from details")

		sun:SetTimeOfDay(12)
		assert(sun:IsDaytime() == true)
		sun:SetTimeOfDay(0)
		assert(sun:IsDaytime() == false)
		sun:AdvanceTime(12)
		assert(sun:GetTimeOfDay() == 12)
		sun:SetTimeScale(0)

		local hit = sun_obj:GetComponent("SunLight")
		assert(hit ~= nil, "GetComponent(SunLight) failed")
		assert(tostring(hit) == "SunLight", "unexpected SunLight tostring")
	`); err != nil {
		t.Fatalf("lua error: %v", err)
	}
}
