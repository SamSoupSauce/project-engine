package engine

import (
	"testing"

	"github.com/go-gl/gl/v3.3-core/gl"
)

func TestMeshRenderableOutlineDrawsGlowShells(t *testing.T) {
	obj := NewGameObject("outline_prop", "Outline Prop")
	obj.AddComponent(NewTransformComponentAt(NewVector3(0, 1, 0)))
	mc := NewMeshComponent("../assets/models/props/kitchen_toaster.gltf")
	if mc.LoadErr != nil {
		t.Fatalf("load mesh: %v", mc.LoadErr)
	}
	obj.AddComponent(mc)
	mr := NewMeshRenderable()
	mock := &mockMeshGLAPI{}
	mr.GL = mock
	obj.AddComponent(mr)

	identity := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	if err := mr.DrawWithLights(identity, nil, NewVector3(0, 1, 5), [3]float32{1, 1, 1}, 0.5, 0.5); err != nil {
		t.Fatalf("base draw: %v", err)
	}
	before := mock.drawCalls
	mr.SetOutlined(true)
	mr.SetOutlineColor(NewColor(89, 220, 255, 255))
	if err := mr.DrawOutline(identity, mr.OutlineColor, mr.OutlineWidth); err != nil {
		t.Fatalf("outline draw: %v", err)
	}
	if got := mock.drawCalls - before; got != OutlineGlowLayers {
		t.Fatalf("outline shell draws = %d, want %d", got, OutlineGlowLayers)
	}
	if len(mock.depthFuncs) != 1 || mock.depthFuncs[0] != gl.LESS {
		t.Fatalf("depth funcs = %v, want LESS", mock.depthFuncs)
	}
}
