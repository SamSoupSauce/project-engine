package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/hazards"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
	"github.com/SamSoupSauce/project-engine/pkg/interaction"
	"github.com/SamSoupSauce/project-engine/pkg/luabridge"
	"github.com/SamSoupSauce/project-engine/pkg/tileimporter"
)

const kitchenSinkTMXRelPath = "assets/maps/kitchen_sink.tmx"

// TileMapStats summarizes parsed 3D tile primitives rendered in the kitchen-sink scene.
type TileMapStats struct {
	MapLoaded   bool
	SourcePath  string
	TotalTiles  int
	FloorCount  int
	WallCount   int
	PillarCount int
	StairCount  int
	ColliderCnt int
}

// KitchenSinkDemoScene is an OpenGL 3.3 Core kitchen-sink showcase combining:
//   - 3D TMX tile maps via pkg/tileimporter (floors, exterior/interior walls, corners, pillars, stairs)
//   - All 4 glTF props (rainbow_cube, kitchen_toaster, lamp_ceramic, nightstand_drawer)
//   - Jolt PhysicsWorld static map colliders, dynamic rigid bodies, interactive verbs, and fracture hazards
//   - 2D HUD Renderable2D accents + crosshair rendered via OrthoBatcher2D
var _ engine.SceneController = (*KitchenSinkDemoScene)(nil)

type KitchenSinkDemoScene struct {
	*engine.BaseScene

	glCtx           *engine.GLContext
	paths           engine.ResolvedWorkspacePaths
	physicsWorld    *spatial.PhysicsWorld
	hazardSys       *hazards.HazardSystem
	interactionCtrl *interaction.Controller
	worldMap        *tileimporter.WorldMap3D
	tileStats       TileMapStats
	tileMapObj      *engine.GameObject
	cubeObj         *engine.GameObject
	cubeTransform   *engine.TransformComponent
	propObjects     map[string]*engine.GameObject
	propHome        map[string]engine.Transform
	hudBarObj       *engine.GameObject
	hudStatusObj    *engine.GameObject
	crosshair       *engine.GameObject
	warnings        []string

	rotDeg        float32
	rotSpeed      float32
	autoRotate    bool
	showWireframe bool
	showTiles     bool
	simulatePhys  bool
	lampFractured bool

	bridge       *luabridge.LuaBridge
	lampScriptOK bool

	orbitYawDeg   float32
	orbitPitchDeg float32
	orbitDistance float32
	cameraTarget  engine.Vector3
	hasLastMouse  bool
	lastMouseX    float64
	lastMouseY    float64
}

func newKitchenSinkDemoScene(glCtx *engine.GLContext, paths engine.ResolvedWorkspacePaths) *KitchenSinkDemoScene {
	base := engine.NewBaseScene("Kitchen Sink Demo Scene")
	s := &KitchenSinkDemoScene{
		BaseScene:     base,
		glCtx:         glCtx,
		paths:         paths,
		propObjects:   make(map[string]*engine.GameObject),
		propHome:      make(map[string]engine.Transform),
		rotSpeed:      48.0,
		autoRotate:    true,
		showTiles:     true,
		simulatePhys:  true,
		orbitYawDeg:   28.0,
		orbitPitchDeg: 28.0,
		orbitDistance: 9.5,
		cameraTarget:  engine.NewVector3(0.2, 0.7, 0.0),
	}

	if pw, err := spatial.NewPhysicsWorld(spatial.DefaultPhysicsWorldConfig()); err == nil {
		s.physicsWorld = pw
		s.hazardSys = hazards.NewHazardSystem(pw, base)
		s.interactionCtrl = interaction.NewController(pw, base)
	} else {
		s.warnings = append(s.warnings, fmt.Sprintf("physics disabled: %v", err))
	}

	s.loadTileMapStage()
	s.setupHUDOverlays()
	s.updateCameraPosition()
	return s
}

// RebuildTileMap swaps the active tile map geometry and static collider at runtime.
func (s *KitchenSinkDemoScene) RebuildTileMap(path string, world *tileimporter.WorldMap3D) error {
	return luabridge.RebuildTileMapScene(s.BaseScene, s.physicsWorld, path, world)
}

func (s *KitchenSinkDemoScene) loadTileMapStage() {
	tmxPath := s.paths.ResolvePath(kitchenSinkTMXRelPath)
	raw, err := os.ReadFile(tmxPath)
	if err != nil {
		s.warnings = append(s.warnings, fmt.Sprintf("TMX map %q not found (%v); using minimal tile stage", filepath.ToSlash(tmxPath), err))
		return
	}
	parsed, err := tileimporter.ParseTMX(raw)
	if err != nil {
		s.warnings = append(s.warnings, fmt.Sprintf("TMX parse failed (%v); skipping tile stage", err))
		return
	}

	worldMap := tileimporter.NewWorldMap3D(parsed, 1.25, -0.08)
	s.worldMap = worldMap
	s.tileStats = computeTileMapStats(tmxPath, worldMap)

	// The legacy TMX remains a stats/mesh source for tooling, but it is not
	// added to the runtime scene and its fixed room collider is not built. The
	// procedural museum corridor below owns collision and presentation.

	tileAsset := BuildTileMapGLTFAsset(worldMap)
	if tileAsset != nil {
		tileObj := engine.NewGameObject("kitchen_sink_tiles", "TileMapWorld")
		tileObj.AddComponent(engine.NewTransformComponent())
		mc := &engine.MeshComponent{
			FilePath: filepath.ToSlash(tmxPath),
			Asset:    tileAsset,
		}
		mr := engine.NewMeshRenderable()
		tileObj.AddComponent(mc)
		tileObj.AddComponent(mr)
		// Keep the tile-map stats/asset available for inspection, but the
		// procedural corridor owns the runtime room shell.
		s.tileMapObj = tileObj
	}
}

// InitLampScript loads the default kitchen_sink scene script.
func (s *KitchenSinkDemoScene) InitLampScript(bridge *luabridge.LuaBridge) {
	s.InitSceneScript(bridge, "kitchen_sink")
}

// InitSceneScript loads a named scene boot script after the LuaBridge and
// physics world exist. The script is responsible for every runtime prop.
func (s *KitchenSinkDemoScene) InitSceneScript(bridge *luabridge.LuaBridge, sceneName string) {
	if s == nil || bridge == nil {
		return
	}
	s.bridge = bridge
	name := strings.TrimSpace(sceneName)
	if name == "" {
		name = "kitchen_sink"
	}
	script := s.paths.ResolvePath("scripts/scenes/" + name + ".lua")
	if err := bridge.L.DoFile(script); err != nil {
		s.warnings = append(s.warnings, fmt.Sprintf("scene script %s: %v", name, err))
		return
	}
	s.lampScriptOK = true
	if _, err := bridge.Execute("SpawnScene()"); err != nil {
		s.warnings = append(s.warnings, fmt.Sprintf("spawn scene %s: %v", name, err))
	}
	s.indexShowcaseProps()
}

func (s *KitchenSinkDemoScene) SpawnRandomLamp() {
	if s == nil || s.bridge == nil || !s.lampScriptOK {
		return
	}
	if _, err := s.bridge.Execute("SpawnRandomLamp()"); err != nil {
		s.warnings = append(s.warnings, fmt.Sprintf("random lamp: %v", err))
	}
}

func (s *KitchenSinkDemoScene) indexShowcaseProps() {
	if s == nil || s.BaseScene == nil {
		return
	}
	interactiveType := reflect.TypeOf((*spatial.InteractiveComponent)(nil))
	var walk func(*engine.GameObject)
	walk = func(obj *engine.GameObject) {
		if obj == nil {
			return
		}
		if obj.GetComponent(interactiveType) != nil {
			s.propObjects[obj.ID] = obj
			if tc := obj.GetTransformComponent(); tc != nil {
				s.propHome[obj.ID] = tc.Value()
			}
		}
		for _, child := range obj.Children {
			walk(child)
		}
	}
	walk(s.Root)
	if cube := s.FindByID("rainbow_cube"); cube != nil {
		s.cubeObj = cube
		s.cubeTransform = cube.GetTransformComponent()
	}
}

func (s *KitchenSinkDemoScene) setupHUDOverlays() {
	s.hudBarObj = engine.NewGameObject("hud_accent", "HudAccentBar")
	s.hudBarObj.EnsureTransform().SetPosition(engine.NewVector3(16, 16, 0))
	bar := engine.NewRenderable2D(0, 240, 6)
	bar.Anchor = engine.AnchorTopLeft
	bar.Color = engine.NewColor(64, 210, 255, 220)
	bar.ZIndex = 10
	s.hudBarObj.AddComponent(bar)
	s.AddObject(s.hudBarObj)

	s.hudStatusObj = engine.NewGameObject("hud_status", "HudStatusStrip")
	s.hudStatusObj.EnsureTransform().SetPosition(engine.NewVector3(16, -24, 0))
	strip := engine.NewRenderable2D(0, 180, 4)
	strip.Anchor = engine.AnchorBottomLeft
	strip.Color = engine.NewColor(120, 240, 160, 210)
	strip.ZIndex = 10
	s.hudStatusObj.AddComponent(strip)
	s.AddObject(s.hudStatusObj)

	s.crosshair = engine.NewGameObject("hud_crosshair", "Crosshair")
	s.crosshair.EnsureTransform()
	dot := engine.NewRenderable2D(0, 6, 6)
	dot.Anchor = engine.AnchorCenter
	dot.Color = engine.NewColor(255, 255, 255, 190)
	dot.ZIndex = 20
	s.crosshair.AddComponent(dot)
	s.AddObject(s.crosshair)
}

func (s *KitchenSinkDemoScene) Init() {
	s.BaseScene.Init()
}

func (s *KitchenSinkDemoScene) Update(dt float32) {
	s.BaseScene.Update(dt)

	if s.simulatePhys && s.physicsWorld != nil && dt > 0 {
		s.physicsWorld.StepSimulation(dt)
		rbType := reflect.TypeOf((*spatial.RigidBody)(nil))
		for id, obj := range s.propObjects {
			if obj == nil || !obj.Active || id == "rainbow_cube" {
				continue
			}
			if body, ok := obj.GetComponent(rbType).(*spatial.RigidBody); ok && body != nil && body.BodyType == engine.BodyDynamic && body.BodyID != spatial.InvalidBodyID {
				pos := body.GetPosition()
				if tc := obj.GetTransformComponent(); tc != nil {
					tc.SetPosition(pos)
				}
			}
		}
	}

	if s.autoRotate && s.cubeTransform != nil {
		s.rotDeg += s.rotSpeed * dt
		if s.rotDeg >= 360 {
			s.rotDeg -= 360
		}
		s.cubeTransform.SetRotation(engine.NewVector3(s.rotDeg*0.55, s.rotDeg, 0))
	}
	s.updateCameraPosition()
	s.updateInteractionHover(dt)
}

// interactionCameraPose returns the camera ray and viewport used by hover and
// tap interactions. Keep it in one place so E press/release and Update agree.
func (s *KitchenSinkDemoScene) interactionCameraPose() interaction.CameraPose {
	if s == nil {
		return interaction.CameraPose{}
	}
	pose := interaction.CameraPose{
		Origin:  s.Camera.Position,
		Forward: engine.NewVector3(0, 0, -1),
	}
	dir := engine.NewVector3(
		s.Camera.Target.X-s.Camera.Position.X,
		s.Camera.Target.Y-s.Camera.Position.Y,
		s.Camera.Target.Z-s.Camera.Position.Z,
	)
	length := float32(math.Sqrt(float64(dir.X*dir.X + dir.Y*dir.Y + dir.Z*dir.Z)))
	if length > 1e-6 {
		pose.Forward = engine.NewVector3(dir.X/length, dir.Y/length, dir.Z/length)
	}
	pose.ViewportW, pose.ViewportH = float32(1280), float32(720)
	if s.glCtx != nil {
		if s.glCtx.FramebufferW > 0 {
			pose.ViewportW = float32(s.glCtx.FramebufferW)
		}
		if s.glCtx.FramebufferH > 0 {
			pose.ViewportH = float32(s.glCtx.FramebufferH)
		}
	}
	return pose
}

// updateInteractionHover raycasts from the active camera and applies the
// InteractiveComponent hover highlight to the object under the reticle.
func (s *KitchenSinkDemoScene) updateInteractionHover(dt float32) {
	if s.interactionCtrl == nil || s.Camera.Fovy <= 0 {
		return
	}
	s.interactionCtrl.Update(s.interactionCameraPose(), dt)
}

func (s *KitchenSinkDemoScene) Draw3D() {
	aspect := float32(1280.0 / 720.0)
	if s.glCtx != nil && s.glCtx.FramebufferH > 0 {
		aspect = float32(s.glCtx.FramebufferW) / float32(s.glCtx.FramebufferH)
	}

	proj := mat4Perspective(s.Camera.Fovy, aspect, 0.1, 150.0)
	view := mat4LookAt(s.Camera.Position, s.Camera.Target, s.Camera.Up)
	viewProj := mat4Mul(proj, view)

	if s.tileMapObj != nil {
		if mr := s.tileMapObj.GetMeshRenderable(); mr != nil {
			mr.Visible = s.showTiles
			mr.Wireframe = s.showWireframe
		}
	}
	for _, obj := range s.propObjects {
		if obj != nil {
			if mr := obj.GetMeshRenderable(); mr != nil {
				mr.Wireframe = s.showWireframe
			}
		}
	}
	s.DrawMeshRenderables(viewProj)
}

func (s *KitchenSinkDemoScene) Unload() {
	for _, obj := range s.propObjects {
		if obj != nil {
			if mr := obj.GetMeshRenderable(); mr != nil {
				mr.DisposeGL()
			}
		}
	}
	if s.tileMapObj != nil {
		if mr := s.tileMapObj.GetMeshRenderable(); mr != nil {
			mr.DisposeGL()
		}
	}
	if s.physicsWorld != nil {
		s.physicsWorld.Destroy()
		s.physicsWorld = nil
	}
	s.BaseScene.Unload()
}

func (s *KitchenSinkDemoScene) ResetShowcaseProps() {
	s.rotDeg = 0
	s.lampFractured = false
	rbType := reflect.TypeOf((*spatial.RigidBody)(nil))
	for id, obj := range s.propObjects {
		if obj == nil {
			continue
		}
		home, ok := s.propHome[id]
		if !ok {
			continue
		}
		obj.Active = true
		if tc := obj.GetTransformComponent(); tc != nil {
			tc.SetPosition(home.Position)
			tc.SetRotation(engine.NewVector3(0, 0, 0))
			tc.SetScale(home.Scale)
		}
		if mr := obj.GetMeshRenderable(); mr != nil {
			mr.Visible = true
		}
		if rb, ok := obj.GetComponent(rbType).(*spatial.RigidBody); ok && rb != nil {
			rb.SetPosition(home.Position)
			rb.SetVelocity(engine.NewVector3(0, 0, 0))
		}
	}
}

func (s *KitchenSinkDemoScene) PulseShowcaseProps() {
	rbType := reflect.TypeOf((*spatial.RigidBody)(nil))
	for id, obj := range s.propObjects {
		if obj == nil || !obj.Active || id == "rainbow_cube" {
			continue
		}
		if rb, ok := obj.GetComponent(rbType).(*spatial.RigidBody); ok && rb != nil {
			rb.AddImpulse(engine.NewVector3(0.4, 3.2, -0.3))
		}
	}
}

func (s *KitchenSinkDemoScene) FractureDemoLamp() {
	obj := s.propObjects["lamp_ceramic"]
	if obj == nil || s.lampFractured {
		return
	}
	fcType := reflect.TypeOf((*spatial.FractureComponent)(nil))
	if fc, ok := obj.GetComponent(fcType).(*spatial.FractureComponent); ok && fc != nil {
		pos := obj.GetWorldTransform().Position
		fc.ApplyImpact(40.0, pos, engine.NewVector3(0, 1, 0))
	}
	if mr := obj.GetMeshRenderable(); mr != nil {
		mr.Visible = false
	}
	s.lampFractured = true
}

func (s *KitchenSinkDemoScene) SetCameraPreset(name string) {
	switch name {
	case "overview":
		s.orbitYawDeg = 28
		s.orbitPitchDeg = 28
		s.orbitDistance = 9.5
		s.cameraTarget = engine.NewVector3(0.2, 0.7, 0.0)
	case "props":
		s.orbitYawDeg = 8
		s.orbitPitchDeg = 18
		s.orbitDistance = 5.2
		s.cameraTarget = engine.NewVector3(0.3, 0.7, 0.4)
	case "stairs":
		s.orbitYawDeg = -45
		s.orbitPitchDeg = 24
		s.orbitDistance = 6.5
		s.cameraTarget = engine.NewVector3(2.5, 1.0, -1.5)
	}
	s.updateCameraPosition()
}

func (s *KitchenSinkDemoScene) onCursorMove(x, y float64) {
	if s.glCtx == nil || !s.glCtx.CursorLocked {
		s.hasLastMouse = false
		return
	}
	if !s.hasLastMouse {
		s.lastMouseX = x
		s.lastMouseY = y
		s.hasLastMouse = true
		return
	}
	dx := float32(x - s.lastMouseX)
	dy := float32(y - s.lastMouseY)
	s.lastMouseX = x
	s.lastMouseY = y

	s.orbitYawDeg -= dx * 0.22
	s.orbitPitchDeg += dy * 0.22
	if s.orbitPitchDeg > 80 {
		s.orbitPitchDeg = 80
	} else if s.orbitPitchDeg < -80 {
		s.orbitPitchDeg = -80
	}
}

func (s *KitchenSinkDemoScene) updateCameraPosition() {
	if s.CameraManual {
		return
	}
	yaw := float64(degToRad(s.orbitYawDeg))
	pitch := float64(degToRad(s.orbitPitchDeg))
	d := float64(s.orbitDistance)

	s.Camera.Position = engine.NewVector3(
		s.cameraTarget.X+float32(d*math.Cos(pitch)*math.Sin(yaw)),
		s.cameraTarget.Y+float32(d*math.Sin(pitch)),
		s.cameraTarget.Z+float32(d*math.Cos(pitch)*math.Cos(yaw)),
	)
	s.Camera.Target = s.cameraTarget
	s.Camera.Up = engine.NewVector3(0, 1, 0)
	if s.Camera.Fovy <= 0 {
		s.Camera.Fovy = 50
	}
}

func computeTileMapStats(path string, m3d *tileimporter.WorldMap3D) TileMapStats {
	stats := TileMapStats{
		MapLoaded:  m3d != nil,
		SourcePath: filepath.ToSlash(path),
	}
	if m3d == nil {
		return stats
	}
	stats.TotalTiles = len(m3d.Tiles)
	stats.ColliderCnt = len(m3d.ExportStaticColliderBounds())
	for _, t := range m3d.Tiles {
		if t.HasFlooring {
			stats.FloorCount++
		}
		stats.WallCount += len(t.WallSegments)
		if t.Type == tileimporter.TilePillar {
			stats.PillarCount++
		}
		if t.Type == tileimporter.TileStairs || t.IsStairs {
			stats.StairCount++
		}
	}
	return stats
}

// BuildTileMapGLTFAsset converts a tileimporter.WorldMap3D into an indexed/flat colored GLTFAsset
// renderable by engine.MeshRenderable in OpenGL 3.3 Core without extra shader pipelines.
func BuildTileMapGLTFAsset(m3d *tileimporter.WorldMap3D) *engine.GLTFAsset {
	return tileimporter.BuildGLTFAsset(m3d)
}
