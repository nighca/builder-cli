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

func (s *Sound) Rate() float64        { return num(s.doc.Config["rate"]) }
func (s *Sound) SampleCount() float64 { return num(s.doc.Config["sampleCount"]) }

func (g *Project) loadSound(name string, doc base.Document) error {
	file := g.files.FullPath(base.ResourceDir("sounds", name) + indexFile)
	if err := checkNumbers(file, "game/sound", doc.Config); err != nil {
		return err
	}
	a, err := g.loadAsset("sounds", name, doc, base.String(doc.Config, "path"))
	if err != nil {
		return err
	}
	g.sounds[name] = &Sound{a, g}
	return nil
}

func (g *Project) Sounds() []*Sound {
	return list(g.sounds, base.Array(g.stage.doc.Config, "builder_soundOrder"))
}

func (g *Project) Sound(name string) (*Sound, error) {
	r, ok := g.sounds[name]
	if !ok {
		return nil, fmt.Errorf("sound %q not found", name)
	}
	return r, nil
}

// SetName moves the sound and updates animation actions. Script text is unchanged.
func (s *Sound) SetName(name string) error {
	g := s.game
	old := s.name
	if g.sounds[old] != s {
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
	oldPath := s.path
	s.name = name
	s.path = dst + base.String(s.doc.Config, "path")
	g.files.Retained[s.path] = s.media
	g.releaseAssets(oldPath)
	g.sounds[name] = s
	delete(g.sounds, old)
	g.updateSoundActions(old, name)
	return nil
}

func (g *Project) updateSoundActions(old, name string) {
	for _, sprite := range g.sprites {
		for _, animation := range sprite.animations {
			for _, key := range []string{"onPlay", "onStart"} {
				action := base.Object(animation.cfg, key)
				if base.String(action, "play") == old {
					if name == "" {
						delete(animation.cfg, key)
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
	sound := &Sound{r, g}
	g.sounds[name] = sound
	return sound, nil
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
	g.removeOrderID("builder_soundOrder", sound)
	delete(g.sounds, name)
	g.releaseAssets(sound.path)
	return nil
}
