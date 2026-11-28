// Package props includes the data-driven modular lamp assembler.
//
// A lamp is composed of three independent parts:
//   - a body, which owns the sockets and declares which shade/bulb tags fit,
//   - an optional shade, mounted at the body's shade socket,
//   - an optional bulb, mounted at the body's bulb socket and carrying a point light.
//
// Bodies are therefore the compatibility authority: a shade or bulb whose tags
// do not intersect the body's accepted tags is rejected before any GameObject is
// added to the scene.
package props

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// LampLight describes the point light carried by a bulb archetype.
type LampLight struct {
	Color     [3]float32 `json:"color"`
	Intensity float32    `json:"intensity"`
	Range     float32    `json:"range"`
}

// LampBody is the base part of a lamp. Its accepted tag lists determine which
// shades and bulbs can be mounted.
type LampBody struct {
	ID                string     `json:"id"`
	DisplayName       string     `json:"display_name"`
	Model             string     `json:"model"`
	Material          string     `json:"material,omitempty"`
	Tags              []string   `json:"tags,omitempty"`
	AcceptedShadeTags []string   `json:"accepted_shade_tags"`
	AcceptedBulbTags  []string   `json:"accepted_bulb_tags"`
	ShadeSocket       [3]float32 `json:"shade_socket"`
	BulbSocket        [3]float32 `json:"bulb_socket"`
	Mass              float32    `json:"mass,omitempty"`
	Static            bool       `json:"static,omitempty"`
}

// LampPart is a mountable shade or bulb.
type LampPart struct {
	ID          string     `json:"id"`
	DisplayName string     `json:"display_name"`
	Model       string     `json:"model"`
	Material    string     `json:"material,omitempty"`
	Tags        []string   `json:"tags"`
	Scale       [3]float32 `json:"scale,omitempty"`
	Light       *LampLight `json:"light,omitempty"`
}

// LampCatalog is the on-disk lamp part library.
type LampCatalog struct {
	Bodies []LampBody `json:"bodies"`
	Shades []LampPart `json:"shades"`
	Bulbs  []LampPart `json:"bulbs"`
}

// LoadLampCatalog reads and validates a lamp catalog JSON file.
func LoadLampCatalog(path string) (*LampCatalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("lamps: read catalog %q: %w", path, err)
	}
	var cat LampCatalog
	if err := json.Unmarshal(raw, &cat); err != nil {
		return nil, fmt.Errorf("lamps: parse catalog %q: %w", path, err)
	}
	if err := cat.Validate(); err != nil {
		return nil, fmt.Errorf("lamps: invalid catalog %q: %w", path, err)
	}
	return &cat, nil
}

// Validate checks IDs, socket compatibility lists, and bulb light data.
func (c *LampCatalog) Validate() error {
	if c == nil {
		return fmt.Errorf("catalog is nil")
	}
	if len(c.Bodies) == 0 {
		return fmt.Errorf("catalog has no bodies")
	}
	ids := map[string]string{}
	checkID := func(kind, id string) error {
		id = strings.TrimSpace(id)
		if id == "" {
			return fmt.Errorf("%s has an empty id", kind)
		}
		if prev, ok := ids[id]; ok {
			return fmt.Errorf("duplicate id %q (%s and %s)", id, prev, kind)
		}
		ids[id] = kind
		return nil
	}
	for i := range c.Bodies {
		b := &c.Bodies[i]
		if err := checkID("body", b.ID); err != nil {
			return err
		}
		if strings.TrimSpace(b.Model) == "" {
			return fmt.Errorf("body %q has no model", b.ID)
		}
		if len(b.AcceptedShadeTags) == 0 {
			return fmt.Errorf("body %q accepts no shade tags", b.ID)
		}
		if len(b.AcceptedBulbTags) == 0 {
			return fmt.Errorf("body %q accepts no bulb tags", b.ID)
		}
	}
	for i := range c.Shades {
		p := &c.Shades[i]
		if err := checkID("shade", p.ID); err != nil {
			return err
		}
		if strings.TrimSpace(p.Model) == "" || len(p.Tags) == 0 {
			return fmt.Errorf("shade %q needs model and tags", p.ID)
		}
	}
	for i := range c.Bulbs {
		p := &c.Bulbs[i]
		if err := checkID("bulb", p.ID); err != nil {
			return err
		}
		if strings.TrimSpace(p.Model) == "" || len(p.Tags) == 0 {
			return fmt.Errorf("bulb %q needs model and tags", p.ID)
		}
		if p.Light != nil && (p.Light.Intensity < 0 || p.Light.Range < 0) {
			return fmt.Errorf("bulb %q has negative light values", p.ID)
		}
	}
	return nil
}

// Body returns a body by ID.
func (c *LampCatalog) Body(id string) (*LampBody, bool) {
	for i := range c.Bodies {
		if strings.EqualFold(c.Bodies[i].ID, id) {
			return &c.Bodies[i], true
		}
	}
	return nil, false
}

// Shade returns a shade by ID.
func (c *LampCatalog) Shade(id string) (*LampPart, bool) {
	for i := range c.Shades {
		if strings.EqualFold(c.Shades[i].ID, id) {
			return &c.Shades[i], true
		}
	}
	return nil, false
}

// Bulb returns a bulb by ID.
func (c *LampCatalog) Bulb(id string) (*LampPart, bool) {
	for i := range c.Bulbs {
		if strings.EqualFold(c.Bulbs[i].ID, id) {
			return &c.Bulbs[i], true
		}
	}
	return nil, false
}

// AcceptsShade reports whether the body's shade socket accepts the part's tags.
func (b *LampBody) AcceptsShade(p *LampPart) bool {
	return b != nil && p != nil && tagsIntersect(b.AcceptedShadeTags, p.Tags)
}

// AcceptsBulb reports whether the body's bulb socket accepts the part's tags.
func (b *LampBody) AcceptsBulb(p *LampPart) bool {
	return b != nil && p != nil && tagsIntersect(b.AcceptedBulbTags, p.Tags)
}

// LampAssembly is a fully constructed lamp GameObject tree.
type LampAssembly struct {
	Root      *engine.GameObject
	Body      *engine.GameObject
	Shade     *engine.GameObject
	Bulb      *engine.GameObject
	Light     *components.PointLightComponent
	BodySpec  *LampBody
	ShadeSpec *LampPart
	BulbSpec  *LampPart
}

// LampBuildOptions controls where the lamp is placed and which systems receive it.
type LampBuildOptions struct {
	ID        string
	Name      string
	Position  engine.Vector3
	Rotation  engine.Vector3
	Scale     engine.Vector3
	Scene     interface{ AddObject(*engine.GameObject) }
	World     *spatial.PhysicsWorld
	AssetRoot string
}

// Build assembles a lamp from bodyID, optional shadeID, and optional bulbID.
// All parts are validated and loaded before the root is added to the scene, so a
// failed build never leaves a partial lamp behind.
func (c *LampCatalog) Build(bodyID, shadeID, bulbID string, opts LampBuildOptions) (*LampAssembly, error) {
	if c == nil {
		return nil, fmt.Errorf("lamps: catalog is nil")
	}
	body, ok := c.Body(bodyID)
	if !ok {
		return nil, fmt.Errorf("lamps: unknown body %q", bodyID)
	}
	var shade *LampPart
	if strings.TrimSpace(shadeID) != "" {
		shade, ok = c.Shade(shadeID)
		if !ok {
			return nil, fmt.Errorf("lamps: unknown shade %q", shadeID)
		}
		if !body.AcceptsShade(shade) {
			return nil, fmt.Errorf("lamps: body %q does not accept shade %q (accepted tags %v, shade tags %v)",
				body.ID, shade.ID, body.AcceptedShadeTags, shade.Tags)
		}
	}
	var bulb *LampPart
	if strings.TrimSpace(bulbID) != "" {
		bulb, ok = c.Bulb(bulbID)
		if !ok {
			return nil, fmt.Errorf("lamps: unknown bulb %q", bulbID)
		}
		if !body.AcceptsBulb(bulb) {
			return nil, fmt.Errorf("lamps: body %q does not accept bulb %q (accepted tags %v, bulb tags %v)",
				body.ID, bulb.ID, body.AcceptedBulbTags, bulb.Tags)
		}
	}

	id := strings.TrimSpace(opts.ID)
	if id == "" {
		id = body.ID
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = body.DisplayName
	}
	if name == "" {
		name = id
	}
	scale := opts.Scale
	if scale == (engine.Vector3{}) {
		scale = engine.NewVector3(1, 1, 1)
	}

	root := engine.NewGameObject(id, name)
	tc := engine.NewTransformComponent()
	tc.SetPosition(opts.Position)
	tc.SetRotation(opts.Rotation)
	tc.SetScale(scale)
	root.AddComponent(tc)
	bodyMesh, err := newLampMeshComponent(opts.AssetRoot, body.Model)
	if err != nil {
		return nil, fmt.Errorf("lamps: body %q: %w", body.ID, err)
	}
	root.AddComponent(bodyMesh)
	root.AddComponent(engine.NewMeshRenderable())
	if body.Material != "" {
		root.AddComponent(components.NewMaterialComponent(body.Material, nil))
	}
	if opts.World != nil {
		rb := components.NewRigidBodyComponent(opts.World)
		rb.Mass = body.Mass
		rb.Material = body.Material
		rb.ShapeName = "convex_hull"
		if body.Static {
			rb.BodyType = engine.BodyStatic
		}
		root.AddComponent(rb)
	}

	asm := &LampAssembly{Root: root, Body: root, BodySpec: body}

	if shade != nil {
		child, err := buildLampPart(opts.AssetRoot, shade, &body.ShadeSocket, id+"_shade", shade.DisplayName)
		if err != nil {
			return nil, fmt.Errorf("lamps: shade %q: %w", shade.ID, err)
		}
		root.AddChild(child)
		asm.Shade = child
		asm.ShadeSpec = shade
	}

	if bulb != nil {
		child, err := buildLampPart(opts.AssetRoot, bulb, &body.BulbSocket, id+"_bulb", bulb.DisplayName)
		if err != nil {
			return nil, fmt.Errorf("lamps: bulb %q: %w", bulb.ID, err)
		}
		if bulb.Light != nil {
			pl := components.NewPointLightComponent()
			pl.SetColor(bulb.Light.Color[0], bulb.Light.Color[1], bulb.Light.Color[2])
			pl.SetIntensity(bulb.Light.Intensity)
			pl.Range = bulb.Light.Range
			child.AddComponent(pl)
			asm.Light = pl
		}
		root.AddChild(child)
		asm.Bulb = child
		asm.BulbSpec = bulb
	}

	if opts.Scene != nil {
		opts.Scene.AddObject(root)
	}
	return asm, nil
}

func buildLampPart(assetRoot string, part *LampPart, socket *[3]float32, id, fallbackName string) (*engine.GameObject, error) {
	name := strings.TrimSpace(part.DisplayName)
	if name == "" {
		name = fallbackName
	}
	if name == "" {
		name = part.ID
	}
	obj := engine.NewGameObject(id, name)
	tc := engine.NewTransformComponent()
	tc.SetPosition(engine.NewVector3(socket[0], socket[1], socket[2]))
	if part.Scale != ([3]float32{}) {
		tc.SetScale(engine.NewVector3(part.Scale[0], part.Scale[1], part.Scale[2]))
	}
	obj.AddComponent(tc)
	mc, err := newLampMeshComponent(assetRoot, part.Model)
	if err != nil {
		return nil, err
	}
	obj.AddComponent(mc)
	obj.AddComponent(engine.NewMeshRenderable())
	if part.Material != "" {
		obj.AddComponent(components.NewMaterialComponent(part.Material, nil))
	}
	return obj, nil
}

func newLampMeshComponent(assetRoot, model string) (*engine.MeshComponent, error) {
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("empty model path")
	}
	path := model
	if !filepath.IsAbs(path) && assetRoot != "" {
		path = filepath.Join(assetRoot, model)
	}
	mc := engine.NewMeshComponent(path)
	if mc.LoadErr != nil {
		return nil, mc.LoadErr
	}
	return mc, nil
}

func tagsIntersect(a, b []string) bool {
	set := make(map[string]struct{}, len(a))
	for _, tag := range a {
		set[strings.ToLower(strings.TrimSpace(tag))] = struct{}{}
	}
	for _, tag := range b {
		if _, ok := set[strings.ToLower(strings.TrimSpace(tag))]; ok {
			return true
		}
	}
	return false
}

// SortedBodies returns bodies sorted by ID for deterministic UI/listing.
func (c *LampCatalog) SortedBodies() []LampBody {
	out := append([]LampBody(nil), c.Bodies...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
