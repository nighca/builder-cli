package game

import (
	"fmt"
	"slices"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Monitor displays a property of the stage (empty target) or a sprite.
type Monitor struct{ cfg object }

func (m *Monitor) Name() string      { return base.String(m.cfg, "name") }
func (m *Monitor) BuilderID() string { return base.String(m.cfg, "builder_id") }
func (m *Monitor) Target() string    { return base.String(m.cfg, "target") }
func (m *Monitor) Property() string  { return base.String(m.cfg, "val") }

func (s *Stage) Monitors() []*Monitor {
	var out []*Monitor
	for _, v := range base.Array(s.cfg, "zorder") {
		if cfg, ok := v.(object); ok {
			out = append(out, &Monitor{cfg})
		}
	}
	return out
}

func (s *Stage) monitorIndex(name string) int {
	return slices.IndexFunc(base.Array(s.cfg, "zorder"), func(v any) bool {
		cfg, ok := v.(object)
		return ok && base.String(cfg, "name") == name
	})
}

func (s *Stage) Monitor(name string) (*Monitor, error) {
	i := s.monitorIndex(name)
	if i < 0 {
		return nil, fmt.Errorf("monitor %q not found", name)
	}
	return &Monitor{base.Array(s.cfg, "zorder")[i].(object)}, nil
}

// AddMonitor creates a visible normal monitor at (0, 0) with name as its label.
func (s *Stage) AddMonitor(name, target, property string) (*Monitor, error) {
	if !validName(name) || s.monitorIndex(name) >= 0 {
		return nil, fmt.Errorf("invalid or duplicate monitor %q", name)
	}
	if target != "" && s.g.sprites[target] == nil {
		return nil, fmt.Errorf("unknown sprite %q", target)
	}
	if !validName(property) {
		return nil, fmt.Errorf("invalid monitor property %q", property)
	}
	cfg := object{
		"type": "monitor", "name": name, "target": target, "val": property,
		"label": name, "visible": true, "mode": 1, "x": 0, "y": 0,
	}
	s.cfg["zorder"] = append(base.Array(s.cfg, "zorder"), cfg)
	return &Monitor{cfg}, nil
}

func (s *Stage) RemoveMonitor(name string) error {
	i := s.monitorIndex(name)
	if i < 0 {
		return fmt.Errorf("monitor %q not found", name)
	}
	s.cfg["zorder"] = slices.Delete(base.Array(s.cfg, "zorder"), i, i+1)
	s.g.stage.OmitEmpty("zorder")
	return nil
}
