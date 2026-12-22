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
	for _, v := range base.Array(s.doc.Config, "zorder") {
		if cfg, ok := v.(object); ok {
			out = append(out, s.monitors[base.String(cfg, "name")])
		}
	}
	return out
}

func (s *Stage) Monitor(name string) (*Monitor, error) {
	m := s.monitors[name]
	if m == nil {
		return nil, fmt.Errorf("monitor %q not found", name)
	}
	return m, nil
}

// AddMonitor creates a visible normal monitor at (0, 0) with name as its label.
func (s *Stage) AddMonitor(name, target, property string) (*Monitor, error) {
	if !validName(name) || s.monitors[name] != nil {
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
	s.doc.Config["zorder"] = append(base.Array(s.doc.Config, "zorder"), cfg)
	m := &Monitor{cfg}
	s.monitors[name] = m
	return m, nil
}

func (s *Stage) RemoveMonitor(name string) error {
	if _, err := s.Monitor(name); err != nil {
		return err
	}
	delete(s.monitors, name)
	s.doc.Config["zorder"] = slices.DeleteFunc(base.Array(s.doc.Config, "zorder"), func(v any) bool {
		cfg, ok := v.(object)
		return ok && base.String(cfg, "name") == name
	})
	s.doc.OmitEmpty("zorder")
	return nil
}
