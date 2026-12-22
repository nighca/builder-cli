package base

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/goplus/builder-cli/internal/files"
)

// Each model keeps the complete JSON object, including fields it doesn't interpret.
type Document struct {
	Config         object
	original       *files.File
	raw            []byte
	initial        []byte
	schema         string
	initiallyEmpty []string
}

func NewDocument(schema string, cfg object) Document {
	return Document{Config: cfg, schema: schema}
}

func emptyCollection(value any) bool {
	switch v := value.(type) {
	case []any:
		return len(v) == 0
	case object:
		return len(v) == 0
	default:
		return false
	}
}

// OmitEmpty drops an empty optional collection unless the input explicitly
// included an empty one.
func (d *Document) OmitEmpty(key string) {
	if emptyCollection(d.Config[key]) && !slices.Contains(d.initiallyEmpty, key) {
		delete(d.Config, key)
	}
}

func (d *Document) Export(out files.Files, name string) error {
	data, err := json.Marshal(d.Config)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if bytes.Equal(data, d.initial) {
		out[name] = d.original
	} else {
		if err := Validate(d.schema, d.Config); err != nil {
			return schemaProblems(name, err)
		}
		// A save can replace the original on disk. Keep its exact bytes for undo.
		if d.raw != nil {
			d.original = files.FromBytes(name, d.raw)
			d.raw = nil
		}
		out[name] = files.FromBytes(name, append(data, '\n'))
	}
	return nil
}

// A view owns one project's relative paths. The prefix only qualifies diagnostics.
type View struct {
	source   files.Files
	Retained files.Files
	texts    map[string]string
	prefix   string
}

func NewView(src files.Files) View {
	return View{source: src, Retained: maps.Clone(src), texts: map[string]string{}}
}

func (p View) Sub(dir string) View {
	src := files.Files{}
	for name, f := range p.source {
		if rel, ok := strings.CutPrefix(name, dir+"/"); ok {
			src[rel] = f
			delete(p.Retained, name)
		}
	}
	child := NewView(src)
	child.prefix = p.FullPath(dir + "/")
	return child
}

func (p View) FullPath(rel string) string { return p.prefix + rel }
func names(f files.Files) []string        { return slices.Sorted(maps.Keys(f)) }
func (p View) Paths(yield func(string) bool) {
	for _, name := range names(p.source) {
		if !yield(name) {
			return
		}
	}
}

func (p View) Require(rel string) error {
	f := p.source[rel]
	if f == nil {
		return Problem(p.FullPath(rel), "", "missing file")
	}
	return nil
}

func (p View) read(rel string) ([]byte, error) {
	if err := p.Require(rel); err != nil {
		return nil, err
	}
	b, err := p.source[rel].ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", p.FullPath(rel), err)
	}
	return b, nil
}

func (p View) Text(rel string) string { return p.texts[rel] }
func (p View) SetText(rel, s string) error {
	if !utf8.ValidString(s) {
		return Problem(p.FullPath(rel), "", "invalid UTF-8")
	}
	if p.Text(rel) != s {
		p.storeText(rel, s)
	}
	return nil
}

// storeText writes validated text, including an explicitly empty file.
func (p View) storeText(rel, s string) {
	if old, ok := p.texts[rel]; ok && old == s {
		return
	}
	p.texts[rel] = s
	p.Retained[rel] = files.FromBytes(rel, []byte(s))
}

func (p View) OptionalText(rel string) error {
	if p.source[rel] != nil {
		return p.RequireText(rel)
	}
	return nil
}

func (p View) RequireText(rel string) error {
	b, err := p.read(rel)
	if err != nil {
		return err
	}
	if !utf8.Valid(b) {
		return Problem(p.FullPath(rel), "", "invalid UTF-8")
	}
	p.texts[rel] = string(b)
	return nil
}

func (p View) Doc(rel, schema string) (Document, error) {
	name := p.FullPath(rel)
	b, err := p.read(rel)
	if err != nil {
		return Document{}, err
	}
	value, err := Decode(b)
	if err == nil {
		err = Validate(schema, value)
	}
	if err != nil {
		return Document{}, schemaProblems(name, err)
	}
	ob := value.(object)
	initial, err := json.Marshal(ob)
	original := p.Retained[rel]
	delete(p.Retained, rel)
	doc := Document{Config: ob, original: original, raw: b, initial: initial, schema: schema}
	for k, v := range ob {
		if emptyCollection(v) {
			doc.initiallyEmpty = append(doc.initiallyEmpty, k)
		}
	}
	return doc, err
}

func (p View) RemoveText(rel string) {
	delete(p.texts, rel)
	delete(p.Retained, rel)
}
