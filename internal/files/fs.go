package files

import (
	"fmt"
	"io"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
)

// Files uses slash-separated relative paths. Cloning the map shares file sources.
type Files map[string]*File

func (f Files) Validate() error {
	for _, name := range slices.Sorted(maps.Keys(f)) {
		if !valid(name) {
			return fmt.Errorf("invalid project path %q", name)
		}
		if _, err := f[name].Stat(); err != nil {
			return &fs.PathError{Op: "stat", Path: name, Err: err}
		}
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if _, ok := f[dir]; ok {
				return fmt.Errorf("parent %s is a file", dir)
			}
		}
	}
	return nil
}

func valid(name string) bool {
	return fs.ValidPath(name) && name != "." && !strings.ContainsRune(name, 0)
}

// FromFS indexes regular files without reading their contents.
func FromFS(src fs.FS) (Files, error) {
	out := Files{}
	err := fs.WalkDir(src, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[name] = New(info, func() (fs.File, error) { return src.Open(name) })
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// FS snapshots the paths and exposes a read-only filesystem with implicit directories.
func (f Files) FS() (fs.FS, error) {
	if err := f.Validate(); err != nil {
		return nil, err
	}
	v := view{maps.Clone(f), map[string][]fs.DirEntry{".": nil}}
	for name, file := range f {
		info, _ := file.Stat()
		for {
			dir := path.Dir(name)
			v.dirs[dir] = append(v.dirs[dir], fs.FileInfoToDirEntry(named{info, path.Base(name)}))
			if dir == "." || len(v.dirs[dir]) > 1 {
				break
			}
			name = dir
			info = directoryInfo(name)
		}
	}
	for _, entries := range v.dirs {
		slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	}
	return v, nil
}

type view struct {
	files Files
	dirs  map[string][]fs.DirEntry
}
type named struct {
	fs.FileInfo
	name string
}

func (n named) Name() string { return n.name }

type handle struct {
	fs.File
	info fs.FileInfo
}

func (h handle) Stat() (fs.FileInfo, error) { return h.info, nil }
func (v view) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if entries, ok := v.dirs[name]; ok {
		return &directory{directoryInfo(name), entries}, nil
	}
	f, ok := v.files[name]
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	h, err := f.Open()
	if err != nil {
		return nil, err
	}
	info, _ := f.Stat()
	return handle{h, named{info, path.Base(name)}}, nil
}

func directoryInfo(name string) fileInfo { return fileInfo{path.Base(name), 0, fs.ModeDir | 0555} }

type directory struct {
	info    fileInfo
	entries []fs.DirEntry
}

func (d *directory) Stat() (fs.FileInfo, error) { return d.info, nil }
func (d *directory) Close() error               { return nil }
func (d *directory) Read([]byte) (int, error)   { return 0, fs.ErrInvalid }
func (d *directory) ReadDir(n int) ([]fs.DirEntry, error) {
	if n > 0 && len(d.entries) == 0 {
		return nil, io.EOF
	}
	if n <= 0 || n > len(d.entries) {
		n = len(d.entries)
	}
	out := slices.Clone(d.entries[:n])
	d.entries = d.entries[n:]
	return out, nil
}
