package files_test

import (
	"sync"
	"testing"

	"github.com/goplus/builder-cli/internal/files"
)

func TestMetadataKeys(t *testing.T) {
	first, second := new(files.MetadataKey[int]), new(files.MetadataKey[int])
	file := files.FromBytes("input", nil)
	paths := files.Files{"a": file, "b": file}
	paths["a"].SetMetadata(first, 0)
	paths["b"].SetMetadata(second, 42)
	if v, ok := paths["b"].Metadata(first); !ok || v != 0 {
		t.Fatal("lost explicit zero or key collision")
	}
	if v, ok := file.Metadata(second); !ok || v != 42 {
		t.Fatal("missing second key")
	}
	file.SetMetadata(first, 1)
	if v, _ := file.Metadata(first); v != 1 {
		t.Fatal("update failed")
	}
	if _, ok := files.FromBytes("input", nil).Metadata(first); ok {
		t.Fatal("different file inherited metadata")
	}
	optional := new(files.MetadataKey[any])
	file.SetMetadata(optional, nil)
	if v, ok := file.Metadata(optional); !ok || v != nil {
		t.Fatal("lost explicit nil")
	}
}

func TestConcurrentMetadata(t *testing.T) {
	file := files.FromBytes("example", nil)
	key := new(files.MetadataKey[int])
	var wg sync.WaitGroup
	for i := range 16 {
		wg.Go(func() {
			file.SetMetadata(key, i)
			if _, ok := file.Metadata(key); !ok {
				t.Error("missing value")
			}
		})
	}
	wg.Wait()
}
