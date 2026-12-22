package game

import (
	"cmp"
	"fmt"
	"go/token"
	"slices"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Each resource embeds its own name and losslessly editable configuration.
type resource struct {
	name string
	doc  base.Document
}

func (r *resource) Name() string      { return r.name }
func (r *resource) BuilderID() string { return base.String(r.doc.Config, "builder_id") }
func (r *resource) editorID() (string, bool) {
	id, ok := r.doc.Config["builder_id"].(string)
	return id, ok
}
func (r *resource) export(out files.Files, kind string) error {
	return r.doc.Export(out, base.ResourceDir(kind, r.name)+indexFile)
}

// An omitted ID is distinct from an explicitly supplied empty ID.
type orderedResource interface{ editorID() (string, bool) }

// Match GUI editor order, using name order to break ties for unlisted resources.
func list[T orderedResource](records map[string]T, order []any) []T {
	out := base.ByName(records)
	if len(order) == 0 {
		return out
	}
	ranks := make(map[string]int, len(order))
	for i, id := range order {
		ranks[id.(string)] = i + 1
	}
	rank := func(r T) int {
		if id, ok := r.editorID(); ok {
			return ranks[id]
		}
		return 0
	}
	slices.SortStableFunc(out, func(a, b T) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

type asset struct {
	resource
	media *files.File
	path  string
}

// ProjectPath is relative to the owning project, even for embedded games.
func (a *asset) ProjectPath() string { return a.path }

// File returns a reusable source without opening the media.
func (a *asset) File() *files.File { return a.media }

type Backdrop struct{ asset }
type Costume struct{ asset }
type FontFamily struct{ asset }

func picture(p *base.View, dir string, cfg object) asset {
	path := dir + base.String(cfg, "path")
	return asset{resource: resource{name: base.String(cfg, "name"), doc: base.Document{Config: cfg}}, media: p.Retained[path], path: path}
}

func (g *Project) Fonts() []*FontFamily { return base.ByName(g.fonts) }

func validSprite(name string) bool {
	return token.IsIdentifier(name) && !slices.Contains(strings.Fields("main println error nil true false iota int float64 string bool void"), name)
}

func (g *Project) loadAsset(kind, name string, doc base.Document, rel string) (asset, error) {
	dir := base.ResourceDir(kind, name)
	if err := g.files.RequireAsset(dir, rel); err != nil {
		return asset{}, err
	}
	path := dir + rel
	return asset{resource: resource{name: name, doc: doc}, media: g.files.Retained[path], path: path}, nil
}

func (g *Project) loadFont(name string, doc base.Document) error {
	if name == "default" {
		return base.Problem(g.files.FullPath(base.ResourceDir("fonts", name)+indexFile), "", "reserved font name")
	}
	face := base.Array(doc.Config, "faces")[0].(object)
	a, err := g.loadAsset("fonts", name, doc, base.String(face, "path"))
	if err != nil {
		return err
	}
	g.fonts[name] = &FontFamily{a}
	return nil
}

// A stage path may point into a resource directory. Removing or moving
// that resource must not break an existing stage reference to its index.
func (g *Project) checkRemoveIndex(kind, name string) error {
	rel := strings.TrimPrefix(base.ResourceDir(kind, name), "assets/") + indexFile
	if g.Stage().TilemapPath() == rel {
		return fmt.Errorf("%q is used by the tilemap", rel)
	}
	for _, v := range base.Array(g.stage.doc.Config, "backdrops") {
		if base.String(v.(object), "path") == rel {
			return fmt.Errorf("%q is used by a backdrop", rel)
		}
	}
	return nil
}

func (g *Project) addAsset(kind, name string, file *files.File) (asset, error) {
	if err := g.files.CheckResource(kind+"s", name); err != nil {
		return asset{}, err
	}
	dir := base.ResourceDir(kind+"s", name)
	rel, err := g.files.AssetName(dir, file)
	if err != nil {
		return asset{}, err
	}
	cfg := object{"path": rel}
	if kind == "font" {
		cfg = object{"faces": []any{cfg}}
	}
	r := asset{resource: resource{name: name, doc: base.NewDocument("game/"+kind, cfg)}, media: file, path: dir + rel}
	g.files.Retained[r.path] = file
	return r, nil
}

func (g *Project) Font(name string) (*FontFamily, error) {
	r := g.fonts[name]
	if r == nil {
		return nil, fmt.Errorf("font %q not found", name)
	}
	return r, nil
}

func (g *Project) AddFont(name string, file *files.File) (*FontFamily, error) {
	if name == "default" || g.fonts[name] != nil {
		return nil, fmt.Errorf("reserved or duplicate font name %q", name)
	}
	r, err := g.addAsset("font", name, file)
	if err != nil {
		return nil, err
	}
	font := &FontFamily{r}
	g.fonts[name] = font
	return font, nil
}

func (g *Project) RemoveFont(name string) error {
	font, err := g.Font(name)
	if err != nil {
		return err
	}
	if err := g.checkRemoveIndex("fonts", name); err != nil {
		return err
	}
	removeString(g.stage.doc.Config, "fontPreferences", name)
	for _, m := range g.Stage().Monitors() {
		removeString(m.cfg, "fontPreferences", name)
	}
	delete(g.fonts, name)
	g.releaseAssets(font.path)
	return nil
}

func removeString(cfg object, key, value string) {
	if arr := base.Array(cfg, key); len(arr) > 0 {
		cfg[key] = slices.DeleteFunc(arr, func(v any) bool { return v == value })
	}
}

func (g *Project) removeOrderID(key string, r orderedResource) {
	if id, ok := r.editorID(); ok {
		removeString(g.stage.doc.Config, key, id)
	}
}
