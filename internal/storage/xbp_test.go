package storage

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func TestRejectInvalidArchives(t *testing.T) {
	for entry, problem := range map[string]string{"../bad": "invalid archive path", "builder-meta.json": "duplicate"} {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for _, name := range []string{"builder-meta.json", entry} {
			dst, err := w.Create(name)
			must(t, err)
			_, err = dst.Write([]byte(`{"type":"game"}`))
			must(t, err)
		}
		must(t, w.Close())
		if _, err := ReadXBP(bytes.NewReader(b.Bytes()), int64(b.Len())); err == nil || !strings.Contains(err.Error(), problem) {
			t.Fatalf("%s: %v", entry, err)
		}
	}
}

func TestReadXBPTotalSizeLimit(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	dst, err := w.Create("builder-meta.json")
	must(t, err)
	_, err = dst.Write([]byte(`{"type":"game"}`))
	must(t, err)
	// Declare a second entry that fits alone but exceeds the remaining
	// budget. ReadXBP must reject it before reading its payload.
	_, err = w.CreateRaw(&zip.FileHeader{Name: "media", UncompressedSize64: maxXBPBytes})
	must(t, err)
	must(t, w.Close())
	_, err = ReadXBP(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err == nil || !strings.Contains(err.Error(), "exceeds byte limit at media") {
		t.Fatalf("expected cumulative size error, got %v", err)
	}
}

func TestArchive(t *testing.T) {
	var b bytes.Buffer
	src := files.Files{"dir/text": files.FromBytes("ignored", []byte("text"))}
	if err := WriteXBP(&b, src); err != nil {
		t.Fatal(err)
	}
	got, err := ReadXBP(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var again bytes.Buffer
	if err := WriteXBP(&again, got); err != nil || !bytes.Equal(b.Bytes(), again.Bytes()) {
		t.Fatal("archive changed", err)
	}
}

func TestInvalidOutput(t *testing.T) {
	f := files.FromBytes("test", nil)
	for _, src := range []files.Files{{"../x": f}, {"a": f, "a/b": f}, {"a": nil}} {
		if err := WriteXBP(new(bytes.Buffer), src); err == nil {
			t.Fatal(src)
		}
	}
}
