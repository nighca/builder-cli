package models

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/goplus/builder-cli/internal/models/game"
	"github.com/goplus/builder-cli/internal/storage/localdir"
)

func TestPreviewRechecksExternalChanges(t *testing.T) {
	dir := writeDir(t, sample(t).gameFiles())
	d, err := localdir.Open(dir)
	must(t, err)
	project, err := Load(d.Files())
	must(t, err)
	g := project.(*game.Project)
	must(t, g.Stage().SetScript("edit"))
	_, err = d.Preview(export(t, project))
	must(t, err)
	file := filepath.Join(dir, "main.spx")
	must(t, os.WriteFile(file, []byte("external"), 0644))
	_, err = d.Preview(export(t, project))
	checkConflict(t, d.Save(export(t, project)), "main.spx")
	_, err = d.Preview(export(t, project))
	checkConflict(t, err, "main.spx")
}

func checkConflict(t *testing.T, err error, path string) {
	t.Helper()
	var conflict *localdir.ConflictError
	if !errors.As(err, &conflict) || conflict.Path != path {
		t.Fatalf("expected conflict at %s, got %v", path, err)
	}
}

func TestTypedNumberRange(t *testing.T) {
	files := sample(t).gameFiles()
	const hero = "assets/sprites/Hero/index.json"
	files[hero] = []byte(`{"builder_id":"spr-17","x":1e309,"extension":1e309}`)
	issues := loadValidationErrors(t, files.sources())
	equal(t, len(issues), 1)
	equal(t, issues[0].Path, hero)
	equal(t, issues[0].Pointer, "/x")
	files[hero] = []byte(`{"builder_id":"spr-17","extension":1e309}`)
	equal(t, snapshot(t, load(t, files)), files)
}

func TestZeroFPS(t *testing.T) {
	files := sample(t).gameFiles()
	files["assets/sprites/Hero/index.json"] = []byte(`{"builder_id":"spr-17","costumes":[{"name":"a","path":"a.svg"}],"fAnimations":{"idle":{"frameFrom":"a","frameTo":"a","frameFps":0}}}`)
	files["assets/sprites/Hero/a.svg"] = []byte("image")
	p := load(t, files)
	g := p.(*game.Project)
	equal(t, g.Sprites()[0].Animations()[0].FrameFPS(), 25.0)
	equal(t, snapshot(t, p), files)
}

func TestInvalidTextEdit(t *testing.T) {
	p := load(t, sample(t).gameFiles())
	if p.SetDescription("a\xff") == nil {
		t.Fatal("accepted invalid UTF-8")
	}
	equal(t, p.Description(), "")
	if p.SetExtraSettings(object{"extension": []any{"bad\xff"}}) == nil {
		t.Fatal("accepted invalid settings")
	}
}
