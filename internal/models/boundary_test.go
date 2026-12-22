package models

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
	"github.com/goplus/builder-cli/internal/storage"
)

func TestDirectoryProjectFiles(t *testing.T) {
	files := sample(t).gameFiles()
	files["builder-thumbnail.png"] = []byte("thumb")
	files["builder-ai-description.md"] = []byte("summary")
	files["builder-ai-description.hash"] = []byte("hash")
	files["assets/sounds/pop/index.json"] = []byte(`{"path":"clips/bell.wav"}`)
	files["assets/sounds/pop/clips/bell.wav"] = []byte("sound")
	files["assets/fonts/Mono/index.json"] = []byte(`{"faces":[{"path":"mono.ttf"}]}`)
	files["assets/fonts/Mono/mono.ttf"] = []byte("font")
	for _, name := range []string{"README.md", "draft.spx", "assets/sounds/pop/notes.md", "assets/future/data.bin"} {
		files[name] = []byte("private")
	}
	dir := writeDir(t, files)
	for _, name := range []string{".env", "assets/sprites/Hero/.DS_Store"} {
		must(t, os.WriteFile(filepath.Join(dir, name), []byte("private"), 0600))
	}
	d, err := storage.OpenDir(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)

	equal(t, project.AIDescription(), "summary")
	equal(t, project.AIDescriptionHash(), "hash")
	equal(t, string(contents(t, project.Thumbnail())), "thumb")
	contents(t, project.Thumbnail())[0] = 'X'
	equal(t, snapshot(t, project), files)
	equal(t, snapshot(t, archive(t, project)), files)
	sound, err := project.(*game.Project).Sound("pop")
	must(t, err)
	must(t, sound.SetName("bell"))
	must(t, d.Save(export(t, project)))
	b, err := os.ReadFile(filepath.Join(dir, "assets/sounds/pop/notes.md"))
	must(t, err)
	equal(t, string(b), "private")
}

func TestStage(t *testing.T) {
	files := sample(t).gameFiles()
	files[stageFile] = []byte(`{"map":{"width":800,"height":600,"mode":"repeat"},"backdrops":[{"name":"Sky","path":"sky.png"}],"zorder":["Hero"]}`)
	files["assets/sky.png"] = []byte("image")
	g := load(t, files).(*game.Project)
	stage := g.Stage()
	equal(t, stage.Script(), string(files[stageScript]))
	equal(t, stage.MapMode(), "repeat")
	equal(t, stage.MapSize(), &game.Size{Width: 800, Height: 600})
	equal(t, stage.Backdrops()[0].Name(), "Sky")
	stage.MapSize().Width = 1
	stage.DrawingOrder()[0].Name = "other"
	equal(t, stage.MapSize().Width, 800.0)
	equal(t, stage.DrawingOrder()[0].Name, "Hero")
	must(t, g.Stage().SetScript("updated"))
	equal(t, stage.Script(), "updated")
	files[stageScript] = []byte("updated")
	equal(t, snapshot(t, archive(t, g)), files)
}

func TestResourceViews(t *testing.T) {
	files := sample(t).gameFiles()
	files[stageFile] = []byte(`{"run":{"width":640,"height":360},"builder_spriteOrder":["z","spr-17"],"zorder":["Hero","Zed"],"camera":{"on":"Hero"}}`)
	files["assets/sprites/Zed/index.json"] = []byte(`{"builder_id":"z","collisionPivot":{"y":3}}`)
	files["assets/sprites/Other/index.json"] = []byte("{}")
	p := load(t, files)
	g := p.(*game.Project)
	stage := g.Stage()
	equal(t, stage.DrawingOrder(), []game.Layer{{Name: "Hero"}, {Name: "Zed"}})
	equal(t, stage.CameraTarget(), "Hero")
	equal(t, stage.Viewport(), &game.Size{Width: 640, Height: 360})
	if stage.MapSize() != nil {
		t.Fatal("invented map dimensions")
	}
	sprites := g.Sprites()
	equal(t, []string{sprites[0].Name(), sprites[1].Name(), sprites[2].Name()}, []string{"Other", "Zed", "Hero"})
	zed := sprites[1]
	equal(t, zed.PhysicsMode(), "no")
	equal(t, zed.RotationStyle(), "normal")
	x, y := zed.CollisionPivot()
	equal(t, x, 0.0)
	equal(t, y, 3.0)
	shape, params := zed.Collision()
	equal(t, shape, "none")
	must(t, zed.SetScript(zed.Script()))
	must(t, zed.SetCollision(shape, params...))
	equal(t, snapshot(t, p), files)
	must(t, zed.SetPosition(9, 8))
	must(t, zed.SetCollision("rect", 3, 4))
	byName, err := g.Sprite("Zed")
	must(t, err)
	x, y = byName.Position()
	equal(t, x, 9.0)
	equal(t, y, 8.0)
	shape, params = byName.Collision()
	equal(t, shape, "rect")
	equal(t, params, []float64{3, 4})
}

func loadValidationErrors(t *testing.T, src files.Files) []ValidationError {
	t.Helper()
	p, err := Load(src)
	if p != nil || err == nil {
		t.Fatalf("expected a failed load, got %v, %v", p, err)
	}
	var issues []ValidationError
	var collect func(error)
	collect = func(err error) {
		switch e := err.(type) {
		case ValidationError:
			issues = append(issues, e)
		case interface{ Unwrap() []error }:
			for _, child := range e.Unwrap() {
				collect(child)
			}
		default:
			t.Fatalf("unexpected load error: %v", err)
		}
	}
	collect(err)
	return issues
}

func TestValidationErrors(t *testing.T) {
	files := sample(t).gameFiles()
	load(t, files)
	files[stageFile] = []byte(`{"camera":{"on":"Ghost"},"zorder":["Missing"]}`)
	dir := writeDir(t, files)
	source, err := storage.OpenDir(dir)
	must(t, err)
	issues := loadValidationErrors(t, source.Files())
	equal(t, len(issues), 2)
	equal(t, issues[0].Path, stageFile)
	equal(t, issues[0].Pointer, "/camera/on")
	equal(t, issues[1].Pointer, "/zorder/0")
	if _, err = storage.OpenDir(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("expected filesystem error")
	}
	files[stageFile] = []byte(`{"run":{"width":1}}`)
	files["assets/sprites/Hero/index.json"] = []byte(`{"x":"oops"}`)
	issues = loadValidationErrors(t, files.sources())
	equal(t, len(issues), 2)
	equal(t, issues[0].Pointer, "/run")
	equal(t, issues[1].Pointer, "/x")
	files[stageFile] = []byte("{}")
	files["assets/sprites/Hero/index.json"] = []byte(`{"fAnimations":{"a~/b":{"frameFrom":"bad","frameTo":"missing"}}}`)
	issues = loadValidationErrors(t, files.sources())
	equal(t, len(issues), 2)
	equal(t, issues[0].Pointer, "/fAnimations/a~0~1b/frameFrom")
}

func TestLocalTilemaps(t *testing.T) {
	for _, tile := range []string{"old.json", "levels/one"} {
		files := sample(t).gameFiles()
		files[stageFile] = raw(object{"tilemapPath": tile})
		files["assets/tilemaps/texture.png"] = []byte("opaque")
		if tile == "old.json" {
			files["assets/old.json"] = []byte("{}")
		} else {
			files["assets/levels/one/tilemap.json"] = []byte("{}")
			files["assets/levels/one/decorator.json"] = []byte("{}")
		}
		d, err := storage.OpenDir(writeDir(t, files))
		must(t, err)
		project, err := Load(d.Files())
		must(t, err)
		equal(t, project.(*game.Project).Stage().TilemapPath(), tile)
		equal(t, snapshot(t, archive(t, project)), files)
	}
}

func TestEmbeddedDirectory(t *testing.T) {
	f := sample(t)
	files := testFiles{
		metadataFile: []byte(`{"type":"playground-lesson"}`),
		indexFile:    raw(f.Playground.Config),
		programFile:  []byte(f.Playground.Code),
	}
	for name, b := range f.gameFiles() {
		files["exercise/"+name] = b
	}
	dir := writeDir(t, files)
	must(t, os.WriteFile(filepath.Join(dir, "exercise", "notes.md"), []byte("private"), 0600))
	d, err := storage.OpenDir(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	g := project.(*playgroundlesson.Project).Embedded()
	must(t, g.Sprites()[0].SetPosition(8, 7))
	changes, err := d.Preview(export(t, project))
	must(t, err)
	equal(t, changes, storage.Changes{Modified: []string{"exercise/assets/sprites/Hero/index.json"}})
	must(t, d.Save(export(t, project)))
	inner := project.(*playgroundlesson.Project).Embedded()
	standalone, err := storage.OpenDir(filepath.Join(dir, "exercise"))
	must(t, err)
	standaloneModel, err := Load(standalone.Files())
	must(t, err)
	equal(t, snapshot(t, archive(t, inner)), snapshot(t, standaloneModel))
	must(t, os.WriteFile(filepath.Join(dir, "exercise", stageFile), []byte(`{"zorder":["bad"]}`), 0644))
	source, err := storage.OpenDir(dir)
	must(t, err)
	issues := loadValidationErrors(t, source.Files())
	equal(t, len(issues), 1)
	equal(t, issues[0].Path, "exercise/"+stageFile)
	equal(t, issues[0].Pointer, "/zorder/0")
}

func TestSoundRenameConflict(t *testing.T) {
	files := sample(t).gameFiles()
	files["assets/sounds/pop/index.json"] = []byte(`{"path":"sample.wav"}`)
	files["assets/sounds/pop/sample.wav"] = []byte("sound")

	dir := writeDir(t, files)
	d, err := storage.OpenDir(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	g := project.(*game.Project)
	sound, err := g.Sound("pop")
	must(t, err)
	must(t, sound.SetName("ding"))
	// A file created after loading must never be overwritten.
	files["assets/sounds/ding/sample.wav"] = []byte("private")
	must(t, os.MkdirAll(filepath.Join(dir, "assets/sounds/ding"), 0755))
	must(t, os.WriteFile(filepath.Join(dir, "assets/sounds/ding/sample.wav"), []byte("private"), 0644))
	_, err = d.Preview(export(t, project))
	for _, conflict := range []error{err, d.Save(export(t, project))} {
		checkConflict(t, conflict, "assets/sounds/ding/sample.wav")
		if !errors.Is(conflict, fs.ErrExist) {
			t.Fatal(conflict)
		}
	}
	for name, want := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		must(t, err)
		equal(t, data, want)
	}
}

func TestNestedGameFileScope(t *testing.T) {
	const dir = "units/game/"
	const thumb = "builder-thumbnail.png"
	files := testFiles{
		metadataFile:               []byte(`{"type":"playground-lesson"}`),
		indexFile:                  []byte(`{"project":{"type":"spx","root":"units/game"},"inEditorPath":"","copilotContext":""}`),
		programFile:                []byte("lesson"),
		thumb:                      []byte("outer"),
		dir + thumb:                []byte("inner"),
		dir + metadataFile:         []byte(`{"type":"game"}`),
		dir + stageFile:            []byte("{}"),
		"units/game-copy/main.spx": []byte("other"),
	}
	lesson := load(t, files).(*playgroundlesson.Project)
	game := lesson.Embedded()
	equal(t, string(contents(t, lesson.Thumbnail())), "outer")
	equal(t, string(contents(t, game.Thumbnail())), "inner")
	must(t, game.Stage().SetScript("updated"))
	files[dir+stageScript] = []byte("updated")
	equal(t, snapshot(t, lesson), files)
	equal(t, snapshot(t, archive(t, game)), testFiles{
		thumb: files[dir+thumb], metadataFile: files[dir+metadataFile],
		stageFile: files[dir+stageFile], stageScript: files[dir+stageScript],
	})
	files[dir+stageFile] = []byte(`{"camera":{"on":"Missing"}}`)
	issues := loadValidationErrors(t, files.sources())
	equal(t, len(issues), 1)
	equal(t, issues[0].Path, dir+stageFile)
}
