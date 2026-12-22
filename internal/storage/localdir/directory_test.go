package localdir

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
	"github.com/goplus/builder-cli/internal/storage/xbp"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestDirectoryBoundary(t *testing.T) {
	dir := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(dir, "nested", ".git"), 0755))
	for _, path := range []string{".env", "nested/.env.local", "nested/.git/config", ".DS_Store", "README.md"} {
		must(t, os.WriteFile(filepath.Join(dir, path), []byte(path), 0600))
	}
	must(t, os.Symlink(".env", filepath.Join(dir, "alias")))
	d, err := Open(dir)
	must(t, err)
	src := d.Files()
	if len(src) != 1 || src["README.md"] == nil {
		t.Fatalf("unexpected inventory: %v", src)
	}
	for _, name := range []string{".env", "nested/.git/new", "nested/.env.local", "alias"} {
		next := d.Files()
		next[name] = files.FromBytes(name, []byte("oops"))
		if err := d.Save(next); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	old, err := os.Stat(filepath.Join(dir, "README.md"))
	must(t, err)
	src["other"] = files.FromBytes("other", []byte("new"))
	must(t, d.Save(src))
	delete(src, "other")
	if d.Files()["other"] == nil {
		t.Fatal("saved map aliases caller")
	}
	must(t, d.Save(src))
	current, err := os.Stat(filepath.Join(dir, "README.md"))
	must(t, err)
	if !os.SameFile(old, current) {
		t.Fatal("rewrote README")
	}
	if _, err = os.Stat(filepath.Join(dir, "other")); !os.IsNotExist(err) {
		t.Fatal("missing deletion")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".env"))
	must(t, err)
	if string(b) != ".env" {
		t.Fatal("changed excluded file")
	}
}

func TestDirectoryIndependentOfArchive(t *testing.T) {
	var buf bytes.Buffer
	must(t, xbp.Write(&buf, files.Files{"hello": files.FromBytes("hello", []byte("saved"))}))
	f, err := os.CreateTemp(t.TempDir(), "*.xbp")
	must(t, err)
	_, err = f.Write(buf.Bytes())
	must(t, err)
	src, err := xbp.Read(f, int64(buf.Len()))
	must(t, err)
	d, err := Open(t.TempDir())
	must(t, err)
	must(t, d.Save(src))
	must(t, f.Close())
	got, err := d.Files()["hello"].ReadAll()
	must(t, err)
	if string(got) != "saved" {
		t.Fatal("expected saved contents")
	}
}

func TestMetadataIsLocalToSource(t *testing.T) {
	dir := t.TempDir()
	must(t, os.WriteFile(filepath.Join(dir, "asset"), []byte("content"), 0600))
	d, err := Open(dir)
	must(t, err)
	src := d.Files()
	key := new(files.MetadataKey[string])
	src["asset"].SetMetadata(key, "local")
	changes, err := d.Preview(src)
	must(t, err)
	if len(changes.Modified)+len(changes.Added)+len(changes.Removed) != 0 {
		t.Fatal(changes)
	}
	var buf bytes.Buffer
	must(t, xbp.Write(&buf, src))
	loaded, err := xbp.Read(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	must(t, err)
	if _, ok := loaded["asset"].Metadata(key); ok {
		t.Fatal("archive retained metadata")
	}
	got, err := loaded["asset"].ReadAll()
	must(t, err)
	if string(got) != "content" {
		t.Fatal("metadata changed file contents")
	}
}
