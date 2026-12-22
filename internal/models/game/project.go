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

// Project uses the same relative paths in standalone and embedded projects.
type Project struct {
	*metadata
	files                  *base.View
	stage                  base.Document
	sprites, sounds, fonts resources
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
	sprites, spriteErr := loadResources(p.View, "sprites", "game/sprite")
	sounds, soundErr := loadResources(p.View, "sounds", "game/sound")
	fonts, fontErr := loadResources(p.View, "fonts", "game/font")
	if err := errors.Join(stageErr, spriteErr, soundErr, fontErr); err != nil {
		return nil, err
	}
	g := &Project{metadata: p.Metadata, files: p.View, stage: stage, sprites: sprites, sounds: sounds, fonts: fonts}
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
	if err := g.stage.Export(out, stageFile); err != nil {
		return nil, err
	}
	for kind, rs := range map[string]resources{"sprites": g.sprites, "sounds": g.sounds, "fonts": g.fonts} {
		if err := rs.export(out, kind); err != nil {
			return nil, err
		}
	}
	return out, out.Validate()
}
