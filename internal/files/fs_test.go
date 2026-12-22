package files

import (
	"io/fs"
	"testing"
	"testing/fstest"
)

func TestAdapters(t *testing.T) {
	original := FromBytes("source", []byte("hello"))
	info, _ := original.Stat()
	opened := 0
	f := New(info, func() (fs.File, error) { opened++; return original.Open() })
	src := Files{"a/b/image": f, "a/other": f, "top": f}
	v, err := src.FS()
	if err != nil {
		t.Fatal(err)
	}
	delete(src, "top")
	copy, err := FromFS(v)
	if err != nil {
		t.Fatal(err)
	}
	if opened != 0 {
		t.Fatal("adapter opened the file")
	}
	if err := fstest.TestFS(v, "a/b/image", "a/other", "top"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a/b/image": "image", "top": "top"} {
		stat, err := copy[name].Stat()
		if err != nil || stat.Name() != want {
			t.Fatal(stat, err)
		}
		for range 2 {
			b, err := copy[name].ReadAll()
			if err != nil || string(b) != "hello" {
				t.Fatal(b, err)
			}
		}
	}
}

func TestInvalidPaths(t *testing.T) {
	f := FromBytes("test", nil)
	for _, src := range []Files{{"../x": f}, {"a": f, "a/b": f}, {"a": nil}} {
		if _, err := src.FS(); err == nil {
			t.Fatal(src)
		}
	}
}
