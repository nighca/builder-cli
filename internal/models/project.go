// Package models loads and serializes XBuilder projects.
package models

import (
	"fmt"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/guidedlesson"
	"github.com/goplus/builder-cli/internal/models/internal/base"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
)

type ProjectType = base.ProjectType

// ValidationError identifies a project file and an optional JSON Pointer.
type ValidationError = base.ValidationError

const (
	ProjectTypeGame             = base.ProjectTypeGame
	ProjectTypeGuidedLesson     = base.ProjectTypeGuidedLesson
	ProjectTypePlaygroundLesson = base.ProjectTypePlaygroundLesson
)

// Project provides the metadata and serialization shared by all project types.
type Project interface {
	Type() ProjectType

	DisplayName() string
	SetDisplayName(name string) error
	Description() string
	SetDescription(description string) error
	Instructions() string
	SetInstructions(instructions string) error
	ExtraSettings() map[string]any
	SetExtraSettings(settings map[string]any) error

	Thumbnail() *files.File
	SetThumbnail(file *files.File) error
	AIDescription() string
	AIDescriptionHash() string
	SetAIDescription(description, hash string) error

	Files() (files.Files, error)
}

// Load validates project structure and references, copying the path map and
// sharing its file sources. On failure it returns a nil project and an error
// that may contain multiple ValidationError values joined with errors.Join.
func Load(src files.Files) (Project, error) {
	if err := src.Validate(); err != nil {
		return nil, err
	}
	p, err := base.Read(base.NewView(src))
	if err != nil {
		return nil, err
	}
	var project Project
	switch p.Type() {
	case ProjectTypeGame:
		project, err = game.Load(p)
	case ProjectTypeGuidedLesson:
		project, err = guidedlesson.Load(p)
	case ProjectTypePlaygroundLesson:
		project, err = playgroundlesson.Load(p)
	default:
		return nil, fmt.Errorf("unsupported project type %q", p.Type())
	}
	if err != nil {
		return nil, err
	}
	p.Finish()
	return project, nil
}
