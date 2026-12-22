package game

import (
	"fmt"
	"slices"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Size is measured in logical units. A nil size means the dimensions are implicit.
type Size struct{ Width, Height float64 }

func size(cfg object) *Size {
	if _, ok := cfg["width"]; !ok {
		return nil
	}
	return &Size{num(cfg["width"]), num(cfg["height"])}
}

// Stage provides access to a game's stage configuration and script.
type Stage struct {
	g         *Project
	doc       base.Document
	backdrops []*Backdrop
	monitors  map[string]*Monitor
}

func newStage(g *Project, doc base.Document) *Stage {
	s := &Stage{g: g, doc: doc, monitors: make(map[string]*Monitor)}
	items := base.Array(doc.Config, "backdrops")
	s.backdrops = make([]*Backdrop, 0, len(items))
	for _, item := range items {
		s.backdrops = append(s.backdrops, &Backdrop{picture(g.files, "assets/", item.(object))})
	}
	for _, entry := range base.Array(doc.Config, "zorder") {
		if cfg, ok := entry.(object); ok {
			m := &Monitor{cfg}
			s.monitors[m.Name()] = m
		}
	}
	return s
}

func (g *Project) Stage() *Stage { return g.stage }

func (s *Stage) Script() string              { return s.g.files.Text(stageScript) }
func (s *Stage) SetScript(code string) error { return s.g.files.SetText(stageScript, code) }

func (s *Stage) Viewport() *Size      { return size(base.Object(s.doc.Config, "run")) }
func (s *Stage) MapSize() *Size       { return size(base.Object(s.doc.Config, "map")) }
func (s *Stage) MapMode() string      { return base.String(base.Object(s.doc.Config, "map"), "mode") }
func (s *Stage) CameraTarget() string { return base.String(base.Object(s.doc.Config, "camera"), "on") }
func (s *Stage) TilemapPath() string  { return base.String(s.doc.Config, "tilemapPath") }
func (s *Stage) Backdrops() []*Backdrop {
	return slices.Clone(s.backdrops)
}

// Layer identifies one sprite or monitor in drawing order.
type Layer struct {
	Name      string
	IsMonitor bool
}

func (s *Stage) DrawingOrder() []Layer {
	var order []Layer
	for _, v := range base.Array(s.doc.Config, "zorder") {
		if name, ok := v.(string); ok {
			order = append(order, Layer{Name: name})
		} else {
			order = append(order, Layer{Name: base.String(v.(object), "name"), IsMonitor: true})
		}
	}
	return order
}

func (s *Stage) SetViewport(v *Size) error { return s.setSize("run", v) }
func (s *Stage) SetMapSize(v *Size) error  { return s.setSize("map", v) }

func (s *Stage) setSize(key string, v *Size) error {
	cfg := base.Object(s.doc.Config, key)
	old := size(cfg)
	if v == nil {
		if old != nil {
			delete(cfg, "width")
			delete(cfg, "height")
			s.doc.OmitEmpty(key)
		}
		return nil
	}
	if !finite(v.Width) || !finite(v.Height) {
		return fmt.Errorf("non-finite %s dimensions", key)
	}
	if cfg == nil {
		cfg = object{}
		s.doc.Config[key] = cfg
	}
	if old == nil || old.Width != v.Width {
		cfg["width"] = v.Width
	}
	if old == nil || old.Height != v.Height {
		cfg["height"] = v.Height
	}
	return nil
}

func (s *Stage) setOption(section, key, value string) {
	cfg := base.Object(s.doc.Config, section)
	if base.String(cfg, key) == value {
		return
	}
	if value == "" {
		delete(cfg, key)
		s.doc.OmitEmpty(section)
		return
	}
	if cfg == nil {
		cfg = object{}
		s.doc.Config[section] = cfg
	}
	cfg[key] = value
}

func (s *Stage) SetCameraTarget(name string) error {
	if name != "" && s.g.sprites[name] == nil {
		return fmt.Errorf("unknown sprite %q", name)
	}
	s.setOption("camera", "on", name)
	return nil
}

func (s *Stage) SetMapMode(mode string) error {
	switch mode {
	case "", "repeat", "actualSize", "fillRatio":
		s.setOption("map", "mode", mode)
		return nil
	}
	return fmt.Errorf("invalid map mode %q", mode)
}

// SetTilemapPath selects an existing map relative to assets/. Clearing the
// reference leaves the map and its associated files in the project.
func (s *Stage) SetTilemapPath(tile string) error {
	if tile == s.TilemapPath() {
		return nil
	}
	if tile == "" {
		delete(s.doc.Config, "tilemapPath")
		return nil
	}
	if !base.ValidPath(tile) || s.g.files.Retained["assets/"+tilemapFile(tile)] == nil {
		return fmt.Errorf("invalid or missing tilemap %q", tile)
	}
	s.doc.Config["tilemapPath"] = tile
	return nil
}
