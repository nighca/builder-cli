// Package game models standalone and embedded XBuilder games.
package game

import (
	"errors"
	"maps"
	"slices"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

type metadata = base.Metadata
type object = map[string]any

const indexFile = "index.json"
const stageFile = "assets/index.json"
const stageScript = "main.spx"

func spriteScript(name string) string { return name + ".spx" }

// Project owns its stage and resources. Lookups and lists return the same
// objects throughout their lifetime in this project.
type Project struct {
	*metadata
	files   *base.View
	stage   *Stage
	sprites map[string]*Sprite
	sounds  map[string]*Sound
	fonts   map[string]*FontFamily
}

// Load constructs a game from its metadata and project-relative files.
func Load(p *base.Input) (*Project, error) {
	if p.Type() != base.ProjectTypeGame {
		return nil, base.Problem(p.View.FullPath(base.MetadataFile), "/type", "expected game")
	}
	stage, stageErr := p.View.Doc(stageFile, "game/index")
	if stageErr == nil {
		stageErr = checkNumbers(p.View.FullPath(stageFile), "game/index", stage.Config)
	}
	g := &Project{
		metadata: p.Metadata, files: p.View,
		sprites: make(map[string]*Sprite), sounds: make(map[string]*Sound), fonts: make(map[string]*FontFamily),
	}
	if err := errors.Join(stageErr,
		p.View.ReadResources("sprites", "game/sprite", g.loadSprite),
		p.View.ReadResources("sounds", "game/sound", g.loadSound),
		p.View.ReadResources("fonts", "game/font", g.loadFont),
	); err != nil {
		return nil, err
	}
	g.stage = newStage(g, stage)
	if err := p.View.OptionalText(stageScript); err != nil {
		return nil, err
	}
	for _, name := range slices.Sorted(maps.Keys(g.sprites)) {
		if err := p.View.OptionalText(spriteScript(name)); err != nil {
			return nil, err
		}
	}
	if err := g.checkReferences(); err != nil {
		return nil, err
	}
	return g, nil
}

func (g *Project) Files() (files.Files, error) {
	out, err := g.metadata.Files()
	if err != nil {
		return nil, err
	}
	if err := g.stage.doc.Export(out, stageFile); err != nil {
		return nil, err
	}
	for _, sprite := range g.sprites {
		if err := sprite.export(out, "sprites"); err != nil {
			return nil, err
		}
	}
	for _, sound := range g.sounds {
		if err := sound.export(out, "sounds"); err != nil {
			return nil, err
		}
	}
	for _, font := range g.fonts {
		if err := font.export(out, "fonts"); err != nil {
			return nil, err
		}
	}
	return out, out.Validate()
}
