// Package storage reads and writes file collections in directories and XBP archives.
package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
)

// Directory tracks project files for a preview and a guarded in-place save.
type Directory struct {
	dir      string
	original files.Files
	local    map[*files.File]*localFile
	saved    files.Files // Last input identities avoid reopening unchanged external sources.
}

// Files returns a copy of the last saved path map, sharing its lazy sources.
func (d *Directory) Files() files.Files { return maps.Clone(d.original) }

func excluded(name string) bool {
	name = strings.ToLower(name)
	return name == ".git" || name == ".env" || strings.HasPrefix(name, ".env.") || name == ".ds_store"
}

// Local media stays on disk. Reject changes to its backing file before reading.
type localFile struct {
	dir, name string
	info      fs.FileInfo
}

func (l *localFile) open() (fs.File, error) {
	root, err := os.OpenRoot(l.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(l.name)
	if err != nil {
		return nil, &ConflictError{l.name, err}
	}
	info, err := f.Stat()
	if err != nil || !matches(l.info, info) {
		f.Close()
		return nil, &ConflictError{l.name, errors.New("source changed")}
	}
	return f, nil
}

func matches(prev, info fs.FileInfo) bool {
	return os.SameFile(info, prev) && info.Size() == prev.Size() && info.ModTime().Equal(prev.ModTime())
}

// OpenDir indexes regular files without interpreting project data.
// It skips symlinks, .git, .env, .env.* and .DS_Store at any depth.
func OpenDir(dir string) (*Directory, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	d := &Directory{dir: abs, original: files.Files{}, local: map[*files.File]*localFile{}}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if excluded(entry.Name()) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		d.index(name, info)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return d, nil
}

func (d *Directory) index(name string, info fs.FileInfo) {
	l := &localFile{d.dir, name, info}
	file := files.New(info, l.open)
	d.original[name] = file
	d.local[file] = l
}

type Changes struct{ Added, Modified, Removed []string }

func (d *Directory) diff(after files.Files) (Changes, error) {
	before := d.original
	var c Changes
	for _, name := range names(after) {
		if old, ok := before[name]; !ok {
			c.Added = append(c.Added, name)
		} else if old != after[name] && d.saved[name] != after[name] {
			same, err := sameContent(old, after[name])
			if err != nil {
				return Changes{}, err
			}
			if same {
				continue
			}
			c.Modified = append(c.Modified, name)
		}
	}
	for _, name := range names(before) {
		if _, ok := after[name]; !ok {
			c.Removed = append(c.Removed, name)
		}
	}
	return c, nil
}

// Compare only replaced sources. Reusing a file never opens it.
func sameContent(a, b *files.File) (bool, error) {
	ai, _ := a.Stat()
	bi, _ := b.Stat()
	if ai.Size() != bi.Size() {
		return false, nil
	}
	x, err := a.Open()
	if err != nil {
		return false, err
	}
	defer x.Close()
	y, err := b.Open()
	if err != nil {
		return false, err
	}
	defer y.Close()
	var left, right [32768]byte
	for {
		n, e := io.ReadFull(x, left[:])
		m, f := io.ReadFull(y, right[:])
		if e != nil && e != io.EOF && e != io.ErrUnexpectedEOF {
			return false, e
		}
		if f != nil && f != io.EOF && f != io.ErrUnexpectedEOF {
			return false, f
		}
		if !bytes.Equal(left[:n], right[:m]) {
			return false, nil
		}
		if e != nil {
			return true, nil
		}
	}
}

// ConflictError identifies an affected path whose current state does not
// match the snapshot taken when the directory was opened or last saved.
type ConflictError struct {
	Path string
	Err  error
}

func (e *ConflictError) Error() string { return e.Path + ": " + e.Err.Error() }
func (e *ConflictError) Unwrap() error { return e.Err }

// Preview checks the current filesystem without writing. Save repeats the
// check, since the directory may change after a preview.
func (d *Directory) Preview(next files.Files) (Changes, error) { return d.apply(next, false) }

// Save reconciles the directory with a complete file set. Omitting a previously
// included path deletes it. Replacements are atomic per file only.
func (d *Directory) Save(next files.Files) error {
	_, err := d.apply(next, true)
	return err
}

func (d *Directory) apply(next files.Files, write bool) (Changes, error) {
	if err := next.Validate(); err != nil {
		return Changes{}, err
	}
	c, err := d.diff(next)
	if err != nil {
		return Changes{}, err
	}
	root, err := os.OpenRoot(d.dir)
	if err != nil {
		return Changes{}, err
	}
	defer root.Close()
	modes := map[string]fs.FileMode{}
	if err := d.preflight(root, c, modes); err != nil {
		return Changes{}, err
	}
	if write {
		if err := writeChanges(root, c, next, modes); err != nil {
			return Changes{}, err
		}
		for _, name := range c.Removed {
			delete(d.original, name)
		}
		for _, group := range [][]string{c.Added, c.Modified} {
			for _, name := range group {
				info, err := root.Stat(name)
				if err != nil {
					return Changes{}, err
				}
				d.index(name, info)
			}
		}
		// Only rebind a local source if its old path no longer holds that file.
		for name, file := range next {
			if l := d.local[file]; l != nil && next[l.name] != file {
				l.name = name
				l.info, _ = d.original[name].Stat()
			}
		}
		for f, l := range d.local {
			if d.original[l.name] != f && next[l.name] != f {
				delete(d.local, f)
			}
		}
		d.saved = maps.Clone(next)
	}
	return c, nil
}

func (d *Directory) preflight(root *os.Root, c Changes, modes map[string]fs.FileMode) error {
	for _, group := range [][]string{c.Added, c.Modified, c.Removed} {
		for _, name := range group {
			if _, err := filepath.Localize(name); err != nil {
				return err
			}
			for part := name; part != "."; part = path.Dir(part) {
				if excluded(path.Base(part)) {
					return fmt.Errorf("reserved path %q", name)
				}
				info, err := root.Lstat(part)
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err != nil {
					return err
				}
				if info.Mode()&fs.ModeSymlink != 0 {
					return &ConflictError{name, fmt.Errorf("symlink at %q", part)}
				}
				if part == name {
					modes[name] = info.Mode()
				}
			}
			if old, exists := d.original[name]; exists {
				prev, _ := old.Stat()
				info, err := root.Stat(name)
				if err != nil || !matches(prev, info) {
					return &ConflictError{name, errors.New("modified outside the directory snapshot")}
				}
			} else if _, ok := modes[name]; ok {
				return &ConflictError{name, fs.ErrExist}
			}
		}
	}
	return nil
}

func writeChanges(root *os.Root, c Changes, files files.Files, modes map[string]fs.FileMode) error {
	for _, name := range c.Added {
		if err := root.MkdirAll(path.Dir(name), 0755); err != nil {
			return err
		}
		if err := writeNew(root, name, files[name], 0644); err != nil {
			return err
		}
	}
	// Stage replacements before overwriting any source (e.g. swapping two videos).
	var staged []string
	defer func() {
		for _, tmp := range staged {
			root.Remove(tmp)
		}
	}()
	for _, name := range c.Modified {
		tmp := name + ".xb-tmp"
		if err := writeNew(root, tmp, files[name], modes[name].Perm()); err != nil {
			return err
		}
		staged = append(staged, tmp)
	}
	for _, name := range c.Modified {
		if err := root.Rename(staged[0], name); err != nil {
			return err
		}
		staged = staged[1:]
	}
	for _, name := range c.Removed {
		if err := root.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

func writeNew(root *os.Root, name string, data *files.File, mode fs.FileMode) error {
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	src, err := data.Open()
	if err == nil {
		_, err = io.Copy(f, src)
		err = errors.Join(err, src.Close())
	}
	err = errors.Join(err, f.Close())
	if err != nil {
		root.Remove(name)
	}
	return err
}

func names(f files.Files) []string { return slices.Sorted(maps.Keys(f)) }
