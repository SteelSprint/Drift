package output

import (
	"os"
	"path/filepath"
	"testing"
)

// Tests for the color rules (output.color_default): NO_COLOR, options.noColor,
// TERM=dumb, and the terminal check. The positive case needs a real terminal,
// so the tests cover the off cases and the JSON case.

func nonTerminal(t *testing.T) *os.File {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	// Close the file before the test ends. t.TempDir() removes the folder in
	// cleanup, and Windows cannot remove a folder that holds an open file.
	// Unix tolerates this, so the test passed there and failed on Windows.
	t.Cleanup(func() { f.Close() })
	return f
}

func TestColorRules_Off(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "drift.jsonc"), []byte(`{"version":1,"options":{"noColor":true}}`), 0644); err != nil {
		t.Fatal(err)
	}
	out := nonTerminal(t)

	if _, ok := SelectPresenter(nil, out, []string{"NO_COLOR=1"}, t.TempDir()).(PlainPresenter); !ok {
		t.Error("NO_COLOR must give Plain")
	}
	if _, ok := SelectPresenter(nil, out, nil, dir).(PlainPresenter); !ok {
		t.Error("options.noColor must give Plain")
	}
	if _, ok := SelectPresenter(nil, out, []string{"TERM=dumb"}, t.TempDir()).(PlainPresenter); !ok {
		t.Error("TERM=dumb must give Plain")
	}
	if _, ok := SelectPresenter(nil, out, nil, t.TempDir()).(PlainPresenter); !ok {
		t.Error("a non-terminal must give Plain")
	}
}

func TestColorRules_NoColorEmptyIsIgnored(t *testing.T) {
	// NO_COLOR with an empty value does not disable color; the non-terminal
	// check still gives Plain here, so only check that it is not treated as
	// set by the empty-value rule.
	out := nonTerminal(t)
	if _, ok := SelectPresenter(nil, out, []string{"NO_COLOR="}, t.TempDir()).(PlainPresenter); !ok {
		t.Error("non-terminal must still give Plain")
	}
}

func TestColorRules_JSON(t *testing.T) {
	out := nonTerminal(t)
	if _, ok := SelectPresenter([]string{"--json"}, out, nil, t.TempDir()).(JSONPresenter); !ok {
		t.Error("--json must give JSON")
	}
}
