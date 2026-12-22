package game

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/internal/base"
)

func pictureIndex(cfg object, key, name string) int {
	return slices.IndexFunc(base.Array(cfg, key), func(v any) bool { return base.String(v.(object), "name") == name })
}

func (g *Project) addPicture(cfg object, key, dir, name string, file *files.File, reserved ...string) (asset, error) {
	if !validName(name) || pictureIndex(cfg, key, name) >= 0 {
		return asset{}, fmt.Errorf("invalid or duplicate %s name %q", key, name)
	}
	rel, err := g.files.AssetName(dir, file, reserved...)
	if err != nil {
		return asset{}, err
	}
	item := object{"name": name, "path": rel}
	cfg[key] = append(base.Array(cfg, key), item)
	g.files.Retained[dir+rel] = file
	return picture(g.files, dir, item), nil
}

func validName(name string) bool { return name != "" && utf8.ValidString(name) }

func (g *Project) removePicture(doc *base.Document, key, indexKey, dir string, i int) {
	cfg := doc.Config
	items := base.Array(cfg, key)
	path := dir + base.String(items[i].(object), "path")
	cfg[key] = slices.Delete(items, i, i+1)
	doc.OmitEmpty(key)
	selected := num(cfg[indexKey])
	switch {
	case selected == float64(i) && selected != 0:
		cfg[indexKey] = float64(0)
	case selected > float64(i):
		cfg[indexKey] = selected - 1
	}
	g.releaseAssets(path)
}

// Retain files still used by another resource. Backdrops can reach into
// sprite directories, and multiple costumes can share the same image.
func (g *Project) releaseAssets(paths ...string) {
	if len(paths) == 0 {
		return
	}
	unused := make(map[string]bool, len(paths))
	for _, name := range paths {
		unused[name] = true
	}
	if tile := g.Stage().TilemapPath(); tile != "" {
		delete(unused, "assets/"+tilemapFile(tile))
	}
	for _, v := range base.Array(g.stage.Config, "backdrops") {
		delete(unused, "assets/"+base.String(v.(object), "path"))
	}
	for name, r := range g.sprites {
		dir := base.ResourceDir("sprites", name)
		for _, v := range base.Array(r.doc.Config, "costumes") {
			delete(unused, dir+base.String(v.(object), "path"))
		}
	}
	for _, rs := range []resources{g.sounds, g.fonts} {
		for _, r := range rs {
			delete(unused, r.path)
		}
	}
	for name := range unused {
		delete(g.files.Retained, name)
	}
}

func (s *Stage) Backdrop(name string) (*Backdrop, error) {
	i := pictureIndex(s.cfg, "backdrops", name)
	if i < 0 {
		return nil, fmt.Errorf("backdrop %q not found", name)
	}
	return &Backdrop{picture(s.g.files, "assets/", base.Array(s.cfg, "backdrops")[i].(object))}, nil
}

func (s *Stage) AddBackdrop(name string, file *files.File) (*Backdrop, error) {
	a, err := s.g.addPicture(s.cfg, "backdrops", "assets/", name, file, "sounds", "sprites", "fonts")
	if err != nil {
		return nil, err
	}
	return &Backdrop{a}, nil
}

func (s *Stage) RemoveBackdrop(name string) error {
	i := pictureIndex(s.cfg, "backdrops", name)
	if i < 0 {
		return fmt.Errorf("backdrop %q not found", name)
	}
	s.g.removePicture(&s.g.stage, "backdrops", "backdropIndex", "assets/", i)
	return nil
}

func (s *Sprite) Costume(name string) (*Costume, error) {
	if err := s.checkAttached(); err != nil {
		return nil, err
	}
	i := pictureIndex(s.doc.Config, "costumes", name)
	if i < 0 {
		return nil, fmt.Errorf("costume %q not found", name)
	}
	return &Costume{picture(s.g.files, base.ResourceDir("sprites", s.name), base.Array(s.doc.Config, "costumes")[i].(object))}, nil
}

func (s *Sprite) AddCostume(name string, file *files.File) (*Costume, error) {
	if err := s.checkAttached(); err != nil {
		return nil, err
	}
	a, err := s.g.addPicture(s.doc.Config, "costumes", base.ResourceDir("sprites", s.name), name, file)
	if err != nil {
		return nil, err
	}
	return &Costume{a}, nil
}

// RemoveCostume refuses to change a frame sequence implicitly.
func (s *Sprite) RemoveCostume(name string) error {
	if err := s.checkAttached(); err != nil {
		return err
	}
	i := pictureIndex(s.doc.Config, "costumes", name)
	if i < 0 {
		return fmt.Errorf("costume %q not found", name)
	}
	for _, a := range s.Animations() {
		from := pictureIndex(s.doc.Config, "costumes", a.FrameFrom())
		to := pictureIndex(s.doc.Config, "costumes", a.FrameTo())
		if min(from, to) <= i && i <= max(from, to) {
			return fmt.Errorf("costume %q is used by animation %q", name, a.Name())
		}
	}
	s.g.removePicture(&s.doc, "costumes", "costumeIndex", base.ResourceDir("sprites", s.name), i)
	return nil
}
