package playgroundlesson

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strconv"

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

// ProjectPath is relative to the lesson root.
func (a *resource) ProjectPath() string { return a.path }

// File returns a reusable source without opening the media.
func (a *resource) File() *files.File { return a.media }

type Image struct{ *resource }

func (l *Project) image(r *resource) *Image { return &Image{r} }
func (l *Project) Images() []*Image         { return list(l.images, l.image) }
func (l *Project) Image(name string) (*Image, error) {
	r, ok := l.images[name]
	if !ok {
		return nil, fmt.Errorf("image %q not found", name)
	}
	return l.image(r), nil
}

// SetFile sets the image file without changing the resource name or path.
func (i *Image) SetFile(file *files.File) error {
	if _, err := file.Stat(); err != nil {
		return err
	}
	i.media = file
	return nil
}

type Video struct{ *resource }

func (l *Project) video(r *resource) *Video { return &Video{r} }
func (l *Project) Videos() []*Video         { return list(l.videos, l.video) }
func (l *Project) Video(name string) (*Video, error) {
	r, ok := l.videos[name]
	if !ok {
		return nil, fmt.Errorf("video %q not found", name)
	}
	return l.video(r), nil
}

// Dimensions returns pixel dimensions, or (0, 0) when unknown.
func (v *Video) Dimensions() (width, height int) {
	width, _ = dimension(v.doc.Config["width"])
	height, _ = dimension(v.doc.Config["height"])
	return
}

// SetFile changes the video and its dimensions together. Pass (0, 0) to
// clear stale dimensions when the new size is unknown.
func (v *Video) SetFile(file *files.File, width, height int) error {
	if _, err := file.Stat(); err != nil {
		return err
	}
	if width == 0 && height == 0 {
		delete(v.doc.Config, "width")
		delete(v.doc.Config, "height")
	} else if width > 0 && height > 0 {
		if w, h := v.Dimensions(); w != width || h != height {
			v.doc.Config["width"] = json.Number(strconv.Itoa(width))
			v.doc.Config["height"] = json.Number(strconv.Itoa(height))
		}
	} else {
		return fmt.Errorf("video %q: dimensions must both be positive or both zero", v.name)
	}
	v.media = file
	return nil
}

func (rs resources) export(out files.Files, kind string) error {
	for _, r := range rs {
		if err := r.doc.Export(out, base.ResourceDir(kind, r.name)+indexFile); err != nil {
			return err
		}
		out[r.path] = r.media
	}
	return nil
}

func list[T any](records resources, handle func(*resource) T) []T {
	out := make([]T, 0, len(records))
	for _, name := range slices.Sorted(maps.Keys(records)) {
		out = append(out, handle(records[name]))
	}
	return out
}

func loadMedia(p *base.View, kind, schema string) (resources, error) {
	out := resources{}
	err := p.ReadResources(kind, schema, func(name string, doc base.Document) error {
		dir := base.ResourceDir(kind, name)
		cfg := doc.Config
		if kind == "videos" {
			file := p.FullPath(dir + indexFile)
			var errs []error
			for _, key := range []string{"width", "height"} {
				if v, ok := cfg[key]; ok {
					if _, ok := dimension(v); !ok {
						errs = append(errs, base.Problem(file, "/"+key, "dimension outside int range"))
					}
				}
			}
			if len(errs) > 0 {
				return errors.Join(errs...)
			}
		}
		rel := base.String(cfg, "path")
		media, err := p.TakeAsset(dir, rel)
		if err != nil {
			return err
		}
		out[name] = &resource{name: name, doc: doc, media: media, path: dir + rel}
		return nil
	})
	return out, err
}

// JSON Schema integers can use decimal or exponent notation.
func dimension(v any) (int, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	if i, err := strconv.Atoi(n.String()); err == nil {
		return i, true
	}
	r, ok := new(big.Rat).SetString(n.String())
	if !ok || !r.IsInt() || r.Num().BitLen() >= strconv.IntSize {
		return 0, false
	}
	return int(r.Num().Int64()), true
}

func (l *Project) newMedia(kind, name string, file *files.File) (*resource, error) {
	if err := l.files.CheckResource(kind+"s", name); err != nil {
		return nil, err
	}
	dir := base.ResourceDir(kind+"s", name)
	rel, err := l.files.AssetName(dir, file)
	if err != nil {
		return nil, err
	}
	doc := base.NewDocument("playground-lesson/"+kind, map[string]any{"path": rel})
	return &resource{name: name, doc: doc, media: file, path: dir + rel}, nil
}

func (l *Project) AddImage(name string, file *files.File) (*Image, error) {
	if l.images[name] != nil {
		return nil, fmt.Errorf("duplicate image %q", name)
	}
	r, err := l.newMedia("image", name, file)
	if err != nil {
		return nil, err
	}
	l.images[name] = r
	return l.image(r), nil
}

func (l *Project) RemoveImage(name string) error {
	if _, err := l.Image(name); err != nil {
		return err
	}
	delete(l.images, name)
	return nil
}

func (l *Project) AddVideo(name string, file *files.File, width, height int) (*Video, error) {
	if l.videos[name] != nil {
		return nil, fmt.Errorf("duplicate video %q", name)
	}
	r, err := l.newMedia("video", name, file)
	if err != nil {
		return nil, err
	}
	video := l.video(r)
	if err := video.SetFile(file, width, height); err != nil {
		return nil, err
	}
	l.videos[name] = r
	return video, nil
}

func (l *Project) RemoveVideo(name string) error {
	if _, err := l.Video(name); err != nil {
		return err
	}
	delete(l.videos, name)
	return nil
}
