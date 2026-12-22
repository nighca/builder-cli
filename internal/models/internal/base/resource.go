package base

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
)

const indexFile = "index.json"

func ResourceDir(kind, name string) string { return "assets/" + kind + "/" + name + "/" }

func (p *View) RequireAsset(dir, rel string) error {
	if !ValidPath(rel) || rel == indexFile {
		return Problem(p.FullPath(dir+indexFile), "", "invalid asset path %q", rel)
	}
	return p.Require(dir + rel)
}

// ReadResources checks names and IDs within a collection. The caller handles the resource format.
func (p *View) ReadResources(kind, schema string, visit func(name string, doc Document) error) error {
	var errs []error
	ids := map[string]string{}
	prefix := "assets/" + kind + "/"
	for file := range p.Paths {
		rest, ok := strings.CutPrefix(file, prefix)
		if !ok {
			continue
		}
		name, child, _ := strings.Cut(rest, "/")
		if child != indexFile {
			continue
		}
		dir := ResourceDir(kind, name)
		doc, err := p.Doc(dir+indexFile, schema)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		cfg := doc.Config
		if id, has := cfg["builder_id"].(string); has {
			if other, dup := ids[id]; dup {
				errs = append(errs, Problem(p.FullPath(file), "/builder_id", "duplicate builder_id %q also used by %s", id, other))
			}
			ids[id] = name
		}

		if err := visit(name, doc); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// TakeAsset transfers ownership of the file to the resource for export.
func (p *View) TakeAsset(dir, rel string) (*files.File, error) {
	if err := p.RequireAsset(dir, rel); err != nil {
		return nil, err
	}
	file := p.Retained[dir+rel]
	delete(p.Retained, dir+rel)
	return file, nil
}

// CheckAvailable protects files outside the model, including directories
// implicitly created by a retained descendant.
func (p View) CheckAvailable(name string) error {
	if !ValidPath(name) {
		return fmt.Errorf("invalid path %q", name)
	}
	for cur := name; cur != "."; cur = path.Dir(cur) {
		if p.Retained[cur] != nil {
			return fmt.Errorf("%q already exists", cur)
		}
	}
	for k := range p.Retained {
		if strings.HasPrefix(k, name+"/") {
			return fmt.Errorf("%q is a directory", name)
		}
	}
	return nil
}

func (p View) CheckResource(kind, name string) error {
	if !ValidPath(name) || strings.Contains(name, "/") {
		return fmt.Errorf("invalid %s resource name %q", kind, name)
	}
	return p.CheckAvailable(ResourceDir(kind, name) + indexFile)
}

// AssetName chooses a free filename without opening the source. Resource
// names are independent of filenames, so two pictures can both use sky.png.
func (p View) AssetName(dir string, file *files.File, reserved ...string) (string, error) {
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	name := info.Name()
	if !ValidPath(name) || strings.Contains(name, "/") {
		return "", fmt.Errorf("invalid asset filename %q", name)
	}
	used := map[string]bool{indexFile: true}
	for _, name := range reserved {
		used[name] = true
	}
	for key := range p.Retained {
		if rel, ok := strings.CutPrefix(key, dir); ok {
			first, _, _ := strings.Cut(rel, "/")
			used[first] = true
		}
	}
	ext := path.Ext(name)
	candidate := name
	for i := 2; used[candidate]; i++ {
		candidate = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(name, ext), i, ext)
	}
	return candidate, nil
}

// ByName returns a new slice of the existing objects in resource name order.
func ByName[T any](items map[string]T) []T {
	out := make([]T, 0, len(items))
	for _, name := range slices.Sorted(maps.Keys(items)) {
		out = append(out, items[name])
	}
	return out
}
