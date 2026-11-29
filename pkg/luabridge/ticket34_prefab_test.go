package luabridge

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/props"
)

func TestSideTablePrefabLoadsAndSpawnsDrawerBodies(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	paths := engine.ResolvedWorkspacePaths{
		RootDir:    root,
		AssetsDir:  filepath.Join(root, "assets"),
		ScriptsDir: filepath.Join(root, "scripts"),
		PrefabsDir: filepath.Join(root, "prefabs"),
		ConfigDir:  filepath.Join(root, "config"),
	}
	world, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig())
	if err != nil {
		t.Fatalf("physics world: %v", err)
	}
	defer world.Destroy()

	bridge := NewLuaBridge()
	defer bridge.Close()
	bridge.SetWorkspacePaths(paths)
	svc := bridge.PrefabEditor()
	svc.SetPhysicsWorld(world)

	spawnPos := engine.NewVector3(3, 0, 0)
	obj, err := svc.SpawnPrefabObject("furniture/side_table_01", PrefabSpawnOptions{ID: "side_table_test", Position: &spawnPos})
	if err != nil {
		t.Fatalf("spawn: %v", err)
	}
	if obj == nil || len(obj.Children) != 2 {
		t.Fatalf("spawned root = %+v", obj)
	}
	rootBody, _ := obj.GetComponent(reflect.TypeOf((*spatial.RigidBody)(nil))).(*spatial.RigidBody)
	if rootBody == nil || rootBody.BodyType != engine.BodyStatic || rootBody.BodyID == spatial.InvalidBodyID {
		t.Fatalf("root body = %+v", rootBody)
	}
	drawerObj := obj.Children[0]
	drawer, _ := drawerObj.GetComponent(reflect.TypeOf((*props.DrawerComponent)(nil))).(*props.DrawerComponent)
	if drawer == nil || drawer.MaxTravel != 0.35 {
		t.Fatalf("drawer = %+v", drawer)
	}
	designerBody, _ := drawerObj.GetComponent(reflect.TypeOf((*spatial.RigidBody)(nil))).(*spatial.RigidBody)
	if designerBody == nil || designerBody.BodyType != engine.BodyKinematic || designerBody.BodyID == spatial.InvalidBodyID {
		t.Fatalf("drawer body = %+v", designerBody)
	}
	if got := designerBody.GetPosition(); got.X < 2.95 || got.X > 3.05 || got.Y < 0.55 || got.Y > 0.65 {
		t.Fatalf("drawer body world position = %+v, want x~3 y~0.6", got)
	}
	drawer.Open()
	drawer.FixedTick(1000)
	if got := designerBody.GetPosition(); got.Z < 0.34 || got.Z > 0.40 {
		t.Fatalf("open drawer body z = %v, want ~0.37", got.Z)
	}
	gater, _ := drawerObj.GetComponent(reflect.TypeOf((*props.LODContainerGater)(nil))).(*props.LODContainerGater)
	if gater == nil || gater.WakeRadius != 1.0 {
		t.Fatalf("gater = %+v", gater)
	}
}
