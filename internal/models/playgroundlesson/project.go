// Package playgroundlesson models Playground lessons.
package playgroundlesson

import (
	"errors"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

type metadata = base.Metadata

const indexFile = "index.json"
const programFile = "main_course.gox"

// Project owns a lesson program, media and an independently exportable game.
type Project struct {
	*metadata
	files          *base.View
	doc            base.Document
	embedded       *game.Project
	images, videos resources
}

// Load constructs a lesson from its metadata and project-relative files.
func Load(p *base.Input) (*Project, error) {
	cfg, err := p.View.Doc(indexFile, "playground-lesson/index")
	if err != nil {
		return nil, err
	}
	if err = p.View.RequireText(programFile); err != nil {
		return nil, err
	}
	root := cfg.Config["project"].(map[string]any)["root"].(string)
	if !base.ValidPath(root) || root == "assets" || strings.HasPrefix(root+"/", "assets/images/") || strings.HasPrefix(root+"/", "assets/videos/") {
		return nil, base.Problem(p.View.FullPath(indexFile), "/project/root", "invalid or overlapping path %q", root)
	}
	var embedded *game.Project
	input, gameErr := base.Read(p.View.Sub(root))
	if gameErr == nil {
		embedded, gameErr = game.Load(input)
	}
	images, imageErr := loadMedia(p.View, "images", "playground-lesson/image")
	videos, videoErr := loadMedia(p.View, "videos", "playground-lesson/video")
	if err := errors.Join(gameErr, imageErr, videoErr); err != nil {
		return nil, err
	}
	input.Finish()
	return &Project{metadata: p.Metadata, files: p.View, doc: cfg, embedded: embedded, images: images, videos: videos}, nil
}

// Embedded returns the lesson's game with its own metadata and file root.
func (l *Project) Embedded() *game.Project   { return l.embedded }
func (l *Project) Program() string           { return l.files.Text(programFile) }
func (l *Project) SetProgram(s string) error { return l.files.SetText(programFile, s) }
func (l *Project) InEditorPath() string      { return l.doc.Config["inEditorPath"].(string) }
func (l *Project) SetInEditorPath(s string) error {
	return base.SetString(l.doc.Config, "inEditorPath", s)
}

func (l *Project) CopilotContext() string { return l.doc.Config["copilotContext"].(string) }
func (l *Project) SetCopilotContext(s string) error {
	return base.SetString(l.doc.Config, "copilotContext", s)
}

func (l *Project) Files() (files.Files, error) {
	out, err := l.metadata.Files()
	if err != nil {
		return nil, err
	}
	if err = l.doc.Export(out, indexFile); err != nil {
		return nil, err
	}
	if err = l.images.export(out, "images"); err != nil {
		return nil, err
	}
	if err = l.videos.export(out, "videos"); err != nil {
		return nil, err
	}
	gameFiles, err := l.embedded.Files()
	if err != nil {
		return nil, err
	}
	root := base.String(base.Object(l.doc.Config, "project"), "root")
	for rel, f := range gameFiles {
		out[root+"/"+rel] = f
	}
	return out, out.Validate()
}
