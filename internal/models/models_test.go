package models

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sources "github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/guidedlesson"
	"github.com/goplus/builder-cli/internal/models/internal/base"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
	"github.com/goplus/builder-cli/internal/storage/localdir"
	"github.com/goplus/builder-cli/internal/storage/xbp"
	"github.com/goplus/builder/project-spec/tests"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func equal(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func raw(o any) []byte {
	data, err := json.Marshal(o)
	if err != nil {
		panic(err)
	}
	return data
}

func load(t *testing.T, files testFiles) Project {
	t.Helper()
	p, err := Load(files.sources())
	must(t, err)
	return p
}

func snapshot(t *testing.T, p Project) testFiles {
	t.Helper()
	files, err := p.Files()
	must(t, err)
	out := testFiles{}
	for k, v := range files {
		out[k] = contents(t, v)
	}
	return out
}

func archive(t *testing.T, p Project) Project {
	t.Helper()
	var b bytes.Buffer
	src, err := p.Files()
	must(t, err)
	must(t, xbp.Write(&b, src))
	input, err := xbp.Read(bytes.NewReader(b.Bytes()), int64(b.Len()))
	must(t, err)
	q, err := Load(input)
	must(t, err)
	return q
}

type fixture struct {
	Game struct {
		Stage, Sprite, ExpectedSprite object
		EditX                         float64
		Animation                     struct {
			Sprite, Sound, Expected object
			RenameTo                string
		}
	}
	Guided struct {
		Config object
		Prompt string
	}
	Playground struct {
		Config, EmbeddedMetadata, Video object
		Code                            string
	}
}

func sample(t *testing.T) fixture {
	data, err := tests.Fixtures.ReadFile("roundtrip.json")
	must(t, err)
	var f fixture
	must(t, json.Unmarshal(data, &f))
	return f
}

func (f fixture) gameFiles() testFiles {
	return testFiles{metadataFile: raw(f.Playground.EmbeddedMetadata), stageFile: raw(f.Game.Stage), "assets/sprites/Hero/index.json": raw(f.Game.Sprite), "main.spx": []byte("run\n"), "Hero.spx": []byte("// Hero\n")}
}

func TestSharedRoundTrip(t *testing.T) {
	f := sample(t)
	guided := load(t, testFiles{metadataFile: []byte(`{"type":"guided-lesson"}`), indexFile: raw(f.Guided.Config), promptFile: []byte(f.Guided.Prompt)})
	lesson := archive(t, guided).(*guidedlesson.Project)
	equal(t, lesson.Prompt(), f.Guided.Prompt)
	equal(t, lesson.Entrypoint(), f.Guided.Config["entrypoint"])
	must(t, lesson.SetEntrypoint("/start"))
	must(t, lesson.SetPrompt("**next**\n\n"))
	edited := archive(t, lesson).(*guidedlesson.Project)
	equal(t, edited.Entrypoint(), "/start")
	equal(t, edited.Prompt(), "**next**\n\n")

	pl := f.Playground
	prefix := base.String(base.Object(pl.Config, "project"), "root") + "/"
	video := "assets/videos/intro/"
	files := testFiles{metadataFile: []byte(`{"type":"playground-lesson"}`), indexFile: raw(pl.Config), programFile: []byte(pl.Code), video + indexFile: raw(pl.Video), video + base.String(pl.Video, "path"): {0, 1, 2}, "notes.md": []byte("keep me")}
	for k, v := range f.gameFiles() {
		files[prefix+k] = v
	}
	p := load(t, files)
	l := p.(*playgroundlesson.Project)
	equal(t, snapshot(t, l.Embedded()), f.gameFiles())
	for _, current := range []*game.Project{l.Embedded(), load(t, f.gameFiles()).(*game.Project)} {
		hero, err := current.Sprite("Hero")
		must(t, err)
		x, y := hero.Position()
		equal(t, x, f.Game.Sprite["x"])
		must(t, hero.SetPosition(f.Game.EditX, y))
		got := snapshot(t, archive(t, current))
		var sprite object
		must(t, json.Unmarshal(got["assets/sprites/Hero/index.json"], &sprite))
		equal(t, sprite, f.Game.ExpectedSprite)
		equal(t, got[stageFile], raw(f.Game.Stage))
	}
	after := snapshot(t, archive(t, p))
	equal(t, testDiff(t, files, after), localdir.Changes{Modified: []string{prefix + "assets/sprites/Hero/index.json"}})
	must(t, l.SetInEditorPath("/new"))
	must(t, l.SetCopilotContext("explain"))
	must(t, l.SetProgram("new\n"))
	must(t, l.Embedded().SetDisplayName("Edited game"))
	reloaded := archive(t, p).(*playgroundlesson.Project)
	equal(t, reloaded.InEditorPath(), "/new")
	equal(t, reloaded.CopilotContext(), "explain")
	equal(t, reloaded.Program(), "new\n")
	equal(t, reloaded.Embedded().DisplayName(), "Edited game")
	equal(t, reloaded.Embedded().ExtraSettings(), pl.EmbeddedMetadata["extraSettings"])
	videoInfo := reloaded.Videos()[0]
	equal(t, videoInfo.Name(), "intro")
	w, h := videoInfo.Dimensions()
	equal(t, w, 640)
	equal(t, h, 360)
	equal(t, reloaded.Embedded().Type(), ProjectTypeGame)
	equal(t, reloaded.DisplayName(), "")
}

func TestSoundSetName(t *testing.T) {
	f := sample(t)
	a := f.Game.Animation
	files := f.gameFiles()
	maps.Copy(f.Game.Sprite, a.Sprite)
	files["assets/sprites/Hero/index.json"] = raw(f.Game.Sprite)
	files["assets/sprites/Hero/frame.svg"] = []byte("image")
	dir := "assets/sounds/boing/"
	files[dir+indexFile] = raw(a.Sound)
	files[dir+"spring.wav"] = []byte("audio")
	files[dir+"notes"] = []byte("keep")
	p := load(t, files)
	g := p.(*game.Project)
	hero, err := g.Sprite("Hero")
	must(t, err)
	jump := hero.Animations()[0]
	equal(t, jump.Name(), "jump")
	equal(t, jump.BuilderID(), "motion")
	equal(t, jump.FrameFrom(), "up")
	equal(t, jump.FrameTo(), "up")
	equal(t, jump.FrameFPS(), 8.0)
	equal(t, jump.OnStartSound(), "boing")
	equal(t, jump.OnPlaySound(), "")
	sound, err := g.Sound("boing")
	must(t, err)
	if sound.SetName("../escape") == nil {
		t.Fatal("invalid name accepted")
	}
	must(t, sound.SetName(a.RenameTo))
	equal(t, jump.OnStartSound(), a.RenameTo)
	q := archive(t, p)
	got := snapshot(t, q)
	var sprite object
	must(t, json.Unmarshal(got["assets/sprites/Hero/index.json"], &sprite))
	equal(t, base.Object(sprite, "fAnimations")["jump"], a.Expected)
	equal(t, got[dir+"notes"], files[dir+"notes"])
	equal(t, got["assets/sounds/bounce/spring.wav"], []byte("audio"))
	equal(t, q.(*game.Project).Sounds()[0].BuilderID(), a.Sound["builder_id"])
}

func writeDir(t *testing.T, files testFiles) string {
	dir := t.TempDir()
	for name, b := range files {
		file := filepath.Join(dir, name)
		must(t, os.MkdirAll(filepath.Dir(file), 0755))
		must(t, os.WriteFile(file, b, 0644))
	}
	return dir
}

func TestLocalEdits(t *testing.T) {
	files := sample(t).gameFiles()
	const hero = "assets/sprites/Hero/index.json"
	files[hero] = []byte("{\n \"x\":5, \"builder_id\":\"spr-17\", \"extension\":9007199254740993 }\n")
	files["notes.md"] = []byte("untouched\n")
	dir := writeDir(t, files)

	d, err := localdir.Open(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	changes, err := d.Preview(export(t, project))
	must(t, err)
	equal(t, changes, localdir.Changes{})
	must(t, d.Save(export(t, project)))
	equal(t, snapshot(t, project), files)
	g := project.(*game.Project)
	h, err := g.Sprite("Hero")
	must(t, err)
	must(t, h.SetPosition(12, 5))
	must(t, h.SetCollision("rect", 10, 20))
	if h.SetCollision("polygon", 1, 2) == nil {
		t.Fatal("accepted malformed polygon")
	}
	changes, err = d.Preview(export(t, project))
	must(t, err)
	equal(t, changes, localdir.Changes{Modified: []string{hero}})
	must(t, d.Save(export(t, project)))
	must(t, d.Save(export(t, project)))
	again, err := localdir.Open(dir)
	must(t, err)
	againModel, err := Load(again.Files())
	must(t, err)
	updated := snapshot(t, againModel)
	equal(t, testDiff(t, files, updated), changes)
	if !bytes.Contains(updated[hero], []byte("9007199254740993")) {
		t.Fatal("lost precision")
	}
	must(t, os.WriteFile(filepath.Join(dir, hero), []byte("external"), 0644))
	must(t, h.SetPosition(20, 8))
	must(t, g.Stage().SetScript("changed"))
	if err = d.Save(export(t, project)); err == nil {
		t.Fatal("overwrote external edit")
	}
	data, err := os.ReadFile(filepath.Join(dir, "main.spx"))
	must(t, err)
	equal(t, data, files["main.spx"])
}

func TestInvalidInput(t *testing.T) {
	for _, tc := range []struct{ name, data, problem string }{
		{metadataFile, `{"type":"game","type":"game"}`, "duplicate key"},
		{stageFile, `{"zorder":["Ghost"]}`, "#/zorder/0"},
		{stageFile, `{"builder_spriteOrder":["unknown"]}`, "unknown ID"},
		{stageFile, `{"camera":{"on":"Ghost"}}`, "camera/on"},
		{stageFile, `{"backdrops":[{"name":"sky","path":"../secret"}]}`, "invalid asset path"},
		{"assets/sprites/Hero/index.json", `{"x":false}`, "index.json"},
		{"assets/sprites/Bad-Name/index.json", "{}", "invalid sprite"},
		{"assets/sprites/Duplicate/index.json", `{"builder_id":"spr-17"}`, "duplicate builder_id"},
		{"assets/sounds/pop/index.json", `{"path":"gone.wav"}`, "gone.wav"},
		{"assets/sprites/error/index.json", "{}", "invalid sprite"},
		{"assets/sounds/pop/index.json", `{"path":"index.json"}`, "invalid asset path"},
		{"main.spx", string([]byte{255}), "invalid UTF-8"},
		{"../bad", "", "invalid project path"},
	} {
		files := sample(t).gameFiles()
		files[tc.name] = []byte(tc.data)
		if _, err := Load(files.sources()); err == nil || !strings.Contains(err.Error(), tc.problem) {
			t.Errorf("want %s, got %v", tc.problem, err)
		}
	}
}

func TestLocalRename(t *testing.T) {
	files := sample(t).gameFiles()
	files["assets/sounds/pop/index.json"] = []byte(`{"path":"audio/pop.wav"}`)
	files["assets/sounds/pop/audio/pop.wav"] = []byte("sound")
	dir := writeDir(t, files)
	d, err := localdir.Open(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	sound, err := project.(*game.Project).Sound("pop")
	must(t, err)
	must(t, sound.SetName("bell"))
	must(t, d.Save(export(t, project)))
	again, err := localdir.Open(dir)
	must(t, err)
	againModel, err := Load(again.Files())
	must(t, err)
	equal(t, snapshot(t, againModel), snapshot(t, project))
	equal(t, againModel.(*game.Project).Sounds()[0].Name(), "bell")
}

func TestMetadata(t *testing.T) {
	files := sample(t).gameFiles()
	files[metadataFile] = []byte(`{"type":"game","extension":{"theme":"dark"}}`)
	p := load(t, files)
	must(t, p.SetDisplayName("Sky"))
	must(t, p.SetDescription("A game"))
	must(t, p.SetInstructions("Jump"))
	equal(t, p.DisplayName(), "Sky")
	settings := object{"artStyle": "pixel-art"}
	must(t, p.SetExtraSettings(settings))
	settings["artStyle"] = "bad"
	if p.SetExtraSettings(settings) == nil {
		t.Fatal("accepted invalid settings")
	}
	p.ExtraSettings()["artStyle"] = "bad"
	project := archive(t, p)
	equal(t, project.DisplayName(), "Sky")
	equal(t, project.Description(), "A game")
	equal(t, project.Instructions(), "Jump")
	equal(t, project.ExtraSettings()["artStyle"], "pixel-art")
	var metadata object
	must(t, json.Unmarshal(snapshot(t, project)[metadataFile], &metadata))
	equal(t, metadata["extension"], object{"theme": "dark"})
}

type testFiles map[string][]byte

func (input testFiles) sources() sources.Files {
	out := sources.Files{}
	for k, v := range input {
		out[k] = sources.FromBytes(k, v)
	}
	return out
}

func contents(t *testing.T, file *sources.File) []byte {
	t.Helper()
	b, err := file.ReadAll()
	must(t, err)
	return b
}

func testDiff(t *testing.T, a, b testFiles) localdir.Changes {
	t.Helper()
	dir, err := localdir.Open(writeDir(t, a))
	must(t, err)
	c, err := dir.Preview(b.sources())
	must(t, err)
	return c
}

type object = map[string]any

const (
	metadataFile = "builder-meta.json"
	stageFile    = "assets/index.json"
	indexFile    = "index.json"
	promptFile   = "prompt.md"
	programFile  = "main_course.gox"
	stageScript  = "main.spx"
)

func export(t *testing.T, p Project) sources.Files {
	t.Helper()
	src, err := p.Files()
	must(t, err)
	return src
}
