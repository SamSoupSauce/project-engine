package props

import (
	"path/filepath"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
)

func TestFurnitureModelsLoad(t *testing.T) {
	for _, name := range []string{"side_table_frame.gltf", "side_table_drawer.gltf"} {
		path := filepath.Join("..", "..", "assets", "models", "furniture", name)
		mc := engine.NewMeshComponent(path)
		if mc.LoadErr != nil {
			t.Fatalf("%s: %v", name, mc.LoadErr)
		}
		if mc.Asset == nil || len(mc.Asset.HullPoints) == 0 {
			t.Fatalf("%s did not expose geometry", name)
		}
	}
}
