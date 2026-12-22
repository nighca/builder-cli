package game

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"slices"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

func (g *Project) Sprite(name string) (*Sprite, error) {
	r, ok := g.sprites[name]
	if !ok {
		return nil, fmt.Errorf("sprite %q not found", name)
	}
	return r, nil
}

// Sprite owns its costumes and animations.
type Sprite struct {
	g *Project
	resource
	costumes   []*Costume
	animations map[string]*Animation
}

func (g *Project) loadSprite(name string, doc base.Document) error {
	file := g.files.FullPath(base.ResourceDir("sprites", name) + indexFile)
	if err := checkNumbers(file, "game/sprite", doc.Config); err != nil {
		return err
	}
	if !validSprite(name) {
		return base.Problem(file, "", "invalid sprite name %q", name)
	}
	g.sprites[name] = newSprite(g, name, doc)
	return nil
}

func newSprite(g *Project, name string, doc base.Document) *Sprite {
	s := &Sprite{g: g, resource: resource{name: name, doc: doc}, animations: make(map[string]*Animation)}
	dir := base.ResourceDir("sprites", name)
	items := base.Array(doc.Config, "costumes")
	s.costumes = make([]*Costume, 0, len(items))
	for _, item := range items {
		s.costumes = append(s.costumes, &Costume{picture(g.files, dir, item.(object))})
	}
	for key, item := range base.Object(doc.Config, "fAnimations") {
		s.animations[key] = &Animation{name: key, cfg: item.(object)}
	}
	return s
}

func (s *Sprite) Script() string {
	if s.checkAttached() != nil {
		return ""
	}
	return s.g.files.Text(spriteScript(s.name))
}
func (s *Sprite) SetScript(code string) error {
	if err := s.checkAttached(); err != nil {
		return err
	}
	return s.g.files.SetText(spriteScript(s.name), code)
}

func num(v any) float64 {
	switch n := v.(type) {
	case json.Number:
		f, _ := n.Float64()
		return f
	case float64:
		return n
	default:
		return 0
	}
}

func (s *Sprite) Position() (x, y float64) { return num(s.doc.Config["x"]), num(s.doc.Config["y"]) }

// SetPosition sets world coordinates, leaving absent zero-valued axes untouched.
func (s *Sprite) SetPosition(x, y float64) error {
	if err := s.checkAttached(); err != nil {
		return err
	}
	if !finite(x) || !finite(y) {
		return fmt.Errorf("non-finite position for %s", s.name)
	}
	ox, oy := s.Position()
	if x != ox {
		s.doc.Config["x"] = x
	}
	if y != oy {
		s.doc.Config["y"] = y
	}
	return nil
}

func finite(n float64) bool { return !math.IsInf(n, 0) && !math.IsNaN(n) }

// SetCollision replaces the collider with dimensions or polygon vertices in SPX order.
func (s *Sprite) SetCollision(shape string, params ...float64) error {
	if err := s.checkAttached(); err != nil {
		return err
	}
	arity, ok := map[string]int{"none": 0, "auto": 0, "circle": 1, "rect": 2, "capsule": 2, "polygon": -1}[shape]
	if !ok || arity >= 0 && len(params) != arity || arity < 0 && (len(params) < 6 || len(params)%2 != 0) {
		return fmt.Errorf("invalid %s collider with %d parameters", shape, len(params))
	}
	values := make([]any, len(params))
	for i, n := range params {
		if !finite(n) || arity > 0 && n <= 0 {
			return fmt.Errorf("invalid %s parameter %d", shape, i)
		}
		values[i] = n
	}
	if old, values := s.Collision(); old == shape && slices.Equal(values, params) {
		return nil
	}
	s.doc.Config["collisionShapeType"] = shape
	s.doc.Config["collisionShapeParams"] = values
	return nil
}

func (s *Sprite) PhysicsMode() string { return cmp.Or(base.String(s.doc.Config, "physicsMode"), "no") }
func (s *Sprite) CollisionPivot() (x, y float64) {
	pivot := base.Object(s.doc.Config, "collisionPivot")
	return num(pivot["x"]), num(pivot["y"])
}

func (s *Sprite) RotationStyle() string {
	return cmp.Or(base.String(s.doc.Config, "rotationStyle"), "normal")
}

func (s *Sprite) Collision() (shape string, params []float64) {
	for _, n := range base.Array(s.doc.Config, "collisionShapeParams") {
		params = append(params, num(n))
	}
	return cmp.Or(base.String(s.doc.Config, "collisionShapeType"), "none"), params
}

func (s *Sprite) Costumes() []*Costume {
	if s.checkAttached() != nil {
		return nil
	}
	return slices.Clone(s.costumes)
}

func (g *Project) Sprites() []*Sprite {
	return list(g.sprites, base.Array(g.stage.doc.Config, "builder_spriteOrder"))
}

func (s *Sprite) checkAttached() error {
	if s.g.sprites[s.name] != s {
		return fmt.Errorf("sprite %q removed", s.name)
	}
	return nil
}

func (g *Project) AddSprite(name string) (*Sprite, error) {
	if !validSprite(name) || g.sprites[name] != nil {
		return nil, fmt.Errorf("invalid or duplicate sprite %q", name)
	}
	if err := g.files.CheckResource("sprites", name); err != nil {
		return nil, err
	}
	if err := g.files.CheckAvailable(spriteScript(name)); err != nil {
		return nil, err
	}
	r := newSprite(g, name, base.NewDocument("game/sprite", object{}))
	g.sprites[name] = r
	g.stage.doc.Config["zorder"] = append(base.Array(g.stage.doc.Config, "zorder"), name)
	return r, nil
}

// RemoveSprite removes its script, costumes and drawing references. A monitor
// must be removed explicitly before its target can be deleted.
func (g *Project) RemoveSprite(name string) error {
	sprite, err := g.Sprite(name)
	if err != nil {
		return err
	}
	if err := g.checkRemoveIndex("sprites", name); err != nil {
		return err
	}
	stage := g.Stage()
	for _, m := range stage.Monitors() {
		if m.Target() == name {
			return fmt.Errorf("sprite %q is used by monitor %q", name, m.Name())
		}
	}
	if stage.CameraTarget() == name {
		stage.setOption("camera", "on", "")
	}
	removeString(g.stage.doc.Config, "zorder", name)
	g.stage.doc.OmitEmpty("zorder")
	g.removeOrderID("builder_spriteOrder", sprite)
	g.files.RemoveText(spriteScript(name))
	var paths []string
	for _, c := range sprite.costumes {
		paths = append(paths, c.path)
	}
	delete(g.sprites, name)
	g.releaseAssets(paths...)
	return nil
}
