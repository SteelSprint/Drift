package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

const applyBaseSpec = `# main

## hello

The program prints ` + "`hello`" + `.
`

const applyBaseCode = `package main

import "fmt"

// D! id=hello range-start
func hello() string { return "wrong" }
// D! id=hello range-end

func main() {
	fmt.Println(hello())
}
`

const applyTestCode = `package main

import "testing"

func TestHello(t *testing.T) {
	if got := hello(); got != "hello" {
		t.Fatalf("hello() = %q, want hello", got)
	}
}
`

const applyPatcher = `package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type node struct {
	ID        string ` + "`json:\"id\"`" + `
	Kind      string ` + "`json:\"kind\"`" + `
	File      string ` + "`json:\"file\"`" + `
	StartLine int    ` + "`json:\"startLine\"`" + `
	EndLine   int    ` + "`json:\"endLine\"`" + `
}

type closure struct {
	Nodes []node ` + "`json:\"nodes\"`" + `
}

type plan struct {
	Closures []closure ` + "`json:\"closures\"`" + `
}

func main() {
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	replacement := ` + "`REPLACEMENT`" + `
	var p plan
	if err := json.Unmarshal(data, &p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, c := range p.Closures {
		for _, n := range c.Nodes {
			if n.Kind != "marker" || n.ID != "hello" {
				continue
			}
			raw, err := os.ReadFile(n.File)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			lines := strings.Split(string(raw), "\n")
			if n.StartLine < 1 || n.EndLine <= n.StartLine || n.EndLine-1 > len(lines) {
				fmt.Fprintln(os.Stderr, "bad marker range")
				os.Exit(1)
			}
			out := append([]string{}, lines[:n.StartLine]...)
			out = append(out, replacement)
			out = append(out, lines[n.EndLine-1:]...)
			if err := os.WriteFile(n.File, []byte(strings.Join(out, "\n")), 0644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			f, err := os.OpenFile("patcher_runs", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Fprintln(f, n.ID)
			f.Close()
		}
	}
}
`

func writeApplyFile(t *testing.T, dir, name, content string) {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}

func readApplyFile(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// newApplyFixture builds a toy project with one spec, one marked function, and
// one acceptance test. The baseline is clean; callers edit the spec to make
// drift. The patcher writes the function body inside the marker.
func newApplyFixture(t *testing.T, replacement string) string {
	t.Helper()
	dir := t.TempDir()
	writeApplyFile(t, dir, "go.mod", "module toy\n\ngo 1.26\n")
	writeApplyFile(t, dir, "main.drift.md", applyBaseSpec)
	writeApplyFile(t, dir, "main.go", applyBaseCode)
	writeApplyFile(t, dir, "main_test.go", applyTestCode)
	writeApplyFile(t, dir, "patcher/main.go", strings.Replace(applyPatcher, "REPLACEMENT", replacement, 1))
	writeApplyFile(t, dir, "drift.json",
		`{"patcher":["go","run","./patcher"],"build":["go","build","./..."],"test":["go","test","./..."]}`)

	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: code=%d out=%s", code, out)
	}
	if out, code := run("link", "hello", "main.hello"); code != 0 {
		t.Fatalf("link: code=%d out=%s", code, out)
	}
	out, code := run("todo")
	if code != 1 {
		t.Fatalf("pending todo: code=%d out=%s", code, out)
	}
	resetAll(t, run, out)
	if out, code := run("todo"); code != 0 {
		t.Fatalf("clean todo: code=%d out=%s", code, out)
	}
	return dir
}

// TestCLI_ApplyLoop pins the thin compiler loop: spec drift, patch the marked
// region, build, test, reset, and a no-op second run. Catches a loop that
// patches without a gate or re-patches a clean tree.
func TestCLI_ApplyLoop(t *testing.T) {
	dir := newApplyFixture(t, `func hello() string { return "hello" }`)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	writeApplyFile(t, dir, "main.drift.md", "# main\n\n## hello\n\nThe program prints `hello`, for real.\n")

	out, code := run("apply")
	if code != 0 {
		t.Fatalf("apply: code=%d out=%s", code, out)
	}
	if got := readApplyFile(t, dir, "main.go"); !strings.Contains(got, `return "hello"`) {
		t.Fatalf("apply did not patch the marked region:\n%s", got)
	}
	if out, code := run("todo"); code != 0 {
		t.Fatalf("todo after apply: code=%d out=%s", code, out)
	}
	if got := readApplyFile(t, dir, "patcher_runs"); strings.TrimSpace(got) != "hello" {
		t.Fatalf("patcher runs = %q, want one run", got)
	}

	beforeCode := readApplyFile(t, dir, "main.go")
	beforeRuns := readApplyFile(t, dir, "patcher_runs")
	out, code = run("apply")
	if code != 0 {
		t.Fatalf("second apply: code=%d out=%s", code, out)
	}
	if !strings.Contains(strings.ToLower(out), "nothing to apply") {
		t.Fatalf("second apply should be a no-op:\n%s", out)
	}
	if readApplyFile(t, dir, "main.go") != beforeCode {
		t.Fatal("second apply changed the code")
	}
	if readApplyFile(t, dir, "patcher_runs") != beforeRuns {
		t.Fatal("second apply ran the patcher")
	}
}

// TestCLI_ApplyRedBuildDoesNotReset pins the gate: a patcher that breaks the
// build leaves the closure unresolved. Catches an apply that resets before a
// green build.
func TestCLI_ApplyRedBuildDoesNotReset(t *testing.T) {
	dir := newApplyFixture(t, `func hello() string { return }`)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	writeApplyFile(t, dir, "main.drift.md", "# main\n\n## hello\n\nThe program prints `hello`, for real.\n")

	out, code := run("apply")
	if code == 0 {
		t.Fatalf("apply should fail on a red build:\n%s", out)
	}
	if got := readApplyFile(t, dir, "main.go"); !strings.Contains(got, `return }`) {
		t.Fatalf("patcher output missing; code was not written:\n%s", got)
	}
	if out, code := run("todo"); code != 1 {
		t.Fatalf("todo must still show drift after a red build: code=%d out=%s", code, out)
	}
}

// TestCLI_ApplyCleanIsNoOp pins that a clean project never runs the patcher.
// Catches an apply that invokes a model on every run.
func TestCLI_ApplyCleanIsNoOp(t *testing.T) {
	dir := newApplyFixture(t, `func hello() string { return "hello" }`)
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}

	before := readApplyFile(t, dir, "main.go")
	out, code := run("apply")
	if code != 0 {
		t.Fatalf("apply on clean tree: code=%d out=%s", code, out)
	}
	if readApplyFile(t, dir, "main.go") != before {
		t.Fatal("apply changed a clean tree")
	}
	if _, err := os.Stat(filepath.Join(dir, "patcher_runs")); err == nil {
		t.Fatal("patcher ran on a clean tree")
	}
}

// TestCLI_InitCreatesDriftJSON pins that init scaffolds the apply config with
// empty commands and never overwrites an existing file. Catches a new project
// that cannot reach `drift apply` without guessing the config.
func TestCLI_InitCreatesDriftJSON(t *testing.T) {
	t.Run("creates", func(t *testing.T) {
		dir := t.TempDir()
		run := func(args ...string) (string, int) {
			return cli.RunWithRender(args, dir, output.PlainPresenter{})
		}
		if out, code := run("init"); code != 0 {
			t.Fatalf("init: code=%d out=%s", code, out)
		}
		var cfg struct {
			Patcher []string `json:"patcher"`
			Build   []string `json:"build"`
			Test    []string `json:"test"`
		}
		if err := json.Unmarshal([]byte(readApplyFile(t, dir, "drift.json")), &cfg); err != nil {
			t.Fatalf("drift.json parse: %v", err)
		}
		if len(cfg.Patcher) != 0 || len(cfg.Build) != 0 || len(cfg.Test) != 0 {
			t.Fatalf("drift.json must start empty: %+v", cfg)
		}
	})

	t.Run("keeps existing", func(t *testing.T) {
		dir := t.TempDir()
		custom := `{"patcher":["x"],"build":["y"],"test":["z"]}`
		writeApplyFile(t, dir, "drift.json", custom)
		run := func(args ...string) (string, int) {
			return cli.RunWithRender(args, dir, output.PlainPresenter{})
		}
		if out, code := run("init"); code != 0 {
			t.Fatalf("init: code=%d out=%s", code, out)
		}
		if got := readApplyFile(t, dir, "drift.json"); got != custom {
			t.Fatalf("init overwrote drift.json:\n%s", got)
		}
	})
}
