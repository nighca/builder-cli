// Package files maps project-relative paths to reusable, lazy files.
package files

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"path"
	"sync"
	"time"
)

// File is a reusable source. Each Open returns a fresh handle owned by the caller.
// Keep the backing data available and stable for the lifetime of the source.
// Share a *File across paths. Do not copy the File value after first use.
type File struct {
	info     fs.FileInfo
	open     func() (fs.File, error)
	metadata sync.Map
}

// New creates a reusable source without opening it. Each call to open must return a fresh handle.
func New(info fs.FileInfo, open func() (fs.File, error)) *File {
	return &File{info: info, open: open}
}

func (f *File) Stat() (fs.FileInfo, error) {
	if f == nil || f.info == nil || f.open == nil || !f.info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	return f.info, nil
}

func (f *File) Open() (fs.File, error) {
	if _, err := f.Stat(); err != nil {
		return nil, err
	}
	return f.open()
}

func (f *File) ReadAll() ([]byte, error) {
	h, err := f.Open()
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(h)
	return b, errors.Join(err, h.Close())
}

// FromBytes copies data. The name is advisory, the path in Files takes precedence.
func FromBytes(name string, data []byte) *File {
	b := bytes.Clone(data)
	info := fileInfo{path.Base(name), int64(len(b)), 0444}
	return New(info, func() (fs.File, error) { return &memory{bytes.NewReader(b), info}, nil })
}

type memory struct {
	*bytes.Reader
	info fileInfo
}

func (m *memory) Close() error               { return nil }
func (m *memory) Stat() (fs.FileInfo, error) { return m.info, nil }

type fileInfo struct {
	name string
	size int64
	mode fs.FileMode
}

func (i fileInfo) Name() string       { return i.name }
func (i fileInfo) Size() int64        { return i.size }
func (i fileInfo) IsDir() bool        { return i.mode.IsDir() }
func (i fileInfo) Mode() fs.FileMode  { return i.mode }
func (i fileInfo) ModTime() time.Time { return time.Time{} }
func (i fileInfo) Sys() any           { return nil }
