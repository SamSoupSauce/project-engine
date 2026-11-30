package engine

import (
	"math"
	"testing"
	"unsafe"
)

type recordingMeshGL struct {
	*mockMeshGLAPI
	names  map[int32]string
	locs   map[string]int32
	floats map[string][]float32
	ints   map[string]int32
}

func newRecordingMeshGL() *recordingMeshGL {
	return &recordingMeshGL{
		mockMeshGLAPI: &mockMeshGLAPI{},
		names:         map[int32]string{},
		locs:          map[string]int32{},
		floats:        map[string][]float32{},
		ints:          map[string]int32{},
	}
}

func (r *recordingMeshGL) UniformLocation(_ uint32, name string) int32 {
	if id, ok := r.locs[name]; ok {
		return id
	}
	id := int32(len(r.locs) + 1)
	r.locs[name] = id
	r.names[id] = name
	return id
}

func (r *recordingMeshGL) Uniform1i(loc, value int32) { r.ints[r.names[loc]] = value }

func (r *recordingMeshGL) Uniform1fv(loc, count int32, value *float32) {
	r.floats[r.names[loc]] = append([]float32(nil), unsafe.Slice(value, int(count))...)
}

func (r *recordingMeshGL) Uniform3fv(loc, count int32, value *float32) {
	r.floats[r.names[loc]] = append([]float32(nil), unsafe.Slice(value, int(count)*3)...)
}

func (r *recordingMeshGL) Uniform2fv(loc, count int32, value *float32) {
	r.floats[r.names[loc]] = append([]float32(nil), unsafe.Slice(value, int(count)*2)...)
}

func TestTicket32BlinnPhongUploadsLightAndMaterialUniforms(t *testing.T) {
	obj := NewGameObject("lit_toaster", "Lit Toaster")
	obj.AddComponent(NewTransformComponentAt(NewVector3(0, 0, 0)))
	mc := NewMeshComponent("../assets/models/props/kitchen_toaster.gltf")
	if mc.LoadErr != nil {
		t.Fatalf("load mesh: %v", mc.LoadErr)
	}
	obj.AddComponent(mc)
	mr := NewMeshRenderable()
	rec := newRecordingMeshGL()
	mr.GL = rec
	obj.AddComponent(mr)

	identity := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	lights := []LightData{
		{
			Kind: LightKindPoint, Position: NewVector3(1, 2, 3), Color: NewVector3(1, 0.5, 0.25),
			Intensity: 2.5, Range: 8, Enabled: true,
		},
		{
			Kind: LightKindSpot, Position: NewVector3(4, 5, 6), Direction: NewVector3(0, 0, -1),
			Color: NewVector3(0.25, 0.5, 1), Intensity: 3.5, Range: 12,
			InnerConeDeg: 15, OuterConeDeg: 30, Enabled: true,
		},
		{
			Kind: LightKindPoint, Position: NewVector3(9, 9, 9), Color: NewVector3(1, 1, 1),
			Intensity: 9, Range: 9, Enabled: false,
		},
	}
	if err := mr.DrawWithLights(identity, lights, NewVector3(0, 1, 5), [3]float32{0.5, 0.6, 0.7}, 0.25, 0.9); err != nil {
		t.Fatalf("draw: %v", err)
	}

	if got := rec.ints["uPointCount"]; got != 1 {
		t.Fatalf("uPointCount = %d, want 1 (disabled light must be skipped)", got)
	}
	if got := rec.ints["uSpotCount"]; got != 1 {
		t.Fatalf("uSpotCount = %d, want 1", got)
	}
	if got := rec.floats["uTint"]; len(got) != 3 || math.Abs(float64(got[0]-0.5)) > 1e-6 {
		t.Fatalf("uTint = %v", got)
	}
	if got := rec.floats["uAmbient"]; len(got) != 1 || got[0] <= 0.0 {
		t.Fatalf("uAmbient = %v, want a positive baseline", got)
	}
	if got := rec.floats["uPointPos[0]"]; len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("uPointPos = %v", got)
	}
	if got := rec.floats["uPointIntensity[0]"]; len(got) != 1 || got[0] != 2.5 {
		t.Fatalf("uPointIntensity = %v", got)
	}
	if got := rec.floats["uPointColor[0]"]; len(got) != 3 || got[0] != 1 || got[1] != 0.5 || got[2] != 0.25 {
		t.Fatalf("uPointColor = %v", got)
	}
	if got := rec.floats["uPointRange[0]"]; len(got) != 1 || got[0] != 8 {
		t.Fatalf("uPointRange = %v", got)
	}
	if got := rec.floats["uAlpha"]; len(got) != 1 || got[0] != 1 {
		t.Fatalf("uAlpha = %v, want 1 for an opaque renderable", got)
	}
	if got := rec.floats["uSunIntensity"]; len(got) != 1 || got[0] != 0 {
		t.Fatalf("uSunIntensity = %v, want 0 when no directional light is registered", got)
	}
	if got := rec.floats["uSpotCone[0]"]; len(got) != 2 {
		t.Fatalf("uSpotCone = %v", got)
	} else {
		wantOuter := float32(math.Cos(30 * math.Pi / 180))
		wantInner := float32(math.Cos(15 * math.Pi / 180))
		if math.Abs(float64(got[0]-wantOuter)) > 1e-5 || math.Abs(float64(got[1]-wantInner)) > 1e-5 {
			t.Fatalf("uSpotCone = %v, want [%v %v]", got, wantOuter, wantInner)
		}
	}

	if len(rec.uploaded)%9 != 0 {
		t.Fatalf("vertex stride is not 9 floats: %d", len(rec.uploaded))
	}
	hasNormal := false
	for i := 6; i < len(rec.uploaded); i += 9 {
		if rec.uploaded[i] != 0 || rec.uploaded[i+1] != 0 || rec.uploaded[i+2] != 0 {
			hasNormal = true
			break
		}
	}
	if !hasNormal {
		t.Fatal("expected uploaded mesh normals to be non-zero")
	}
}

func TestTicket32LightCapIsEnforced(t *testing.T) {
	obj := NewGameObject("capped", "Capped")
	obj.AddComponent(NewTransformComponentAt(NewVector3(0, 0, 0)))
	mc := NewMeshComponent("../assets/models/props/kitchen_toaster.gltf")
	if mc.LoadErr != nil {
		t.Fatalf("load mesh: %v", mc.LoadErr)
	}
	obj.AddComponent(mc)
	mr := NewMeshRenderable()
	rec := newRecordingMeshGL()
	mr.GL = rec
	obj.AddComponent(mr)

	lights := make([]LightData, 0, 20)
	for i := 0; i < 20; i++ {
		lights = append(lights, LightData{Kind: LightKindPoint, Position: NewVector3(float32(i), 1, 0), Color: NewVector3(1, 1, 1), Intensity: 1, Range: 5, Enabled: true})
	}
	identity := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	if err := mr.DrawWithLights(identity, lights, NewVector3(0, 0, 5), [3]float32{1, 1, 1}, 0.5, 0.5); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if got := rec.ints["uPointCount"]; got != 16 {
		t.Fatalf("uPointCount = %d, want 16", got)
	}
}

func TestDirectionalSunLightUploadsSunUniforms(t *testing.T) {
	obj := NewGameObject("lit_sun_toaster", "Lit Sun Toaster")
	obj.AddComponent(NewTransformComponentAt(NewVector3(0, 0, 0)))
	mc := NewMeshComponent("../assets/models/props/kitchen_toaster.gltf")
	if mc.LoadErr != nil {
		t.Fatalf("load mesh: %v", mc.LoadErr)
	}
	obj.AddComponent(mc)
	mr := NewMeshRenderable()
	rec := newRecordingMeshGL()
	mr.GL = rec
	obj.AddComponent(mr)

	identity := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	lights := []LightData{{
		Kind: LightKindDirectional, Direction: NewVector3(0, -1, -0.25),
		Color: NewVector3(1, 0.9, 0.7), Intensity: 0.8, Enabled: true,
	}}
	if err := mr.DrawWithLights(identity, lights, NewVector3(0, 1, 5), [3]float32{1, 1, 1}, 0.5, 0.5); err != nil {
		t.Fatalf("draw: %v", err)
	}
	if got := rec.floats["uSunIntensity"]; len(got) != 1 || got[0] != 0.8 {
		t.Fatalf("uSunIntensity = %v, want 0.8", got)
	}
	if got := rec.floats["uSunDir"]; len(got) != 3 || got[1] != -1 {
		t.Fatalf("uSunDir = %v, want downward direction", got)
	}
	if got := rec.ints["uPointCount"]; got != 0 {
		t.Fatalf("uPointCount = %d, want 0 for a sun-only light set", got)
	}
}
