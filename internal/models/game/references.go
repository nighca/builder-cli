package game

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/goplus/builder-cli/internal/models/internal/base"
)

// Independent references can be checked together once their documents are valid.
type checks struct {
	file string
	errs []error
}

func (c *checks) report(pointer, format string, args ...any) {
	c.errs = append(c.errs, base.Problem(c.file, pointer, format, args...))
}

func (c *checks) id(seen map[string]bool, cfg object, ptr string) {
	if id, ok := cfg["builder_id"].(string); ok {
		if seen[id] {
			c.report(ptr+"/builder_id", "duplicate builder_id %q", id)
		}
		seen[id] = true
	}
}

func (c *checks) pictures(p *base.View, dir, key string, items []any) map[string]bool {
	names, ids := map[string]bool{}, map[string]bool{}
	for i, val := range items {
		cfg := val.(object)
		ptr := fmt.Sprintf("/%s/%d", key, i)
		name := base.String(cfg, "name")
		if names[name] {
			c.report(ptr+"/name", "duplicate image name %q", name)
		}
		names[name] = true
		c.id(ids, cfg, ptr)
		if err := p.RequireAsset(dir, base.String(cfg, "path")); err != nil {
			if _, ok := err.(base.ValidationError); !ok {
				c.errs = append(c.errs, err)
				continue
			}
			c.report(ptr+"/path", "%v", err)
		}
	}
	return names
}

func (c *checks) fonts(g *Project, cfg object, ptr string) {
	for i, v := range base.Array(cfg, "fontPreferences") {
		if v != "default" && g.fonts[v.(string)] == nil {
			c.report(fmt.Sprintf("%s/fontPreferences/%d", ptr, i), "missing font %q", v)
		}
	}
}

func checkOrder[T orderedResource](c *checks, cfg object, key string, records map[string]T) {
	ids := make(map[string]bool, len(records))
	for _, r := range records {
		if id, ok := r.editorID(); ok {
			ids[id] = true
		}
	}
	for i, id := range base.Array(cfg, key) {
		if !ids[id.(string)] {
			c.report(fmt.Sprintf("/%s/%d", key, i), "unknown ID %q", id)
		}
	}
}

func (g *Project) checkReferences() error {
	c := checks{file: g.files.FullPath(stageFile)}
	checkOrder(&c, g.stage.doc.Config, "builder_spriteOrder", g.sprites)
	checkOrder(&c, g.stage.doc.Config, "builder_soundOrder", g.sounds)
	if name := base.String(base.Object(g.stage.doc.Config, "camera"), "on"); name != "" && g.sprites[name] == nil {
		c.report("/camera/on", "unknown sprite %q", name)
	}
	monitors, ids := map[string]bool{}, map[string]bool{}
	for i, v := range base.Array(g.stage.doc.Config, "zorder") {
		ptr := fmt.Sprintf("/zorder/%d", i)
		if name, ok := v.(string); ok {
			if g.sprites[name] == nil {
				c.report(ptr, "unknown sprite %q", name)
			}
			continue
		}
		m := v.(object)
		name := base.String(m, "name")
		if monitors[name] {
			c.report(ptr+"/name", "duplicate monitor %q", name)
		}
		monitors[name] = true
		c.id(ids, m, ptr)
		if target := base.String(m, "target"); target != "" && g.sprites[target] == nil {
			c.report(ptr+"/target", "unknown target %q", target)
		}
		c.fonts(g, m, ptr)
	}
	c.fonts(g, g.stage.doc.Config, "")
	c.pictures(g.files, "assets/", "backdrops", base.Array(g.stage.doc.Config, "backdrops"))
	if err := g.checkTilemap(); err != nil {
		c.errs = append(c.errs, err)
	}
	for _, name := range slices.Sorted(maps.Keys(g.sprites)) {
		c.file = g.files.FullPath(base.ResourceDir("sprites", name) + indexFile)
		c.sprite(g, name, g.sprites[name].doc.Config)
	}
	return errors.Join(c.errs...)
}

func (g *Project) checkTilemap() error {
	tile := base.String(g.stage.doc.Config, "tilemapPath")
	if tile == "" {
		return nil
	}
	return g.files.RequireAsset("assets/", tilemapFile(tile))
}

func tilemapFile(tile string) string {
	if path.Ext(tile) != ".json" {
		tile += "/tilemap.json"
	}
	return tile
}

func (c *checks) sprite(g *Project, name string, cfg object) {
	costumes := c.pictures(g.files, base.ResourceDir("sprites", name), "costumes", base.Array(cfg, "costumes"))
	animations := base.Object(cfg, "fAnimations")
	ids := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(animations)) {
		a := animations[key].(object)
		ptr := "/fAnimations/" + pointerToken(key)
		c.id(ids, a, ptr)
		for _, endpoint := range []string{"frameFrom", "frameTo"} {
			if !costumes[base.String(a, endpoint)] {
				c.report(ptr+"/"+endpoint, "unknown costume %q", a[endpoint])
			}
		}
		for _, action := range []string{"onStart", "onPlay"} {
			if o := base.Object(a, action); o != nil && g.sounds[base.String(o, "play")] == nil {
				c.report(ptr+"/"+action+"/play", "unknown sound %q", o["play"])
			}
		}
	}
	if v, ok := cfg["defaultAnimation"].(string); ok && animations[v] == nil {
		c.report("/defaultAnimation", "unknown animation %q", v)
	}
	bindings := base.Object(cfg, "animBindings")
	for _, key := range slices.Sorted(maps.Keys(bindings)) {
		if v := bindings[key].(string); animations[v] == nil {
			c.report("/animBindings/"+pointerToken(key), "unknown animation %q", v)
		}
	}
}

func pointerToken(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}
