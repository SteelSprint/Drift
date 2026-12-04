package ref

import (
	"strings"
	"testing"
)

// Tests for ParseRef (cli.references).

func TestParseRef_Forms(t *testing.T) {
	cases := []struct {
		arg  string
		want Ref
	}{
		{"+cval", Ref{Kind: Marker, Marker: "cval"}},
		{":auth", Ref{Kind: Module, Module: "auth"}},
		{":auth.login", Ref{Kind: Spec, Module: "auth", Spec: "auth.login"}},
		{"core/core.go:42", Ref{Kind: FileLine, Path: "core/core.go", Line: 42}},
		{"core/core.go:40-72", Ref{Kind: FileRange, Path: "core/core.go", Line: 40, End: 72}},
		{`C:\src\core.go:42`, Ref{Kind: FileLine, Path: "C:/src/core.go", Line: 42}},
		{`.\core\core.go:3`, Ref{Kind: FileLine, Path: "core/core.go", Line: 3}},
		{"./a b/c.go:7", Ref{Kind: FileLine, Path: "a b/c.go", Line: 7}},
	}
	for _, c := range cases {
		got, err := ParseRef(c.arg)
		if err != nil {
			t.Errorf("%q: %v", c.arg, err)
			continue
		}
		if got != c.want {
			t.Errorf("%q: got %+v, want %+v", c.arg, got, c.want)
		}
	}
}

func TestParseRef_Errors(t *testing.T) {
	cases := []struct {
		arg, hint string
	}{
		{"core", "Use :core for the module or +core for the marker."},
		{"auth:login", "Use :auth.login for the spec."},
		{"+", "is not a marker reference"},
		{":", "is not a reference"},
		{":a.b.c", "one dot"},
		{"core.go:", "is not a file location"},
		{"core.go:x", "is not a file location"},
		{"core.go:5-2", "is not a file range"},
	}
	for _, c := range cases {
		_, err := ParseRef(c.arg)
		if err == nil || !strings.Contains(err.Error(), c.hint) {
			t.Errorf("%q: err = %v, want hint %q", c.arg, err, c.hint)
		}
	}
}

// TestParseHash_Forms pins the closure hash form: 8 hex characters.
func TestParseHash_Forms(t *testing.T) {
	for _, arg := range []string{"a1b2c3d4", "01234567", "deadbeef", "A1B2C3D4"} {
		if _, err := ParseHash(arg); err != nil {
			t.Errorf("%q: %v", arg, err)
		}
	}
}

// TestParseHash_Errors pins the hint for a bad closure hash.
func TestParseHash_Errors(t *testing.T) {
	cases := map[string]string{
		"a1b2c3d":    "8 hexadecimal characters",
		"a1b2c3d45":  "8 hexadecimal characters",
		"a1b2c3dz":   "8 hexadecimal characters",
		":m.a":       "closure hash",
		"+cval":      "closure hash",
		"core.go:42": "closure hash",
	}
	for arg, want := range cases {
		_, err := ParseHash(arg)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v, want %q", arg, err, want)
		}
	}
}
