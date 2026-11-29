// Package props defines the shared recursive node format used by modular props.
//
// A Node is a slot in a modular prop. Its Pool holds GameObject templates that
// can fill the slot; an empty Pool means the slot intentionally summons no
// object. Children are Nodes of the same type. Every child link carries a
// BreakForce: -1 means an unbreakable link, while a non-negative value is the
// force required to detach that child.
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

// InfiniteBreakForce marks a child link that cannot be broken.
const InfiniteBreakForce float32 = -1

// LightSpec describes an optional point light carried by a GameObject option.
type LightSpec struct {
	Color     [3]float32 `json:"color"`
	Intensity float32    `json:"intensity"`
	Range     float32    `json:"range"`
}

// GameObjectOption is one possible GameObject template for a Node pool.
// Model and Material are applied when the option is instantiated; Light adds a
// PointLightComponent to that object. ChildFilters and ChildOffsets let a
// selected option constrain and position its child Nodes.
type GameObjectOption struct {
	ID           string                `json:"id"`
	Name         string                `json:"name,omitempty"`
	Model        string                `json:"model,omitempty"`
	Material     string                `json:"material,omitempty"`
	Tags         []string              `json:"tags,omitempty"`
	Scale        [3]float32            `json:"scale,omitempty"`
	Mass         float32               `json:"mass,omitempty"`
	Static       bool                  `json:"static,omitempty"`
	Tint         *[3]float32           `json:"tint,omitempty"`
	Light        *LightSpec            `json:"light,omitempty"`
	Weight       float64               `json:"weight,omitempty"`
	ChildFilters map[string][]string   `json:"child_filters,omitempty"`
	ChildOffsets map[string][3]float32 `json:"child_offsets,omitempty"`
}

// NodeChild links a child Node to its parent. BreakForce is interpreted in the
// same force units as Jolt joints; InfiniteBreakForce (-1) disables breaking.
type NodeChild struct {
	Node       *Node   `json:"node"`
	BreakForce float32 `json:"break_force"`
}

// Node is the common recursive slot type for modular props.
type Node struct {
	ID       string             `json:"id"`
	Pool     []GameObjectOption `json:"pool,omitempty"`
	Children []NodeChild        `json:"children,omitempty"`
}

// LoadNode reads a modular Node tree from JSON and validates it.
func LoadNode(path string) (*Node, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("modular: read %q: %w", path, err)
	}
	var n Node
	if err := json.Unmarshal(raw, &n); err != nil {
		return nil, fmt.Errorf("modular: parse %q: %w", path, err)
	}
	if err := n.Validate(); err != nil {
		return nil, fmt.Errorf("modular: invalid %q: %w", path, err)
	}
	return &n, nil
}

// Validate checks IDs, break forces, weights, and cycles.
func (n *Node) Validate() error {
	if n == nil {
		return fmt.Errorf("node is nil")
	}
	seen := map[*Node]bool{}
	ids := map[string]bool{}
	var visit func(*Node, string) error
	visit = func(node *Node, path string) error {
		if node == nil {
			return fmt.Errorf("%s: nil child node", path)
		}
		if seen[node] {
			return fmt.Errorf("%s: cycle detected at node %q", path, node.ID)
		}
		seen[node] = true
		id := strings.TrimSpace(node.ID)
		if id == "" {
			return fmt.Errorf("%s: node has empty id", path)
		}
		if ids[id] {
			return fmt.Errorf("%s: duplicate node id %q", path, id)
		}
		ids[id] = true
		optionIDs := map[string]bool{}
		for i := range node.Pool {
			opt := &node.Pool[i]
			if strings.TrimSpace(opt.ID) == "" {
				return fmt.Errorf("%s: option %d has empty id", path, i)
			}
			if optionIDs[opt.ID] {
				return fmt.Errorf("%s: duplicate option id %q in node %q", path, opt.ID, id)
			}
			optionIDs[opt.ID] = true
			if opt.Weight < 0 {
				return fmt.Errorf("%s: option %q has negative weight", path, opt.ID)
			}
		}
		for i := range node.Children {
			child := &node.Children[i]
			if child.Node == nil {
				return fmt.Errorf("%s: child %d is nil", path, i)
			}
			if child.BreakForce != InfiniteBreakForce && child.BreakForce < 0 {
				return fmt.Errorf("%s: child %q has invalid break force %v (use -1 for infinite)", path, child.Node.ID, child.BreakForce)
			}
			if err := visit(child.Node, path+"/"+child.Node.ID); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(n, "root")
}

// Select chooses a weighted option for this node using seed. It returns nil for
// an empty pool. A zero weight is treated as the default weight 1.
func (n *Node) Select(seed int64) *GameObjectOption {
	if n == nil || len(n.Pool) == 0 {
		return nil
	}
	total := 0.0
	for i := range n.Pool {
		w := n.Pool[i].Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	if total <= 0 {
		return nil
	}
	rng := rand.New(rand.NewSource(seed))
	roll := rng.Float64() * total
	for i := range n.Pool {
		w := n.Pool[i].Weight
		if w <= 0 {
			w = 1
		}
		if roll < w {
			return &n.Pool[i]
		}
		roll -= w
	}
	return &n.Pool[len(n.Pool)-1]
}

// BreakableNodeComponent records the break threshold for an assembled child.
// It is intentionally data-only; a physics joint can consume it later.
type BreakableNodeComponent struct {
	Owner        *engine.GameObject
	NodeID       string
	ParentNodeID string
	Parent       *engine.GameObject
	BreakForce   float32
}

// Init implements engine.Component.
func (b *BreakableNodeComponent) Init(owner *engine.GameObject) { b.Owner = owner }

// Update implements engine.Component.
func (b *BreakableNodeComponent) Update(_ float32) {}

// Destroy implements engine.Component.
func (b *BreakableNodeComponent) Destroy() { b.Owner = nil; b.Parent = nil }

// Infinite reports whether this child link is unbreakable.
func (b *BreakableNodeComponent) Infinite() bool {
	return b == nil || b.BreakForce == InfiniteBreakForce
}

// ModularBuildOptions configures one generic assembly.
type ModularBuildOptions struct {
	ID           string
	Name         string
	Position     engine.Vector3
	Rotation     engine.Vector3
	Scale        engine.Vector3
	Scene        interface{ AddObject(*engine.GameObject) }
	World        *spatial.PhysicsWorld
	AssetRoot    string
	Seed         int64
	Pins         map[string]string
	SkipNodes    map[string]bool
	ForceDynamic bool
}

// ModularAssembly is the result of a generic assembly.
type ModularAssembly struct {
	Root     *engine.GameObject
	Objects  []*engine.GameObject
	ByNode   map[string]*engine.GameObject
	TopLevel []*engine.GameObject
}

// Assemble instantiates a Node tree. It validates and builds every requested
// model before adding anything to the scene, so errors leave no partial prop.
func Assemble(root *Node, opts ModularBuildOptions) (*ModularAssembly, error) {
	if root == nil {
		return nil, fmt.Errorf("modular: root node is nil")
	}
	if err := root.Validate(); err != nil {
		return nil, err
	}
	rng := rand.New(rand.NewSource(opts.Seed))
	asm := &ModularAssembly{ByNode: map[string]*engine.GameObject{}}
	rootObj, err := assembleNode(root, nil, "", 0, nil, opts, rng, asm)
	if err != nil {
		return nil, err
	}
	asm.Root = rootObj
	if opts.Scene != nil {
		if rootObj != nil {
			opts.Scene.AddObject(rootObj)
		} else {
			for _, obj := range asm.TopLevel {
				opts.Scene.AddObject(obj)
			}
		}
	}
	return asm, nil
}

func assembleNode(node *Node, parent *engine.GameObject, parentNodeID string, breakForce float32, parentOption *GameObjectOption, opts ModularBuildOptions, rng *rand.Rand, asm *ModularAssembly) (*engine.GameObject, error) {
	if node == nil {
		return nil, nil
	}
	option, err := chooseOption(node, parentOption, opts, rng)
	if err != nil {
		return nil, err
	}
	var obj *engine.GameObject
	if option != nil {
		id := opts.ID
		if id == "" {
			id = option.ID
		}
		if parent != nil {
			id = parent.ID + "_" + node.ID
			if option.ID != "" {
				id += "_" + option.ID
			}
		}
		if asm.ByNode[node.ID] != nil {
			id += "_" + option.ID
		}
		obj, err = buildOptionObject(node, option, id, parent, parentNodeID, breakForce, parentOption, opts)
		if err != nil {
			return nil, err
		}
		asm.Objects = append(asm.Objects, obj)
		asm.ByNode[node.ID] = obj
		if parent == nil {
			asm.TopLevel = append(asm.TopLevel, obj)
		} else {
			parent.AddChild(obj)
		}
	}

	sort.SliceStable(node.Children, func(i, j int) bool {
		return node.Children[i].Node.ID < node.Children[j].Node.ID
	})
	for i := range node.Children {
		child := &node.Children[i]
		if _, err := assembleNode(child.Node, obj, node.ID, child.BreakForce, option, opts, rng, asm); err != nil {
			return nil, err
		}
	}
	return obj, nil
}

func chooseOption(node *Node, parentOption *GameObjectOption, opts ModularBuildOptions, rng *rand.Rand) (*GameObjectOption, error) {
	if opts.SkipNodes != nil && opts.SkipNodes[node.ID] {
		return nil, nil
	}
	pool := node.Pool
	if parentOption != nil && len(pool) > 0 {
		if accepted, ok := parentOption.ChildFilters[node.ID]; ok {
			pool = filterOptionsByTags(pool, accepted)
		}
	}
	if pin, ok := opts.Pins[node.ID]; ok {
		for i := range pool {
			if strings.EqualFold(pool[i].ID, pin) {
				return &pool[i], nil
			}
		}
		return nil, fmt.Errorf("modular: node %q has no option %q", node.ID, pin)
	}
	if len(pool) == 0 {
		return nil, nil
	}
	total := 0.0
	for i := range pool {
		w := pool[i].Weight
		if w <= 0 {
			w = 1
		}
		total += w
	}
	roll := rng.Float64() * total
	for i := range pool {
		w := pool[i].Weight
		if w <= 0 {
			w = 1
		}
		if roll < w {
			return &pool[i], nil
		}
		roll -= w
	}
	return &pool[len(pool)-1], nil
}

func filterOptionsByTags(pool []GameObjectOption, accepted []string) []GameObjectOption {
	out := make([]GameObjectOption, 0, len(pool))
	for _, opt := range pool {
		if tagsIntersect(accepted, opt.Tags) {
			out = append(out, opt)
		}
	}
	return out
}

func buildOptionObject(node *Node, option *GameObjectOption, id string, parent *engine.GameObject, parentNodeID string, breakForce float32, parentOption *GameObjectOption, opts ModularBuildOptions) (*engine.GameObject, error) {
	name := strings.TrimSpace(option.Name)
	if name == "" {
		name = option.ID
	}
	if name == "" {
		name = id
	}
	obj := engine.NewGameObject(id, name)
	tc := engine.NewTransformComponent()
	if opts.Position != (engine.Vector3{}) || parent == nil {
		tc.SetPosition(opts.Position)
	}
	if opts.Rotation != (engine.Vector3{}) {
		tc.SetRotation(opts.Rotation)
	}
	if option.Scale != ([3]float32{}) {
		tc.SetScale(engine.NewVector3(option.Scale[0], option.Scale[1], option.Scale[2]))
	} else if opts.Scale != (engine.Vector3{}) {
		tc.SetScale(opts.Scale)
	}
	if parent != nil && parentOption != nil {
		if v, ok := parentOption.ChildOffsets[node.ID]; ok {
			tc.SetPosition(engine.NewVector3(v[0], v[1], v[2]))
		}
	}
	obj.AddComponent(tc)

	if option.Model != "" {
		path := option.Model
		if opts.AssetRoot != "" {
			path = joinAssetRoot(opts.AssetRoot, path)
		}
		mc := engine.NewMeshComponent(path)
		if mc.LoadErr != nil {
			return nil, fmt.Errorf("modular: node %q option %q model: %w", node.ID, option.ID, mc.LoadErr)
		}
		obj.AddComponent(mc)
		obj.AddComponent(engine.NewMeshRenderable())
	}
	if option.Material != "" {
		obj.AddComponent(components.NewMaterialComponent(option.Material, nil))
	}
	if option.Tint != nil {
		setObjectTint(obj, *option.Tint)
	}
	if option.Light != nil {
		pl := components.NewPointLightComponent()
		pl.SetColor(option.Light.Color[0], option.Light.Color[1], option.Light.Color[2])
		pl.SetIntensity(option.Light.Intensity)
		pl.Range = option.Light.Range
		obj.AddComponent(pl)
	}
	if opts.World != nil && (option.Mass > 0 || option.Static) {
		rb := components.NewRigidBodyComponent(opts.World)
		rb.Mass = option.Mass
		rb.Material = option.Material
		rb.ShapeName = "convex_hull"
		if option.Static {
			if opts.ForceDynamic {
				rb.BodyType = engine.BodyDynamic
			} else {
				rb.BodyType = engine.BodyStatic
			}
		}
		obj.AddComponent(rb)
	}
	if parent != nil {
		bc := &BreakableNodeComponent{
			NodeID:       node.ID,
			ParentNodeID: parentNodeID,
			Parent:       parent,
			BreakForce:   breakForce,
		}
		obj.AddComponent(bc)
	}
	return obj, nil
}

func joinAssetRoot(root, model string) string {
	if model == "" || strings.HasPrefix(model, "/") || (len(model) > 1 && model[1] == ':') {
		return model
	}
	return strings.TrimRight(root, "/\\") + "/" + strings.TrimLeft(model, "/\\")
}

func setObjectTint(obj *engine.GameObject, tint [3]float32) {
	if obj == nil {
		return
	}
	for _, c := range obj.Components {
		if mc, ok := c.(*components.MaterialComponent); ok && mc != nil {
			mc.SetTint(tint[0], tint[1], tint[2])
			return
		}
	}
	mc := components.NewMaterialComponent("default", nil)
	mc.SetTint(tint[0], tint[1], tint[2])
	obj.AddComponent(mc)
}
