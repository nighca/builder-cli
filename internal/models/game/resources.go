package game

import (
	"cmp"
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// A lookup and a list entry share the resource even when a rename changes its key.
type resources map[string]*resource
type resource struct {
	name  string
	doc   base.Document
	media *files.File
	path  string
}

func (r *resource) Name() string      { return r.name }
func (r *resource) BuilderID() string { return base.String(r.doc.Config, "builder_id") }

// Match GUI editor order, using name order to break ties for unlisted resources.
func list[T any](records resources, order []any, handle func(*resource) T) []T {
	names := slices.Sorted(maps.Keys(records))
	if len(order) > 0 {
		ranks := map[string]int{}
		for i, id := range order {
			ranks[id.(string)] = i + 1
		}
		rank := func(name string) int {
			if id, ok := records[name].doc.Config["builder_id"].(string); ok {
				return ranks[id]
			}
			return 0
		}
		slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	}
	out := make([]T, 0, len(names))
	for _, name := range names {
		out = append(out, handle(records[name]))
	}
	return out
}

type asset struct {
	*resource
}

// ProjectPath is relative to the owning project, even for embedded games.
func (a asset) ProjectPath() string { return a.path }

// File returns a reusable source without opening the media.
func (a asset) File() *files.File { return a.media }

type Backdrop struct{ asset }
type Costume struct{ asset }
type FontFamily struct{ asset }

func picture(p *base.View, dir string, cfg object) asset {
	path := dir + base.String(cfg, "path")
	return asset{&resource{name: base.String(cfg, "name"), doc: base.Document{Config: cfg}, media: p.Retained[path], path: path}}
}

func pictures[T any](p *base.View, dir string, items []any, handle func(asset) T) []T {
	out := make([]T, 0, len(items))
	for _, v := range items {
		out = append(out, handle(picture(p, dir, v.(object))))
	}
	return out
}

func (g *Project) Fonts() []*FontFamily {
	return list(g.fonts, nil, func(r *resource) *FontFamily { return &FontFamily{asset{r}} })
}

func (rs resources) export(out files.Files, kind string) error {
	for _, r := range rs {
		if err := r.doc.Export(out, base.ResourceDir(kind, r.name)+indexFile); err != nil {
			return err
		}
	}
	return nil
}

func validSprite(name string) bool {
	return token.IsIdentifier(name) && !slices.Contains(strings.Fields("main println error nil true false iota int float64 string bool void"), name)
}

func loadResources(p *base.View, kind, schema string) (resources, error) {
	out := resources{}
	err := p.ReadResources(kind, schema, func(name string, doc base.Document) error {
		dir := base.ResourceDir(kind, name)
		file := p.FullPath(dir + indexFile)
		cfg := doc.Config
		if err := checkNumbers(file, schema, cfg); err != nil {
			return err
		}
		rel := base.String(cfg, "path")
		switch kind {
		case "sprites":
			if !validSprite(name) {
				return base.Problem(file, "", "invalid sprite name %q", name)
			}
		case "fonts":
			if name == "default" {
				return base.Problem(file, "", "reserved font name")
			}
			rel = base.String(base.Array(cfg, "faces")[0].(object), "path")
		}
		r := &resource{name: name, doc: doc}
		if kind != "sprites" {
			if err := p.RequireAsset(dir, rel); err != nil {
				return err
			}
			r.path = dir + rel
			r.media = p.Retained[r.path]
		}
		out[name] = r
		return nil
	})
	return out, err
}

// A stage path may point into a resource directory. Removing or moving
// that resource must not break an existing stage reference to its index.
func (g *Project) checkRemoveIndex(kind, name string) error {
	rel := strings.TrimPrefix(base.ResourceDir(kind, name), "assets/") + indexFile
	if g.Stage().TilemapPath() == rel {
		return fmt.Errorf("%q is used by the tilemap", rel)
	}
	for _, v := range base.Array(g.stage.Config, "backdrops") {
		if base.String(v.(object), "path") == rel {
			return fmt.Errorf("%q is used by a backdrop", rel)
		}
	}
	return nil
}

func (g *Project) addAsset(kind, name string, file *files.File) (*resource, error) {
	if err := g.files.CheckResource(kind+"s", name); err != nil {
		return nil, err
	}
	dir := base.ResourceDir(kind+"s", name)
	rel, err := g.files.AssetName(dir, file)
	if err != nil {
		return nil, err
	}
	cfg := object{"path": rel}
	if kind == "font" {
		cfg = object{"faces": []any{cfg}}
	}
	r := &resource{name: name, doc: base.NewDocument("game/"+kind, cfg), media: file, path: dir + rel}
	g.files.Retained[r.path] = file
	return r, nil
}

func (g *Project) Font(name string) (*FontFamily, error) {
	r := g.fonts[name]
	if r == nil {
		return nil, fmt.Errorf("font %q not found", name)
	}
	return &FontFamily{asset{r}}, nil
}

func (g *Project) AddFont(name string, file *files.File) (*FontFamily, error) {
	if name == "default" || g.fonts[name] != nil {
		return nil, fmt.Errorf("reserved or duplicate font name %q", name)
	}
	r, err := g.addAsset("font", name, file)
	if err != nil {
		return nil, err
	}
	g.fonts[name] = r
	return g.Font(name)
}

func (g *Project) RemoveFont(name string) error {
	font, err := g.Font(name)
	if err != nil {
		return err
	}
	if err := g.checkRemoveIndex("fonts", name); err != nil {
		return err
	}
	removeString(g.stage.Config, "fontPreferences", name)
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

func (g *Project) removeOrderID(key string, r *resource) {
	if id, ok := r.doc.Config["builder_id"].(string); ok {
		removeString(g.stage.Config, key, id)
	}
}
