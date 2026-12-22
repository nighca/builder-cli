package game

import (
	"cmp"
	"fmt"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Animation reads the current costume range and sound actions of a sprite animation.
type Animation struct {
	name string
	cfg  object
}

func (a *Animation) Name() string         { return a.name }
func (a *Animation) BuilderID() string    { return base.String(a.cfg, "builder_id") }
func (a *Animation) FrameFrom() string    { return base.String(a.cfg, "frameFrom") }
func (a *Animation) FrameTo() string      { return base.String(a.cfg, "frameTo") }
func (a *Animation) FrameFPS() float64    { return cmp.Or(num(a.cfg["frameFps"]), 25.0) }
func (a *Animation) OnStartSound() string { return base.String(base.Object(a.cfg, "onStart"), "play") }
func (a *Animation) OnPlaySound() string  { return base.String(base.Object(a.cfg, "onPlay"), "play") }

// Animations returns the sprite's animations in name order.
func (s *Sprite) Animations() []*Animation {
	return base.ByName(s.animations)
}

func (s *Sprite) Animation(name string) (*Animation, error) {
	a := s.animations[name]
	if a == nil {
		return nil, fmt.Errorf("animation %q not found", name)
	}
	return a, nil
}

func (s *Sprite) AddAnimation(name, frameFrom, frameTo string) (*Animation, error) {
	if err := s.checkAttached(); err != nil {
		return nil, err
	}
	records := base.Object(s.doc.Config, "fAnimations")
	if !validName(name) || s.animations[name] != nil {
		return nil, fmt.Errorf("invalid or duplicate animation %q", name)
	}
	for _, frame := range []string{frameFrom, frameTo} {
		if pictureIndex(s.doc.Config, "costumes", frame) < 0 {
			return nil, fmt.Errorf("missing costume %q", frame)
		}
	}
	if records == nil {
		records = object{}
		s.doc.Config["fAnimations"] = records
	}
	a := &Animation{name: name, cfg: object{"frameFrom": frameFrom, "frameTo": frameTo}}
	records[name] = a.cfg
	s.animations[name] = a
	return a, nil
}

func (s *Sprite) RemoveAnimation(name string) error {
	if err := s.checkAttached(); err != nil {
		return err
	}
	if _, err := s.Animation(name); err != nil {
		return err
	}
	cfg := s.doc.Config
	delete(s.animations, name)
	delete(base.Object(cfg, "fAnimations"), name)
	s.doc.OmitEmpty("fAnimations")
	if cfg["defaultAnimation"] == name {
		delete(cfg, "defaultAnimation")
	}
	bindings := base.Object(cfg, "animBindings")
	for key, v := range bindings {
		if v == name {
			delete(bindings, key)
		}
	}
	return nil
}
