package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/internal/testutil"
)

// Integration tests for the unimported-spec-file warning (cli.todo_unimported_warning):
// a *.drift.md file on disk that is not reachable from main.drift.md through
// its Imports section is silently invisible to every scan. todo and list
// must warn.

const mainA = "# main\n\n## a\n\nMain spec.\n"
const requirementsMD = "# requirements\n\n## readme\n\nThe README must exist.\n"

// intentMD is an entry spec file where main.impl links to dest.
func intentMD(dest string) string {
	return "# main\n\n## intent\n\nThe intent.\n\n## impl\n\nImplements [the intent](" + dest + ").\n"
}

func runPlain(dir string, args ...string) (string, int) {
	return cli.RunWithRender(args, dir, output.PlainPresenter{})
}

func TestTodoWarnsOnUnimportedSpecFile(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", mainA)
	testutil.WriteSpecFile(t, dir, "requirements.drift.md", requirementsMD)

	if _, code := runPlain(dir, "init"); code != 0 {
		t.Fatalf("init failed")
	}
	out, code := runPlain(dir, "status")
	if code != 0 {
		t.Fatalf("status: unexpected code %d\n%s", code, out)
	}
	if !strings.Contains(out, "1 unimported spec file") || !strings.Contains(out, "requirements.drift.md") {
		t.Fatalf("status output missing the unimported file:\n%s", out)
	}

	// The warning must disappear once the file is imported.
	testutil.WriteSpecFile(t, dir, "main.drift.md",
		"# main\n\n## Imports\n\n- [requirements](./requirements.drift.md)\n\n## a\n\nMain spec.\n")
	out, _ = runPlain(dir, "status")
	if strings.Contains(out, "requirements.drift.md is not imported") {
		t.Fatalf("warning still present after import:\n%s", out)
	}
	if !strings.Contains(out, "requirements.readme") {
		t.Fatalf("imported spec should be scanned:\n%s", out)
	}
}

func TestInspectShowsUnimportedSpecFile(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", mainA)
	testutil.WriteSpecFile(t, dir, "requirements.drift.md", requirementsMD)

	if _, code := runPlain(dir, "init"); code != 0 {
		t.Fatalf("init failed")
	}
	out, code := runPlain(dir, "inspect")
	if code != 0 {
		t.Fatalf("inspect: unexpected code %d\n%s", code, out)
	}
	if !strings.Contains(out, "Unimported spec files") || !strings.Contains(out, "requirements.drift.md") {
		t.Fatalf("inspect output missing the unimported file:\n%s", out)
	}
}

func TestTodoJSONReportsUnimportedSpecFiles(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", mainA)
	testutil.WriteSpecFile(t, dir, "requirements.drift.md", requirementsMD)

	if _, code := runPlain(dir, "init"); code != 0 {
		t.Fatalf("init failed")
	}
	out, _ := cli.RunWithRender([]string{"status", "--json"}, dir, output.JSONPresenter{})
	var parsed struct {
		Unimported []string `json:"unimported"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("json parse: %v\n%s", err, out)
	}
	if len(parsed.Unimported) != 1 || parsed.Unimported[0] != "requirements.drift.md" {
		t.Fatalf("unimported = %v, want [requirements.drift.md]\n%s", parsed.Unimported, out)
	}

}

func TestInitMentionsImportMechanism(t *testing.T) {
	dir := t.TempDir()
	out, code := runPlain(dir, "init")
	if code != 0 {
		t.Fatalf("init: unexpected code %d\n%s", code, out)
	}
	if !strings.Contains(out, "## Imports") {
		t.Fatalf("init output should mention the Imports section for module files:\n%s", out)
	}
}

func TestBrokenEdgeSuggestsQualifiedSpecID(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", intentMD("#intent"))
	if _, code := runPlain(dir, "init"); code != 0 {
		t.Fatalf("init failed")
	}
	// Edit the link to a spec that does not exist — a common agent mistake.
	testutil.WriteSpecFile(t, dir, "main.drift.md", intentMD("#intent2"))
	out, _ := runPlain(dir, "status")
	if !strings.Contains(out, "1 broken ref") {
		t.Fatalf("expected a broken ref line:\n%s", out)
	}
}

func TestBrokenEdgeDidYouMean(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteSpecFile(t, dir, "main.drift.md", intentMD("#intent"))
	if _, code := runPlain(dir, "init"); code != 0 {
		t.Fatalf("init failed")
	}
	// A link into a file outside the graph gives the unqualified target
	// "intent", which exists only as the local id of main.intent.
	testutil.WriteSpecFile(t, dir, "main.drift.md", intentMD("./elsewhere.drift.md#intent"))
	out, _ := runPlain(dir, "status")
	if !strings.Contains(out, "did you mean :main.intent") {
		t.Fatalf("broken-ref output should suggest the qualified id:\n%s", out)
	}
}
