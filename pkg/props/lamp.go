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
	"math/rand"
	"os"
	"sort"
	"strings"

	"github.com/SamSoupSauce/project-engine/engine"
	"github.com/SamSoupSauce/project-engine/engine/components"
	"github.com/SamSoupSauce/project-engine/engine/spatial"
)

// LampLight is kept as a compatibility alias for the generic LightSpec.
type LampLight = LightSpec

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
	ID          string      `json:"id"`
	DisplayName string      `json:"display_name"`
	Model       string      `json:"model"`
	Material    string      `json:"material,omitempty"`
	Tags        []string    `json:"tags"`
	Scale       [3]float32  `json:"scale,omitempty"`
	Color       *[3]float32 `json:"color,omitempty"`
	Light       *LampLight  `json:"light,omitempty"`
}

// LampCatalog is the on-disk lamp part library.
type LampCatalog struct {
	Bodies          []LampBody `json:"bodies"`
	Shades          []LampPart `json:"shades"`
	Bulbs           []LampPart `json:"bulbs"`
	ShadeBreakForce float32    `json:"shade_break_force,omitempty"`
	BulbBreakForce  float32    `json:"bulb_break_force,omitempty"`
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
		if err := validatePartColor(p); err != nil {
			return err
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
		if err := validatePartColor(p); err != nil {
			return err
		}
		if p.Light != nil && (p.Light.Intensity < 0 || p.Light.Range < 0) {
			return fmt.Errorf("bulb %q has negative light values", p.ID)
		}
	}
	return nil
}

func validatePartColor(p *LampPart) error {
	if p == nil || p.Color == nil {
		return nil
	}
	for _, c := range *p.Color {
		if c < 0 || c > 1 {
			return fmt.Errorf("part %q color channel %v is outside 0..1", p.ID, c)
		}
	}
	return nil
}

// RandomParts chooses one body and a compatible shade and bulb from the
// catalog using rng. A body with no compatible shade/bulb returns an empty ID
// for that slot, which lets the assembler leave the socket empty.
func (c *LampCatalog) RandomParts(rng *rand.Rand) (bodyID, shadeID, bulbID string) {
	if c == nil || len(c.Bodies) == 0 {
		return "", "", ""
	}
	if rng == nil {
		rng = rand.New(rand.NewSource(1))
	}
	body := &c.Bodies[rng.Intn(len(c.Bodies))]
	bodyID = body.ID
	var shades []*LampPart
	for i := range c.Shades {
		if body.AcceptsShade(&c.Shades[i]) {
			shades = append(shades, &c.Shades[i])
		}
	}
	if len(shades) > 0 {
		shadeID = shades[rng.Intn(len(shades))].ID
	}
	var bulbs []*LampPart
	for i := range c.Bulbs {
		if body.AcceptsBulb(&c.Bulbs[i]) {
			bulbs = append(bulbs, &c.Bulbs[i])
		}
	}
	if len(bulbs) > 0 {
		bulbID = bulbs[rng.Intn(len(bulbs))].ID
	}
	return bodyID, shadeID, bulbID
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
	ID           string
	Name         string
	Position     engine.Vector3
	Rotation     engine.Vector3
	Scale        engine.Vector3
	ShadeTint    *[3]float32
	Scene        interface{ AddObject(*engine.GameObject) }
	World        *spatial.PhysicsWorld
	AssetRoot    string
	ForceDynamic bool
}

// Node converts the lamp catalog into the common modular node structure.
// Bodies are the root pool; shade and bulb are child nodes whose break forces
// are 4 N (shade) and infinite (bulb).
func (c *LampCatalog) Node() *Node {
	if c == nil {
		return nil
	}
	root := &Node{ID: "lamp"}
	for i := range c.Bodies {
		b := &c.Bodies[i]
		root.Pool = append(root.Pool, GameObjectOption{
			ID:       b.ID,
			Name:     b.DisplayName,
			Model:    b.Model,
			Material: b.Material,
			Tags:     b.Tags,
			Mass:     b.Mass,
			Static:   b.Static,
			ChildFilters: map[string][]string{
				"shade": b.AcceptedShadeTags,
				"bulb":  b.AcceptedBulbTags,
			},
			ChildOffsets: map[string][3]float32{
				"shade": b.ShadeSocket,
				"bulb":  b.BulbSocket,
			},
		})
	}
	shadeNode := &Node{ID: "shade"}
	for i := range c.Shades {
		p := &c.Shades[i]
		shadeNode.Pool = append(shadeNode.Pool, GameObjectOption{
			ID:       p.ID,
			Name:     p.DisplayName,
			Model:    p.Model,
			Material: p.Material,
			Tags:     p.Tags,
			Scale:    p.Scale,
			Tint:     p.Color,
		})
	}
	bulbNode := &Node{ID: "bulb"}
	for i := range c.Bulbs {
		p := &c.Bulbs[i]
		bulbNode.Pool = append(bulbNode.Pool, GameObjectOption{
			ID:       p.ID,
			Name:     p.DisplayName,
			Model:    p.Model,
			Material: p.Material,
			Tags:     p.Tags,
			Scale:    p.Scale,
			Light:    p.Light,
		})
	}
	root.Children = []NodeChild{
		{Node: shadeNode, BreakForce: c.shadeBreakForce()},
		{Node: bulbNode, BreakForce: c.bulbBreakForce()},
	}
	return root
}

func (c *LampCatalog) shadeBreakForce() float32 {
	if c != nil && c.ShadeBreakForce != 0 {
		return c.ShadeBreakForce
	}
	return 4.0
}

func (c *LampCatalog) bulbBreakForce() float32 {
	if c != nil && c.BulbBreakForce != 0 {
		return c.BulbBreakForce
	}
	return InfiniteBreakForce
}

// Build assembles a lamp through the shared modular Node assembler. Explicit
// part IDs are pinned; an empty shadeID or bulbID deliberately skips that node.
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

	pins := map[string]string{"lamp": body.ID}
	skip := map[string]bool{}
	if shade != nil {
		pins["shade"] = shade.ID
	} else {
		skip["shade"] = true
	}
	if bulb != nil {
		pins["bulb"] = bulb.ID
	} else {
		skip["bulb"] = true
	}

	asm, err := Assemble(c.Node(), ModularBuildOptions{
		ID:           opts.ID,
		Name:         opts.Name,
		Position:     opts.Position,
		Rotation:     opts.Rotation,
		Scale:        opts.Scale,
		Scene:        opts.Scene,
		World:        opts.World,
		AssetRoot:    opts.AssetRoot,
		ForceDynamic: opts.ForceDynamic,
		Pins:         pins,
		SkipNodes:    skip,
	})
	if err != nil {
		return nil, err
	}
	out := &LampAssembly{
		Root:      asm.Root,
		Body:      asm.ByNode["lamp"],
		Shade:     asm.ByNode["shade"],
		Bulb:      asm.ByNode["bulb"],
		BodySpec:  body,
		ShadeSpec: shade,
		BulbSpec:  bulb,
	}
	if opts.ShadeTint != nil && out.Shade != nil {
		setObjectTint(out.Shade, *opts.ShadeTint)
	}
	if out.Bulb != nil {
		for _, c := range out.Bulb.Components {
			if pl, ok := c.(*components.PointLightComponent); ok {
				out.Light = pl
				break
			}
		}
	}
	return out, nil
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
