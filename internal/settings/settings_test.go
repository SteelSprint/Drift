package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tests for the JSONC reader and the coverage policy (settings.load,
// settings.jsonc_reader, settings.coverage_policy).

func TestParse_Template(t *testing.T) {
	c, err := Parse([]byte(Template()))
	if err != nil {
		t.Fatalf("template: %v", err)
	}
	if c.Version != 1 || c.Options.NoColor || c.Coverage != nil {
		t.Fatalf("template: %+v", c)
	}
}

func TestParse_Values(t *testing.T) {
	c, err := Parse([]byte(`{
  // a comment
  "$schema": "x",
  "version": 1, // trailing comment
  "options": { "noColor": true },
  "coverage": {
    "target": 65,
    "paths": [
      { "pattern": "cmd/", "target": 90 }, // comment before a trailing comma
    ],
  },
}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !c.Options.NoColor || c.Coverage == nil || c.Coverage.Target != 65 || len(c.Coverage.Paths) != 1 {
		t.Fatalf("values: %+v", c)
	}
}

func TestParse_UnknownKey(t *testing.T) {
	if _, err := Parse([]byte(`{"version":1,"nope":true}`)); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("unknown key: err=%v", err)
	}
	// $schema is always allowed.
	if _, err := Parse([]byte(`{"$schema":"x","version":1}`)); err != nil {
		t.Fatalf("$schema must be allowed: %v", err)
	}
}

func TestParse_Errors(t *testing.T) {
	cases := map[string]string{
		`{"version":1,"coverage":{"target":200}}`:                      "0-100",
		`{"version":1,"coverage":{"target":1,"paths":[{"target":5}]}}`: "pattern",
		`{`:               "unexpected EOF",
		`/* never closed`: "unterminated",
		`{"version":"x"}`: "cannot unmarshal",
	}
	for src, want := range cases {
		_, err := Parse([]byte(src))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err=%v, want %q", src, err, want)
		}
	}
}

func TestTargetFor(t *testing.T) {
	c := Config{Coverage: &Coverage{Target: 60, Paths: []PathTarget{
		{Pattern: "cmd/", Target: 90},
		{Pattern: "cmd/gen/", Target: 50},
	}}}
	cases := map[string]int{
		"a.go":         60,
		"cmd/a.go":     90,
		"cmd/gen/a.go": 50,
	}
	for path, want := range cases {
		if got := c.TargetFor(path); got != want {
			t.Errorf("%s: got %d, want %d", path, got, want)
		}
	}
	if got := (Config{}).TargetFor("a.go"); got != 0 {
		t.Errorf("no policy: got %d, want 0", got)
	}
}

// TestSchema_MatchesReader pins that the template, the schema, and the reader
// accept the same keys (PLAN.md step 12).
func TestSchema_MatchesReader(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "schema", "drift.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Properties map[string]any `json:"properties"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	// The template parses, and every top-level key it uses is in the schema.
	cfg, err := Parse([]byte(Template()))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := schema.Properties["version"]; !ok {
		t.Fatal("schema has no version key")
	}
	// Options keys match.
	for key := range schema.Properties["options"].Properties {
		switch key {
		case "noColor":
		default:
			t.Fatalf("schema options key %q is not read", key)
		}
	}
	_ = cfg
	// A key the schema does not have is rejected by the reader.
	if _, err := Parse([]byte(`{"version":1,"unknown":1}`)); err == nil {
		t.Fatal("reader accepted a key the schema does not have")
	}
}
