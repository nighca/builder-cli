// Package base contains the shared implementation of project models.
package base

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/goplus/builder-cli/internal/files"
)

type ProjectType string

const (
	ProjectTypeGame             ProjectType = "game"
	ProjectTypeGuidedLesson     ProjectType = "guided-lesson"
	ProjectTypePlaygroundLesson ProjectType = "playground-lesson"
	MetadataFile                            = "builder-meta.json"
	aiFile                                  = "builder-ai-description.md"
	hashFile                                = "builder-ai-description.hash"
)

type object = map[string]any

// Input pairs parsed metadata with the view used to load project content.
type Input struct {
	*Metadata
	View *View
}

type Metadata struct {
	files     *View
	thumbnail string
	metadata  Document
}

func (p *Metadata) Type() ProjectType { return ProjectType(p.metadata.Config["type"].(string)) }

// Thumbnail returns the image source, or nil when absent.
func (p *Metadata) Thumbnail() *files.File    { return p.files.Retained[p.thumbnail] }
func (p *Metadata) AIDescription() string     { return p.files.Text(aiFile) }
func (p *Metadata) AIDescriptionHash() string { return p.files.Text(hashFile) }

// SetThumbnail uses the source extension without reading the image. Pass nil to remove it.
func (p *Metadata) SetThumbnail(file *files.File) error {
	if file == p.Thumbnail() {
		return nil
	}
	var name string
	if file != nil {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		ext := path.Ext(info.Name())
		if len(ext) < 2 || !ValidPath(ext) {
			return fmt.Errorf("invalid thumbnail extension in %q", info.Name())
		}
		name = "builder-thumbnail" + ext
	}
	delete(p.files.Retained, p.thumbnail)
	p.thumbnail = name
	if file != nil {
		p.files.Retained[name] = file
	}
	return nil
}

// SetAIDescription sets the description and the hash of the content it describes together.
func (p *Metadata) SetAIDescription(description, hash string) error {
	if !utf8.ValidString(description) || !utf8.ValidString(hash) {
		return fmt.Errorf("AI description or hash contains invalid UTF-8")
	}
	p.files.storeText(aiFile, description)
	p.files.storeText(hashFile, hash)
	return nil
}

func cloneJSON(v any) any {
	switch a := v.(type) {
	case object:
		out := maps.Clone(a)
		for k, val := range a {
			out[k] = cloneJSON(val)
		}
		return out
	case []any:
		out := slices.Clone(a)
		for i, val := range a {
			out[i] = cloneJSON(val)
		}
		return out
	}
	return v
}

func SetString(cfg object, key, value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("%s: invalid UTF-8", key)
	}
	cfg[key] = value
	return nil
}

func (p *Metadata) DisplayName() string { return String(p.metadata.Config, "displayName") }
func (p *Metadata) SetDisplayName(name string) error {
	return SetString(p.metadata.Config, "displayName", name)
}

func (p *Metadata) Description() string { return String(p.metadata.Config, "description") }
func (p *Metadata) SetDescription(description string) error {
	return SetString(p.metadata.Config, "description", description)
}

func (p *Metadata) Instructions() string { return String(p.metadata.Config, "instructions") }
func (p *Metadata) SetInstructions(instructions string) error {
	return SetString(p.metadata.Config, "instructions", instructions)
}

// encoding/json replaces invalid UTF-8 in JSON strings during marshaling.
func validJSONText(value any) bool {
	switch v := value.(type) {
	case string:
		return utf8.ValidString(v)
	case object:
		for key, child := range v {
			if !utf8.ValidString(key) || !validJSONText(child) {
				return false
			}
		}
	case []any:
		for _, child := range v {
			if !validJSONText(child) {
				return false
			}
		}
	}
	return true
}

// ExtraSettings returns a detached copy of the project-specific settings.
func (p *Metadata) ExtraSettings() map[string]any {
	return cloneJSON(Object(p.metadata.Config, "extraSettings")).(object)
}

// SetExtraSettings replaces all settings. Passing nil removes the field.
func (p *Metadata) SetExtraSettings(settings map[string]any) error {
	// Round trip to detach caller data and normalize JSON types.
	b, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	if !validJSONText(settings) {
		return fmt.Errorf("extra settings contain invalid UTF-8")
	}
	v, err := Decode(b)
	if err != nil {
		return err
	}
	next := maps.Clone(p.metadata.Config)
	if settings == nil {
		delete(next, "extraSettings")
	} else {
		next["extraSettings"] = v
	}
	if err = Validate("storage/builder-meta", next); err != nil {
		return err
	}
	p.metadata.Config = next
	return nil
}

func ValidPath(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsRune(name, 0)
}

func Read(files View) (*Input, error) {
	p := &Input{Metadata: &Metadata{files: &files}, View: &files}
	var err error
	p.metadata, err = p.files.Doc(MetadataFile, "storage/builder-meta")
	if err != nil {
		return nil, err
	}
	for rel := range files.Paths {
		if strings.HasPrefix(rel, "builder-thumbnail.") && !strings.Contains(rel, "/") {
			if p.thumbnail != "" || rel == "builder-thumbnail." {
				return nil, Problem(files.FullPath(rel), "", "invalid or duplicate thumbnail")
			}
			p.thumbnail = rel
			if err := p.files.Require(rel); err != nil {
				return nil, err
			}
		}
		if rel == aiFile || rel == hashFile {
			if err := p.files.RequireText(rel); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

func (p *Metadata) Files() (files.Files, error) {
	out := maps.Clone(p.files.Retained)
	return out, p.metadata.Export(out, MetadataFile)
}

func String(o object, key string) string { s, _ := o[key].(string); return s }
func Array(o object, key string) []any   { a, _ := o[key].([]any); return a }
func Object(o object, key string) object { a, _ := o[key].(object); return a }

// Finish releases the source inventory once all project files have been claimed.
func (p *Input) Finish() { p.View.source = nil }
