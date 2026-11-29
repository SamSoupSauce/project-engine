package luabridge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreDoesNotContainPropKindSpecificGoTypes(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	forbidden := []string{
		"LampCatalog", "LampBody", "LampPart", "LampBuildOptions", "LampAssembly",
		"DrawerComponent", "DrawerState", "LODContainerGater", "ContainerContent",
		"BreakableNodeComponent", "demoPropSpec", "kitchenSinkPropSpecs",
		"props.NewDrawerComponent", "props.NewLODContainerGater",
	}
	for _, dir := range []string{"engine", "pkg", "cmd"} {
		base := filepath.Join(root, dir)
		_ = filepath.WalkDir(base, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			text := string(raw)
			for _, name := range forbidden {
				if strings.Contains(text, name) {
					t.Errorf("%s contains forbidden prop-specific Go type %q", filepath.ToSlash(path), name)
				}
			}
			return nil
		})
	}
}
