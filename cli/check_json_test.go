package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestJSONCheck_UsesCommandReasons pins that `check --json` reports the same
// reasons as the exit code, including the coverage target. Catches the JSON
// presenter rebuilding reasons from state and dropping the coverage reason.
func TestJSONCheck_UsesCommandReasons(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	// A high coverage target fails check, and the JSON must say pass:false.
	// A plain file with no marker makes coverage 0%.
	if err := os.WriteFile(filepath.Join(dir, "util.go"), []byte("package main\n\nfunc util() {}\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drift.jsonc"), []byte(`{"version":1,"coverage":{"target":99}}`), 0644); err != nil {
		t.Fatal(err)
	}
	out, code := cli.RunWithRender([]string{"check", "--json"}, dir, output.JSONPresenter{})
	if code != 1 {
		t.Fatalf("check exit = %d, want 1\n%s", code, out)
	}
	var got struct {
		Pass    bool     `json:"pass"`
		Reasons []string `json:"reasons"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Pass {
		t.Fatalf("JSON says pass:true but the exit code is 1:\n%s", out)
	}
	if len(got.Reasons) == 0 {
		t.Fatalf("JSON reasons are empty:\n%s", out)
	}
}

// TestJSONStatus_QuestionMatchesPlain pins that `status <hash> --json` uses
// the same question wording as the text output. Catches the JSON presenter
// building its own question and dropping the says/say grammar.
func TestJSONStatus_QuestionMatchesPlain(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	writeFile(t, dir, "main.drift.md", "# main\n\n## greet\n\nGreet the user.\n")
	writeFile(t, dir, "main.go", "package main\n\nfunc greet() {\n\tprintln(\"hi\")\n}\n")
	run("mark", "main.go:3-5", "+cgreet", ":main.greet")
	for i := 0; i < 5; i++ {
		out, _ := run("status")
		h := firstClosureHashOrEmpty(out)
		if h == "" {
			break
		}
		run("accept", "--dangerously-override-friction", h)
	}
	writeFile(t, dir, "main.go", "package main\n\nfunc greet() {\n\tprintln(\"hi\")\n\tprintln(\"again\")\n}\n")
	out, _ := run("status")
	h := firstClosureHashOrEmpty(out)
	out, code := cli.RunWithRender([]string{"status", h, "--json"}, dir, output.JSONPresenter{})
	if code != 0 {
		t.Fatalf("status --json: %d\n%s", code, out)
	}
	var got struct {
		Question string `json:"question"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Question != "does the code in +cgreet still do what :main.greet says?" {
		t.Fatalf("question = %q", got.Question)
	}
}

// TestJSONAccept_HasNext pins that `accept --json` carries the next command,
// like the text output. Catches a JSON consumer losing the workflow hint.
func TestJSONAccept_HasNext(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	writeFile(t, dir, "main.drift.md", "# main\n\n## greet\n\nGreet the user.\n")
	writeFile(t, dir, "main.go", "package main\n\nfunc greet() {\n\tprintln(\"hi\")\n}\n")
	run("mark", "main.go:3-5", "+cgreet", ":main.greet")
	out, _ := run("status")
	h := firstClosureHashOrEmpty(out)
	out, code := cli.RunWithRender([]string{"accept", "--dangerously-override-friction", h, "--json"}, dir, output.JSONPresenter{})
	if code != 0 {
		t.Fatalf("accept --json: %d\n%s", code, out)
	}
	var got struct {
		Next string `json:"next"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	if got.Next != "drift status" {
		t.Fatalf("next = %q", got.Next)
	}
}
