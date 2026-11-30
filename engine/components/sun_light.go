package components

import (
	"math"

	"github.com/SamSoupSauce/project-engine/engine"
)

// SunLightComponent is a scene-wide directional light with a simple solar
// cycle. It behaves like the sun: the direction sweeps from sunrise to sunset,
// the intensity falls to zero at night, and the color warms near the horizon.
//
// The component is intentionally generic engine content. It uses the existing
// LightKindDirectional renderer path, so there is no second lighting shader or
// scene-specific sun type.
type SunLightComponent struct {
	DirectionalLightComponent

	// TimeOfDay is in hours [0,24). 6 is sunrise, 12 is noon, 18 is sunset.
	TimeOfDay float32
	// TimeScale is hours of simulated time per real second. Zero freezes the
	// cycle at TimeOfDay.
	TimeScale float32
	// SunriseHour and SunsetHour define the daylight arc. They default to
	// 6 and 18.
	SunriseHour float32
	SunsetHour  float32
	// DawnColor is blended toward the base Color as the sun rises above the
	// horizon.
	DawnColor [3]float32
}

// NewSunLightComponent returns a sun that starts at 8:00 with a warm dawn
// horizon color and a neutral noon color.
func NewSunLightComponent() *SunLightComponent {
	return &SunLightComponent{
		DirectionalLightComponent: DirectionalLightComponent{
			LightBase: LightBase{
				Enabled:   true,
				Color:     [3]float32{1.0, 0.95, 0.86},
				Intensity: 0.75,
			},
			Direction: [3]float32{0, -1, 0},
		},
		TimeOfDay:   8,
		TimeScale:   0,
		SunriseHour: 6,
		SunsetHour:  18,
		DawnColor:   [3]float32{1.0, 0.52, 0.28},
	}
}

// Update advances the solar clock. LightData also recomputes from TimeOfDay,
// so a scene that only reads LightData still sees the correct sun state.
func (s *SunLightComponent) Update(dt float32) {
	if s == nil || s.TimeScale == 0 || dt == 0 {
		return
	}
	s.TimeOfDay = wrapHours(s.TimeOfDay + s.TimeScale*dt)
}

// LightData implements engine.LightSource.
func (s *SunLightComponent) LightData() engine.LightData {
	if s == nil {
		return engine.LightData{}
	}
	dir, color, intensity := s.sunState()
	return engine.LightData{
		Kind:      engine.LightKindDirectional,
		Direction: dir,
		Color:     color,
		Intensity: intensity,
		Enabled:   s.Enabled,
	}
}

// SetTimeOfDay sets the solar clock, wrapping values into [0,24).
func (s *SunLightComponent) SetTimeOfDay(hours float32) {
	if s == nil {
		return
	}
	s.TimeOfDay = wrapHours(hours)
}

// GetTimeOfDay returns hours in [0,24).
func (s *SunLightComponent) GetTimeOfDay() float32 {
	if s == nil {
		return 0
	}
	return s.TimeOfDay
}

// SetTimeScale sets simulated hours per real second. Negative values run the
// cycle backwards.
func (s *SunLightComponent) SetTimeScale(hoursPerSecond float32) {
	if s == nil {
		return
	}
	s.TimeScale = hoursPerSecond
}

// GetTimeScale returns simulated hours per real second.
func (s *SunLightComponent) GetTimeScale() float32 {
	if s == nil {
		return 0
	}
	return s.TimeScale
}

// AdvanceTime moves the solar clock by hours, useful for a time-of-day slider
// or a debug command.
func (s *SunLightComponent) AdvanceTime(hours float32) {
	if s == nil {
		return
	}
	s.TimeOfDay = wrapHours(s.TimeOfDay + hours)
}

// IsDaytime reports whether the sun currently has a positive elevation.
func (s *SunLightComponent) IsDaytime() bool {
	if s == nil {
		return false
	}
	_, _, intensity := s.sunState()
	return intensity > 0
}

// sunState returns the renderer-facing direction (from sun to scene), color,
// and intensity for the current solar clock.
func (s *SunLightComponent) sunState() (engine.Vector3, engine.Vector3, float32) {
	sunrise := s.SunriseHour
	sunset := s.SunsetHour
	if sunset <= sunrise {
		// Keep a usable cycle if a caller supplies inverted values.
		sunrise, sunset = 6, 18
	}
	// 0 at sunrise, pi/2 at noon, pi at sunset.
	phase := float64(s.TimeOfDay-sunrise) / float64(sunset-sunrise) * math.Pi
	elevation := math.Sin(phase)
	horizontal := math.Cos(phase)

	// The sun travels east-to-west in the X/Y plane. Direction is the light's
	// travel direction, so it points away from the sun (downward by day).
	toSun := engine.NewVector3(float32(horizontal), float32(elevation), 0)
	dir := engine.NewVector3(-toSun.X, -toSun.Y, -toSun.Z)

	daylight := float32(math.Max(elevation, 0))
	// A little twilight makes sunrise/sunset less abrupt without keeping the
	// scene lit through the night.
	if daylight > 0 {
		daylight = float32(math.Pow(float64(daylight), 0.65))
	}
	intensity := s.Intensity * daylight

	base := engine.NewVector3(s.Color[0], s.Color[1], s.Color[2])
	dawn := engine.NewVector3(s.DawnColor[0], s.DawnColor[1], s.DawnColor[2])
	dayBlend := float32(0)
	if elevation > 0 {
		dayBlend = float32(math.Min(elevation/0.35, 1))
	}
	color := engine.NewVector3(
		dawn.X+(base.X-dawn.X)*dayBlend,
		dawn.Y+(base.Y-dawn.Y)*dayBlend,
		dawn.Z+(base.Z-dawn.Z)*dayBlend,
	)
	return dir, color, intensity
}

func wrapHours(hours float32) float32 {
	for hours < 0 || hours >= 24 {
		if hours < 0 {
			hours += 24
		} else {
			hours -= 24
		}
	}
	return hours
}
