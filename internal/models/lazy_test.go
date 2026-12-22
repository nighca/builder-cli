package models

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/internal/base"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
	"github.com/goplus/builder-cli/internal/storage/localdir"
)

func TestLazyModelExport(t *testing.T) {
	src := sample(t).gameFiles().sources()
	const wav = "assets/sounds/pop/a.wav"
	src["assets/sounds/pop/index.json"] = files.FromBytes("index", []byte(`{"path":"a.wav"}`))
	info, _ := files.FromBytes("audio", nil).Stat()
	opened := 0
	src[wav] = files.New(info, func() (fs.File, error) { opened++; return nil, fs.ErrPermission })
	hash := new(files.MetadataKey[string])
	src[wav].SetMetadata(hash, "test")
	p, err := Load(src)
	must(t, err)
	g := p.(*game.Project)
	must(t, g.SetDisplayName("Updated"))
	sound, err := g.Sound("pop")
	must(t, err)
	must(t, sound.SetName("ding"))
	out, err := g.Files()
	must(t, err)
	f := out["assets/sounds/ding/a.wav"]
	if digest, ok := f.Metadata(hash); opened != 0 || f != src[wav] || !ok || digest != "test" || out[stageFile] != src[stageFile] {
		t.Fatal("export did not reuse sources")
	}
	if _, err = f.Open(); !errors.Is(err, fs.ErrPermission) || opened != 1 {
		t.Fatal(err)
	}
}

func TestRenameAndReadAfterSave(t *testing.T) {
	src := sample(t).gameFiles()
	src["assets/sounds/pop/index.json"] = []byte(`{"path":"a.wav"}`)
	src["assets/sounds/pop/a.wav"] = []byte("audio")
	d, err := localdir.Open(writeDir(t, src))
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	sound := project.(*game.Project).Sounds()[0]
	for _, name := range []string{"ding", "pop"} {
		must(t, sound.SetName(name))
		must(t, d.Save(export(t, project)))
		equal(t, string(contents(t, sound.File())), "audio")
		c, err := d.Preview(export(t, project))
		must(t, err)
		equal(t, c, localdir.Changes{})
	}
}

func TestSwapMediaSources(t *testing.T) {
	src := testFiles{
		metadataFile:             []byte(`{"type":"playground-lesson"}`),
		indexFile:                []byte(`{"project":{"type":"spx","root":"game"},"inEditorPath":"","copilotContext":""}`),
		programFile:              []byte(""),
		"game/builder-meta.json": []byte(`{"type":"game"}`),
		"game/assets/index.json": []byte("{}"),
	}
	for _, name := range []string{"x", "y"} {
		dir := base.ResourceDir("images", name)
		src[dir+indexFile] = []byte(`{"path":"cover.png"}`)
		src[dir+"cover.png"] = []byte(name)
	}
	d, err := localdir.Open(writeDir(t, src))
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	images := project.(*playgroundlesson.Project).Images()
	a, b := images[0], images[1]
	original := a.File()
	must(t, a.SetFile(b.File()))
	must(t, b.SetFile(original))
	must(t, d.Save(export(t, project)))
	equal(t, string(contents(t, a.File())), "y")
	equal(t, string(contents(t, b.File())), "x")
	must(t, d.Save(export(t, project)))
}

func TestRestoreOriginalConfigAfterSave(t *testing.T) {
	src := sample(t).gameFiles()
	src[metadataFile] = []byte("{\n  \"type\": \"game\", \"displayName\": \"Original\", \"extra\": 1e2\n}\n")
	d, err := localdir.Open(writeDir(t, src))
	must(t, err)
	p, err := Load(d.Files())
	must(t, err)
	for _, title := range []string{"Updated", "Original"} {
		must(t, p.SetDisplayName(title))
		must(t, d.Save(export(t, p)))
	}
	equal(t, contents(t, d.Files()[metadataFile]), src[metadataFile])
}

func TestProjectMetadataSetters(t *testing.T) {
	p := load(t, sample(t).gameFiles())
	info, _ := files.FromBytes("preview.png", nil).Stat()
	thumbnail := files.New(info, func() (fs.File, error) {
		t.Fatal("unexpected thumbnail read")
		return nil, fs.ErrPermission
	})
	must(t, p.SetThumbnail(thumbnail))
	if p.SetThumbnail(files.FromBytes("no-extension", nil)) == nil || export(t, p)["builder-thumbnail.png"] != thumbnail {
		t.Fatal("invalid replacement changed thumbnail")
	}
	must(t, p.SetThumbnail(files.FromBytes("cover.jpg", []byte("image"))))
	if export(t, p)["builder-thumbnail.png"] != nil {
		t.Fatal("old thumbnail retained")
	}
	must(t, p.SetAIDescription("summary", "hash"))
	if p.SetAIDescription("changed", "\xff") == nil || p.SetAIDescription("\xff", "changed") == nil {
		t.Fatal("accepted invalid UTF-8")
	}
	out := export(t, p)
	must(t, p.SetAIDescription("summary", "hash"))
	for _, name := range []string{"builder-ai-description.md", "builder-ai-description.hash"} {
		if export(t, p)[name] != out[name] {
			t.Fatal("rewrote unchanged file", name)
		}
	}
	next := archive(t, p)
	equal(t, next.AIDescription(), "summary")
	equal(t, next.AIDescriptionHash(), "hash")
	equal(t, string(contents(t, next.Thumbnail())), "image")
	must(t, next.SetThumbnail(nil))
	if next.Thumbnail() != nil || export(t, next)["builder-thumbnail.jpg"] != nil {
		t.Fatal("thumbnail not removed")
	}
}
