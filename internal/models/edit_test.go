package models

import (
	"encoding/json"
	"io/fs"
	"math"
	"slices"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/models/playgroundlesson"
	"github.com/goplus/builder-cli/internal/storage/localdir"
)

func reject(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("unexpected successful edit")
	}
}

func TestStageSettings(t *testing.T) {
	src := sample(t).gameFiles()
	src[stageFile] = []byte(`{"map":{"custom":1},"run":{"custom":true},"camera":{"zoom":3}}`)
	src["assets/one/tilemap.json"] = []byte("{}")
	src["assets/old.json"] = []byte("{}")
	g := load(t, src).(*game.Project)
	stage := g.Stage()
	v := &game.Size{Width: 640, Height: 360}
	must(t, stage.SetViewport(v))
	v.Width = 1
	equal(t, g.Stage().Viewport().Width, 640.0)
	must(t, stage.SetMapMode("repeat"))
	must(t, stage.SetMapSize(&game.Size{Width: 800, Height: 600}))
	must(t, stage.SetCameraTarget("Hero"))
	must(t, stage.SetTilemapPath("old.json"))
	must(t, stage.SetTilemapPath("one"))
	before := snapshot(t, g)
	reject(t, stage.SetMapMode("wrong"))
	reject(t, stage.SetViewport(&game.Size{Width: math.Inf(1)}))
	reject(t, stage.SetMapSize(&game.Size{Height: math.NaN()}))
	reject(t, stage.SetCameraTarget("missing"))
	for _, path := range []string{"index.json", "../one", "missing", "one/"} {
		reject(t, stage.SetTilemapPath(path))
	}
	equal(t, snapshot(t, g), before)
	saved := archive(t, g).(*game.Project).Stage()
	equal(t, saved.Viewport(), &game.Size{Width: 640, Height: 360})
	equal(t, saved.MapSize(), &game.Size{Width: 800, Height: 600})
	equal(t, saved.MapMode(), "repeat")
	equal(t, saved.CameraTarget(), "Hero")
	equal(t, saved.TilemapPath(), "one")
	must(t, stage.SetViewport(nil))
	must(t, stage.SetMapSize(nil))
	equal(t, stage.MapMode(), "repeat")
	must(t, stage.SetMapMode(""))
	must(t, stage.SetCameraTarget(""))
	must(t, stage.SetTilemapPath(""))
	equal(t, snapshot(t, archive(t, g)), src)
}

// Collection methods copy the slice but share its objects with the owner.
func checkResource[T interface {
	comparable
	Name() string
}](t *testing.T, want T, get func(string) (T, error), list func() []T) {
	t.Helper()
	got, err := get(want.Name())
	must(t, err)
	items := list()
	i := slices.Index(items, want)
	if got != want || i < 0 {
		t.Fatalf("%T %q has different objects in the same project", want, want.Name())
	}
	var zero T
	items[i] = zero
	if list()[i] != want {
		t.Fatalf("changing the returned slice affected %T %q", want, want.Name())
	}
}

func TestGameCollections(t *testing.T) {
	src := sample(t).gameFiles()
	src[stageFile] = []byte(`{"zorder":["Hero"]}`)
	src["assets/sky.png"] = []byte("keep")
	src["assets/sprites/Cat/note.md"] = []byte("keep")
	d, err := localdir.Open(writeDir(t, src))
	must(t, err)
	p, err := Load(d.Files())
	must(t, err)
	g := p.(*game.Project)
	stage := g.Stage()
	img := files.FromBytes("sky.png", []byte("picture"))
	sky, err := stage.AddBackdrop("Level 1/Day", img)
	must(t, err)
	equal(t, sky.ProjectPath(), "assets/sky-2.png")
	cat, err := g.AddSprite("Cat")
	must(t, err)
	must(t, cat.SetScript("// cat"))
	must(t, stage.SetCameraTarget(cat.Name()))
	idle, err := cat.AddCostume("idle", img)
	must(t, err)
	_, err = cat.AddCostume("jump", img)
	must(t, err)
	move, err := cat.AddAnimation("move", "idle", "jump")
	must(t, err)
	monitor, err := stage.AddMonitor("Cat", "Cat", "x")
	must(t, err)
	sound, err := g.AddSound("pop", files.FromBytes("a.wav", []byte("pop")))
	must(t, err)
	must(t, sound.SetName("ping"))
	font, err := g.AddFont("Mono", files.FromBytes("mono.ttf", []byte("font")))
	must(t, err)
	equal(t, g.Stage() == stage, true)
	checkResource(t, sky, stage.Backdrop, stage.Backdrops)
	checkResource(t, monitor, stage.Monitor, stage.Monitors)
	checkResource(t, cat, g.Sprite, g.Sprites)
	checkResource(t, idle, cat.Costume, cat.Costumes)
	checkResource(t, move, cat.Animation, cat.Animations)
	checkResource(t, sound, g.Sound, g.Sounds)
	checkResource(t, font, g.Font, g.Fonts)
	must(t, d.Save(export(t, g)))
	reopened, err := Load(d.Files())
	must(t, err)
	g = archive(t, reopened).(*game.Project)
	equal(t, g.Stage() != stage, true)
	stage = g.Stage()
	checkResource(t, stage.Backdrops()[0], stage.Backdrop, stage.Backdrops)
	checkResource(t, stage.Monitors()[0], stage.Monitor, stage.Monitors)
	checkResource(t, g.Sounds()[0], g.Sound, g.Sounds)
	checkResource(t, g.Fonts()[0], g.Font, g.Fonts)
	equal(t, stage.DrawingOrder(), []game.Layer{{Name: "Hero"}, {Name: "Cat"}, {Name: "Cat", IsMonitor: true}})
	m, err := stage.Monitor("Cat")
	must(t, err)
	equal(t, m.Target(), "Cat")
	equal(t, m.Property(), "x")
	cat, err = g.Sprite("Cat")
	must(t, err)
	checkResource(t, cat, g.Sprite, g.Sprites)
	checkResource(t, cat.Costumes()[0], cat.Costume, cat.Costumes)
	checkResource(t, cat.Animations()[0], cat.Animation, cat.Animations)
	equal(t, cat.Script(), "// cat")
	equal(t, cat.Costumes()[1].ProjectPath(), "assets/sprites/Cat/sky-2.png")
	equal(t, cat.Animations()[0].FrameTo(), "jump")
	equal(t, g.Sounds()[0].Name(), "ping")
	equal(t, g.Fonts()[0].Name(), "Mono")
	before := snapshot(t, g)
	reject(t, g.RemoveSprite("Cat"))
	reject(t, cat.RemoveCostume("idle"))
	equal(t, snapshot(t, g), before)
	must(t, cat.RemoveAnimation("move"))
	must(t, cat.RemoveCostume("idle"))
	must(t, stage.RemoveMonitor("Cat"))
	must(t, g.RemoveSprite("Cat"))
	equal(t, stage.CameraTarget(), "")
	must(t, g.RemoveFont("Mono"))
	must(t, g.RemoveSound("ping"))
	must(t, stage.RemoveBackdrop("Level 1/Day"))
	must(t, d.Save(export(t, g)))
	reopened, err = Load(d.Files())
	must(t, err)
	equal(t, len(reopened.(*game.Project).Sprites()), 1)
	out := snapshot(t, reopened)
	equal(t, string(out["assets/sky.png"]), "keep")
	equal(t, string(out["assets/sprites/Cat/note.md"]), "keep")
	// After reopening the project, the stage is a fresh edit and may be reformatted.
	equal(t, string(out[stageFile]), string(src[stageFile])+"\n")
	delete(out, stageFile)
	delete(src, stageFile)
	equal(t, out, src)
}

func TestRemoveReferencesAndSharedMedia(t *testing.T) {
	src := sample(t).gameFiles()
	src[stageFile] = []byte(`{
        "builder_spriteOrder":["spr"], "builder_soundOrder":["snd"],
        "fontPreferences":["Mono","default"],
        "zorder":["Hero",{"type":"monitor","name":"score","x":0,"y":0,"target":"","mode":1,"label":"Score","val":"score","visible":true,"fontPreferences":["Mono"]}],
        "backdropIndex":1, "backdrops":[{"name":"A","path":"shared.png"},{"name":"B","path":"shared.png"},{"name":"C","path":"sprites/Hero/c.png"}]
    }`)
	src["assets/shared.png"] = []byte("shared")
	src["assets/fonts/Mono/index.json"] = []byte(`{"faces":[{"path":"mono.ttf"}]}`)
	src["assets/fonts/Mono/mono.ttf"] = []byte("font")
	src["assets/sounds/pop/index.json"] = []byte(`{"builder_id":"snd","path":"a.wav"}`)
	src["assets/sounds/pop/a.wav"] = []byte("sound")
	src["assets/sprites/Hero/index.json"] = []byte(`{
        "builder_id":"spr","costumeIndex":2,
        "costumes":[{"name":"a","path":"c.png"},{"name":"b","path":"c.png"},{"name":"c","path":"c.png"}],
        "fAnimations":{"dance":{"frameFrom":"a","frameTo":"c","onStart":{"play":"pop"},"onPlay":{"play":"pop"}}},
        "defaultAnimation":"dance","animBindings":{"idle":"dance"}
    }`)
	src["assets/sprites/Hero/c.png"] = []byte("costume")
	g := load(t, src).(*game.Project)
	hero := g.Sprites()[0]
	a := hero.Animations()[0]
	must(t, g.RemoveFont("Mono"))
	must(t, g.RemoveSound("pop"))
	equal(t, a.OnStartSound(), "")
	equal(t, a.OnPlaySound(), "")
	reject(t, hero.RemoveCostume("b"))
	must(t, hero.RemoveAnimation("dance"))
	must(t, hero.RemoveCostume("b"))
	must(t, g.Stage().RemoveBackdrop("A"))
	out := snapshot(t, archive(t, g))
	var stage, sprite object
	must(t, json.Unmarshal(out[stageFile], &stage))
	must(t, json.Unmarshal(out["assets/sprites/Hero/index.json"], &sprite))
	equal(t, stage["backdropIndex"], 0.0)
	equal(t, sprite["costumeIndex"], 1.0)
	equal(t, stage["fontPreferences"], []any{"default"})
	equal(t, string(out["assets/shared.png"]), "shared")
	must(t, g.Stage().RemoveBackdrop("B"))
	must(t, g.RemoveSprite("Hero"))
	out = snapshot(t, archive(t, g))
	equal(t, string(out["assets/sprites/Hero/c.png"]), "costume")
	equal(t, out["assets/shared.png"], []byte(nil))
	must(t, g.Stage().RemoveBackdrop("C"))
	equal(t, export(t, g)["assets/sprites/Hero/c.png"], (*files.File)(nil))
}

func TestRejectedEditsAndRemovedResources(t *testing.T) {
	src := sample(t).gameFiles()
	src["Draft.spx"] = []byte("keep")
	src["assets/sounds/blocked"] = []byte("keep")
	g := load(t, src).(*game.Project)
	cat, err := g.AddSprite("Cat")
	must(t, err)
	must(t, cat.SetScript("old"))
	must(t, g.RemoveSprite("Cat"))
	next, err := g.AddSprite("Cat")
	must(t, err)
	equal(t, next != cat, true)
	equal(t, next.Script(), "")
	f := files.FromBytes("f", nil)
	pop, err := g.AddSound("pop", f)
	must(t, err)
	must(t, g.RemoveSound("pop"))
	replacement, err := g.AddSound("pop", f)
	must(t, err)
	equal(t, pop != replacement, true)
	before := snapshot(t, g)
	reject(t, cat.SetScript("stale"))
	_, err = cat.AddCostume("bad", f)
	reject(t, err)
	reject(t, pop.SetName("new"))
	for _, name := range []string{"Cat", "Draft", "main", "int", "a/b", "1X"} {
		_, err = g.AddSprite(name)
		reject(t, err)
	}
	for _, name := range []string{"pop", "../bad", "blocked", ""} {
		_, err = g.AddSound(name, f)
		reject(t, err)
	}
	_, err = g.AddFont("default", f)
	reject(t, err)
	_, err = next.AddAnimation("walk", "missing", "missing")
	reject(t, err)
	_, err = g.Stage().AddMonitor("M", "missing", "x")
	reject(t, err)
	_, err = g.Stage().AddBackdrop("B", nil)
	reject(t, err)
	reject(t, g.RemoveSprite("missing"))
	reject(t, g.RemoveSound("missing"))
	reject(t, g.RemoveFont("missing"))
	reject(t, next.RemoveAnimation("missing"))
	reject(t, next.RemoveCostume("missing"))
	reject(t, g.Stage().RemoveBackdrop("missing"))
	reject(t, g.Stage().RemoveMonitor("missing"))
	equal(t, snapshot(t, archive(t, g)), before)
}

func TestLessonCollections(t *testing.T) {
	src := testFiles{
		metadataFile:               []byte(`{"type":"playground-lesson"}`),
		indexFile:                  []byte(`{"project":{"type":"spx","root":"game"},"inEditorPath":"","copilotContext":""}`),
		programFile:                []byte(`playVideo "intro"`),
		"game/builder-meta.json":   []byte(`{"type":"game"}`),
		"game/assets/index.json":   []byte("{}"),
		"assets/images/intro/keep": []byte("keep"),
	}
	lesson := load(t, src).(*playgroundlesson.Project)
	clip := files.FromBytes("film.mp4", []byte("video"))
	_, err := lesson.AddVideo("intro", clip, 20, 0)
	reject(t, err)
	_, err = lesson.AddImage("../escape", clip)
	reject(t, err)
	equal(t, snapshot(t, lesson), src)
	video, err := lesson.AddVideo("intro", clip, 20, 30)
	must(t, err)
	_, err = lesson.AddVideo("intro", clip, 0, 0)
	reject(t, err)
	image, err := lesson.AddImage("intro", files.FromBytes("still.png", []byte("image")))
	must(t, err)
	equal(t, image.ProjectPath(), "assets/images/intro/still.png")
	equal(t, export(t, lesson)[video.ProjectPath()] == clip, true)
	checkResource(t, image, lesson.Image, lesson.Images)
	checkResource(t, video, lesson.Video, lesson.Videos)
	next := archive(t, lesson).(*playgroundlesson.Project)
	checkResource(t, next.Images()[0], next.Image, next.Images)
	checkResource(t, next.Videos()[0], next.Video, next.Videos)
	w, h := next.Videos()[0].Dimensions()
	equal(t, w, 20)
	equal(t, h, 30)
	must(t, next.RemoveVideo("intro"))
	must(t, next.RemoveImage("intro"))
	reject(t, next.RemoveVideo("intro"))
	reject(t, next.RemoveImage("intro"))
	equal(t, snapshot(t, archive(t, next)), src)
}

func TestAddLazyMedia(t *testing.T) {
	g := load(t, sample(t).gameFiles()).(*game.Project)
	info, _ := files.FromBytes("image.png", nil).Stat()
	img := files.New(info, func() (fs.File, error) { t.Fatal("unexpected open"); return nil, fs.ErrPermission })
	b, err := g.Stage().AddBackdrop("Sky", img)
	must(t, err)
	equal(t, export(t, g)[b.ProjectPath()] == img, true)
	must(t, g.Stage().RemoveBackdrop("Sky"))
}

func TestUndoResourceAdds(t *testing.T) {
	for _, stage := range []string{`{  }`, `{ "backdrops": [], "zorder": [], "run": {}, "map": {}, "camera": {} }`} {
		src := sample(t).gameFiles()
		src[stageFile] = []byte(stage)
		src["assets/sprites/Hero/index.json"] = []byte(`{ "ext": 42 }`)
		g := load(t, src).(*game.Project)
		s := g.Stage()
		hero := g.Sprites()[0]
		img := files.FromBytes("image.png", nil)
		_, err := s.AddBackdrop("Day", img)
		must(t, err)
		_, err = g.AddSprite("Cat")
		must(t, err)
		_, err = s.AddMonitor("X", "Hero", "x")
		must(t, err)
		_, err = hero.AddCostume("idle", img)
		must(t, err)
		_, err = hero.AddAnimation("idle", "idle", "idle")
		must(t, err)
		must(t, s.SetCameraTarget("Cat"))
		must(t, s.SetMapMode("fillRatio"))
		must(t, s.SetViewport(&game.Size{Width: 320, Height: 240}))
		archive(t, g)
		must(t, hero.RemoveAnimation("idle"))
		must(t, hero.RemoveCostume("idle"))
		must(t, s.RemoveBackdrop("Day"))
		must(t, s.RemoveMonitor("X"))
		must(t, g.RemoveSprite("Cat"))
		must(t, s.SetMapMode(""))
		must(t, s.SetViewport(nil))
		equal(t, snapshot(t, archive(t, g)), src)
	}
}
