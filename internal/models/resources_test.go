package models_test

import (
	"testing"

	f "github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
)

func TestResourceEdits(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := models.Load(sources(map[string][]byte{
		"builder-meta.json":                       []byte(`{"type":"playground-lesson"}`),
		"index.json":                              []byte(`{"project":{"type":"spx","root":"exercise"},"inEditorPath":"","copilotContext":""}`),
		"main_course.gox":                         []byte(`playVideo "intro"`),
		"exercise/builder-meta.json":              []byte(`{"type":"game","displayName":"Exercise"}`),
		"exercise/assets/index.json":              []byte("{}"),
		"exercise/assets/sounds/pop/index.json":   []byte(`{"builder_id":"s","path":"nested/a.wav"}`),
		"exercise/assets/sounds/pop/nested/a.wav": []byte("audio"),
		"assets/videos/intro/index.json":          []byte(`{"path":"a.mp4","width":640.0,"height":36e1}`),
		"assets/videos/intro/a.mp4":               []byte("original"),
		"assets/images/cover/index.json":          []byte(`{"path":"cover.png"}`),
		"assets/images/cover/cover.png":           []byte("cover"),
	}))
	must(err)
	lesson := p.(*playgroundlesson.Project)
	g := lesson.Embedded()
	if g.DisplayName() != "Exercise" {
		t.Fatal("wrong game project")
	}
	listed := g.Sounds()[0]
	sound, err := g.Sound("pop")
	must(err)
	contents(t, sound.File())[0] = 'X'
	must(sound.SetName("ding"))
	if _, err := g.Sound("pop"); err == nil {
		t.Fatal("old name still resolves")
	}
	renamed, err := g.Sound("ding")
	must(err)
	if listed != sound || sound != renamed {
		t.Fatal("renaming a sound changed its identity")
	}
	const path = "assets/sounds/ding/nested/a.wav"
	if listed.Name() != "ding" || listed.BuilderID() != "s" || listed.ProjectPath() != path || string(contents(t, listed.File())) != "audio" {
		t.Fatal("stale or aliased sound")
	}
	gameFiles, err := g.Files()
	must(err)
	if string(contents(t, gameFiles[path])) != "audio" {
		t.Fatal("wrong embedded asset path")
	}

	video, err := lesson.Video("intro")
	must(err)
	if video.SetFile(f.FromBytes("movie", []byte("bad")), 100, 0) == nil {
		t.Fatal("accepted partial dimensions")
	}
	if w, h := video.Dimensions(); w != 640 || h != 360 || string(contents(t, video.File())) != "original" {
		t.Fatal("failed replacement changed video")
	}
	must(video.SetFile(f.FromBytes("movie", []byte("unknown")), 0, 0))
	if w, h := lesson.Videos()[0].Dimensions(); w != 0 || h != 0 {
		t.Fatal("stale dimensions")
	}
	must(video.SetFile(f.FromBytes("movie", []byte("new")), 800, 600))
	image, err := lesson.Image("cover")
	must(err)
	data := []byte("updated")
	must(image.SetFile(f.FromBytes("copy", data)))
	data[0] = 'X'
	files, err := p.Files()
	must(err)
	reopened, err := models.Load(files)
	must(err)
	l := reopened.(*playgroundlesson.Project)
	v := l.Videos()[0]
	if w, h := v.Dimensions(); w != 800 || h != 600 || string(contents(t, v.File())) != "new" || string(contents(t, l.Images()[0].File())) != "updated" || string(contents(t, files["main_course.gox"])) != `playVideo "intro"` {
		t.Fatal("media round trip failed")
	}
}

func TestLoadInvalidProjectReturnsNil(t *testing.T) {
	for _, kind := range []string{"game", "guided-lesson", "playground-lesson"} {
		t.Run(kind, func(t *testing.T) {
			p, err := models.Load(sources(map[string][]byte{
				"builder-meta.json": []byte(`{"type":"` + kind + `"}`),
				"index.json":        []byte(`{"entrypoint":"/editor"}`),
			}))
			if err == nil || p != nil {
				t.Fatalf("expected nil project and an error, got %T, %v", p, err)
			}
		})
	}
}

func sources(input map[string][]byte) f.Files {
	out := f.Files{}
	for k, v := range input {
		out[k] = f.FromBytes(k, v)
	}
	return out
}

func contents(t *testing.T, file *f.File) []byte {
	t.Helper()
	b, err := file.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return b
}
