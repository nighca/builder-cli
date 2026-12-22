package base

import (
	"encoding/json"
	"testing"

	"github.com/goplus/builder/project-spec/tests"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedSchemas(t *testing.T) {
	data, err := tests.Fixtures.ReadFile("cases.json")
	must(t, err)
	var cases []struct {
		Schema string
		Valid  bool
		Value  json.RawMessage
	}
	must(t, json.Unmarshal(data, &cases))
	for _, c := range cases {
		t.Run(c.Schema, func(t *testing.T) {
			v, err := Decode(c.Value)
			must(t, err)
			if err = Validate(c.Schema, v); (err == nil) != c.Valid {
				t.Fatalf("%s: expected valid=%t, error=%v", c.Value, c.Valid, err)
			}
		})
	}
}
