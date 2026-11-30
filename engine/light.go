package engine

// LightKind identifies the supported dynamic light types.
type LightKind uint8

const (
	LightKindPoint LightKind = iota
	LightKindSpot
	LightKindDirectional
)

// LightData is the renderer-facing snapshot of one dynamic light.
type LightData struct {
	Kind         LightKind
	Position     Vector3
	Direction    Vector3 // normalized world-space forward (spot lights)
	Color        Vector3
	Intensity    float32
	Range        float32
	InnerConeDeg float32
	OuterConeDeg float32
	Enabled      bool
}

// LightSource is implemented by light components so scenes can collect lights
// without importing the components package.
type LightSource interface {
	LightData() LightData
}

// MaterialProvider exposes the render-facing subset of a material component.
type MaterialProvider interface {
	RenderTint() (tint [3]float32, roughness float32, specular float32)
}

// TransparencyProvider exposes alpha-blending and two-sided shade settings.
type TransparencyProvider interface {
	RenderAlpha() (alpha float32, transmission float32, twoSided bool)
}

// EmissiveProvider exposes a self-lit term for bulbs and other glow sources.
type EmissiveProvider interface {
	RenderEmissive() float32
}

// DensityProvider exposes physical density for auto-mass derivation.
type DensityProvider interface {
	Density() float32
}

// CollectLights returns enabled lights on active objects in this scene.
func (s *BaseScene) CollectLights() []LightData {
	if s == nil || s.Root == nil {
		return nil
	}
	var out []LightData
	for _, obj := range s.collectAllObjects(false) {
		if obj == nil || !obj.Active {
			continue
		}
		for _, c := range obj.Components {
			if ls, ok := c.(LightSource); ok {
				data := ls.LightData()
				if data.Enabled {
					out = append(out, data)
				}
			}
		}
	}
	return out
}
