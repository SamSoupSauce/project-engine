package components

import (
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestDirectionalLightRegistersItsWorldDirection(t *testing.T) {
	obj := engine.NewGameObject("sun", "Sun")
	light := NewDirectionalLightComponent()
	light.SetIntensity(0.5)
	light.SetColor(1, 0.9, 0.8)
	light.Direction = [3]float32{-1, -2, -0.5}
	obj.AddComponent(light)

	data := light.LightData()
	if data.Kind != engine.LightKindDirectional || !data.Enabled {
		t.Fatalf("unexpected directional light data: %+v", data)
	}
	if data.Intensity != 0.5 || data.Direction.Y >= 0 {
		t.Fatalf("directional light values were not preserved: %+v", data)
	}
}
