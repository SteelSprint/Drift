package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestJourney_FullLoop is the end-to-end user journey for 2.0: init, add a
// module, mark code, accept the new nodes, then walk the spec-change,
// marker-change, and edge-add review loops, rename, and enforce coverage.
// It is the integration guard for the whole porcelain layer.
func TestJourney_FullLoop(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	write := func(name, content string) {
		t.Helper()
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	acceptNext := func() {
		t.Helper()
		out, _ := run("status")
		hs := closureHashes(out)
		if len(hs) == 0 {
			t.Fatalf("no closure to accept:\n%s", out)
		}
		var last string
		for _, h := range hs {
			res, code := acceptOverride(t, run, h)
			if code == 0 {
				return
			}
			last = res
		}
		t.Fatalf("no closure could be accepted (order):\n%s\nlast:\n%s", out, last)
	}

	// Step 1: init. A fresh project is clean.
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d\n%s", code, out)
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("fresh init must pass check: code=%d\n%s", code, out)
	}

	// Step 2: add a module and mark code.
	write("main.drift.md", "# main\n\n## Imports\n\n- [app](./app.drift.md)\n\n## welcome\n\nPrint a welcome line.\n")
	write("app.drift.md", "# app\n\n## create\n\nCreate a record.\n\n## delete\n\nDelete a record.\n")
	write("main.go", "package main\n\nfunc welcome() {\n\tprintln(\"welcome\")\n}\n\nfunc create() {}\nfunc delete() {}\n")
	if out, code := run("mark", "main.go:3-5", "+cwelcome", ":main.welcome"); code != 0 {
		t.Fatalf("mark welcome: %d\n%s", code, out)
	}
	if out, code := run("mark", "main.go:7-8", "+ccrud", ":app.create", ":app.delete"); code != 0 {
		t.Fatalf("mark crud: %d\n%s", code, out)
	}
	// Four nodes are new: two markers, two specs. Accept until clean.
	for i := 0; i < 10; i++ {
		out, _ := run("status")
		if firstClosureHashOrEmpty(out) == "" {
			break
		}
		acceptNext()
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("after marking, check must pass: code=%d\n%s", code, out)
	}

	// Step 3: spec change. The reviewer sees the diff at -vv.
	write("app.drift.md", "# app\n\n## create\n\nCreate a record, and return its id.\n\n## delete\n\nDelete a record.\n")
	out, _ := run("status")
	if !strings.Contains(out, ":app.create") {
		t.Fatalf("spec change not reported:\n%s", out)
	}
	h := firstClosureHashOrEmpty(out)
	out, code := run("status", h, "-vv")
	if code != 0 {
		t.Fatalf("status -vv: %d\n%s", code, out)
	}
	if !strings.Contains(out, "@@") || !strings.Contains(out, "return its id") {
		t.Fatalf("status -vv must show the spec diff:\n%s", out)
	}
	if out, code := acceptOverride(t, run, h); code != 0 {
		t.Fatalf("accept spec change: %d\n%s", code, out)
	}

	// Step 4: marker change. Keep the welcome marker.
	write("main.go", "package main\n\n// d~start(+cwelcome, :main.welcome)\nfunc welcome() {\n\tprintln(\"hello\")\n}\n// d~end(+cwelcome)\n\nfunc create() { return }\nfunc delete() {}\n")
	acceptNext()

	// Step 5: add the declarations for the crud marker.
	write("main.go", "package main\n\n// d~start(+cwelcome, :main.welcome)\nfunc welcome() {\n\tprintln(\"hello\")\n}\n// d~end(+cwelcome)\n\n// d~start(+ccrud, :app.create, :app.delete)\nfunc create() { return }\nfunc delete() {}\n// d~end(+ccrud)\n")
	// The old marker without declarations is gone; accept the removals and adds.
	for i := 0; i < 10; i++ {
		out, _ := run("status")
		if firstClosureHashOrEmpty(out) == "" {
			break
		}
		acceptNext()
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("after the edge loop, check must pass: code=%d\n%s", code, out)
	}

	// Step 6: rename a spec and a marker; check stays clean.
	if out, code := run("rename", ":app.create", ":app.make"); code != 0 {
		t.Fatalf("rename spec: %d\n%s", code, out)
	}
	if out, code := run("rename", "+ccrud", "+cmake"); code != 0 {
		t.Fatalf("rename marker: %d\n%s", code, out)
	}
	if out, code := run("check"); code != 0 {
		t.Fatalf("rename must keep check clean: code=%d\n%s", code, out)
	}

	// Step 7: coverage. A high target fails check; a low target passes.
	write("drift.jsonc", `{"version":1,"coverage":{"target":99}}`)
	out, code = run("check")
	if code != 1 || !strings.Contains(out, "coverage target not met") {
		t.Fatalf("high coverage target must fail check: code=%d\n%s", code, out)
	}
	write("drift.jsonc", `{"version":1,"coverage":{"target":1}}`)
	if out, code := run("check"); code != 0 {
		t.Fatalf("low coverage target must pass: code=%d\n%s", code, out)
	}

	// Step 8: docs and skill are always available.
	if out, code := run("docs"); code != 0 || !strings.Contains(out, "migrate-from-1.6.x-to-2.0.0") {
		t.Fatalf("docs: code=%d\n%s", code, out)
	}
	if out, code := run("skill"); code != 0 || !strings.Contains(out, "drift accept") {
		t.Fatalf("skill: code=%d\n%s", code, out)
	}
}
