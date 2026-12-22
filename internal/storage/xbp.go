package storage

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"

	"github.com/goplus/builder-cli/internal/files"
)

const maxXBPBytes uint64 = 512 << 20

// ReadXBP indexes a ZIP archive. Keep r open while using the files.
// The total uncompressed payload may not exceed 512 MiB.
func ReadXBP(r io.ReaderAt, size int64) (files.Files, error) {
	z, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	remaining := maxXBPBytes
	src := files.Files{}
	for _, f := range z.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("invalid archive path %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		if _, dup := src[name]; dup || !f.Mode().IsRegular() {
			return nil, fmt.Errorf("duplicate or irregular entry %q", name)
		}
		if f.UncompressedSize64 > remaining {
			return nil, fmt.Errorf("XBP exceeds byte limit at %s", name)
		}
		remaining -= f.UncompressedSize64
		src[name] = files.New(f.FileInfo(), func() (fs.File, error) {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			return entry{r, f.FileInfo()}, nil
		})
	}
	if err := src.Validate(); err != nil {
		return nil, err
	}
	return src, nil
}

// WriteXBP streams entries in deterministic path order.
func WriteXBP(w io.Writer, src files.Files) error {
	if err := src.Validate(); err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, name := range names(src) {
		dst, err := z.Create(name)
		if err != nil {
			return err
		}
		src, err := src[name].Open()
		if err != nil {
			return err
		}
		_, err = io.Copy(dst, src)
		if err = errors.Join(err, src.Close()); err != nil {
			return err
		}
	}
	return z.Close()
}

type entry struct {
	io.ReadCloser
	info fs.FileInfo
}

func (e entry) Stat() (fs.FileInfo, error) { return e.info, nil }
