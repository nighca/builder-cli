package game

import (
	"fmt"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

type Sound struct {
	asset
	game *Project
}

func (s *Sound) Rate() float64              { return num(s.doc.Config["rate"]) }
func (s *Sound) SampleCount() float64       { return num(s.doc.Config["sampleCount"]) }
func (g *Project) sound(r *resource) *Sound { return &Sound{asset{r}, g} }
func (g *Project) Sounds() []*Sound {
	return list(g.sounds, base.Array(g.stage.Config, "builder_soundOrder"), g.sound)
}

func (g *Project) Sound(name string) (*Sound, error) {
	r, ok := g.sounds[name]
	if !ok {
		return nil, fmt.Errorf("sound %q not found", name)
	}
	return g.sound(r), nil
}

// SetName moves the sound and updates animation actions. Script text is unchanged.
func (s *Sound) SetName(name string) error {
	g, r := s.game, s.resource
	old := r.name
	if g.sounds[old] != r {
		return fmt.Errorf("sound %q removed", old)
	}
	if old == name {
		return nil
	}
	if err := g.files.CheckResource("sounds", name); err != nil {
		return err
	}
	dst := base.ResourceDir("sounds", name)
	if g.sounds[name] != nil {
		return fmt.Errorf("%s already exists", dst)
	}
	for key := range g.files.Retained {
		if key == strings.TrimSuffix(dst, "/") || strings.HasPrefix(key, dst) {
			return fmt.Errorf("%s already exists", dst)
		}
	}
	if err := g.checkRemoveIndex("sounds", old); err != nil {
		return err
	}
	oldPath := r.path
	r.name = name
	r.path = dst + base.String(r.doc.Config, "path")
	g.files.Retained[r.path] = r.media
	g.releaseAssets(oldPath)
	g.sounds[name] = r
	delete(g.sounds, old)
	g.updateSoundActions(old, name)
	return nil
}

func (g *Project) updateSoundActions(old, name string) {
	for _, sprite := range g.sprites {
		for _, animation := range base.Object(sprite.doc.Config, "fAnimations") {
			for _, key := range []string{"onPlay", "onStart"} {
				action := base.Object(animation.(object), key)
				if base.String(action, "play") == old {
					if name == "" {
						delete(animation.(object), key)
					} else {
						action["play"] = name
					}
				}
			}
		}
	}
}

func (g *Project) AddSound(name string, file *files.File) (*Sound, error) {
	if g.sounds[name] != nil {
		return nil, fmt.Errorf("duplicate sound %q", name)
	}
	r, err := g.addAsset("sound", name, file)
	if err != nil {
		return nil, err
	}
	g.sounds[name] = r
	return g.sound(r), nil
}

func (g *Project) RemoveSound(name string) error {
	sound, err := g.Sound(name)
	if err != nil {
		return err
	}
	if err := g.checkRemoveIndex("sounds", name); err != nil {
		return err
	}
	g.updateSoundActions(name, "")
	g.removeOrderID("builder_soundOrder", sound.resource)
	delete(g.sounds, name)
	g.releaseAssets(sound.path)
	return nil
}
