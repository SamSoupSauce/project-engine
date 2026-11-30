package components

import (
	"math"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestSunLightFollowsDayNightCycle(t *testing.T) {
	sun := NewSunLightComponent()
	sun.SetTimeOfDay(12)
	noon := sun.LightData()
	if noon.Kind != engine.LightKindDirectional || !noon.Enabled {
		t.Fatalf("unexpected noon light data: %+v", noon)
	}
	if noon.Direction.Y >= 0 {
		t.Fatalf("noon sun should point downward: %+v", noon.Direction)
	}
	if noon.Intensity <= 0 {
		t.Fatalf("noon intensity = %v, want daylight", noon.Intensity)
	}

	sun.SetTimeOfDay(6)
	dawn := sun.LightData()
	if dawn.Intensity != 0 {
		t.Fatalf("sunrise intensity = %v, want horizon zero", dawn.Intensity)
	}
	if !sun.IsDaytime() {
		// At exactly sunrise the elevation is zero; just after it is daytime.
		sun.SetTimeOfDay(6.25)
		if !sun.IsDaytime() {
			t.Fatal("sun should be daytime after sunrise")
		}
	}

	sun.SetTimeOfDay(0)
	midnight := sun.LightData()
	if midnight.Intensity != 0 {
		t.Fatalf("midnight intensity = %v, want zero", midnight.Intensity)
	}
	if sun.IsDaytime() {
		t.Fatal("sun should be night at midnight")
	}
}

func TestSunLightTimeScaleAndColor(t *testing.T) {
	sun := NewSunLightComponent()
	sun.SetTimeOfDay(7)
	sun.SetTimeScale(2) // two hours per second
	dawn := sun.LightData()
	if dawn.Color.X <= dawn.Color.Z {
		t.Fatalf("dawn color should be warmer than it is blue: %+v", dawn.Color)
	}

	sun.Update(0.5) // advance one hour to 8:00
	if got := sun.GetTimeOfDay(); math.Abs(float64(got-8)) > 1e-5 {
		t.Fatalf("time after update = %v, want 8", got)
	}
	sun.AdvanceTime(16) // 8 -> 24 -> 0
	if got := sun.GetTimeOfDay(); got != 0 {
		t.Fatalf("wrapped time = %v, want 0", got)
	}
}
