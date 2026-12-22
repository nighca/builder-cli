// Package guidedlesson models guided lessons.
package guidedlesson

import (
	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

type metadata = base.Metadata

const indexFile = "index.json"
const promptFile = "prompt.md"

// Project combines an initial XBuilder route and verbatim Markdown.
type Project struct {
	*metadata
	files *base.View
	doc   base.Document
}

// Load constructs a lesson from its metadata and project-relative files.
func Load(p *base.Input) (*Project, error) {
	cfg, err := p.View.Doc(indexFile, "guided-lesson/index")
	if err != nil {
		return nil, err
	}
	if err := p.View.RequireText(promptFile); err != nil {
		return nil, err
	}
	return &Project{metadata: p.Metadata, files: p.View, doc: cfg}, nil
}

func (l *Project) Entrypoint() string { return l.doc.Config["entrypoint"].(string) }
func (l *Project) SetEntrypoint(s string) error {
	return base.SetString(l.doc.Config, "entrypoint", s)
}

func (l *Project) Prompt() string           { return l.files.Text(promptFile) }
func (l *Project) SetPrompt(s string) error { return l.files.SetText(promptFile, s) }

func (l *Project) Files() (files.Files, error) {
	out, err := l.metadata.Files()
	if err != nil {
		return nil, err
	}
	return out, l.doc.Export(out, indexFile)
}
