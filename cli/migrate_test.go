package cli_test

// CLI-level tests for `drift doctor version-migrate` (migrate/migrate.drift.md).
// Each fixture is a 1.x project with the state that the 1.x commands leave.
// The main check: after the migration, a 2.0 scan opens no closures, except
// the ones that were open before.

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
	"drift/core"
	"drift/internal/fileio"
	"drift/orchestrator"
	"drift/scanner"
	"drift/statestore"
)

type project struct {
	t   *testing.T
	dir string
}

func (p project) run(args ...string) (string, int) {
	return cli.RunWithRender(args, p.dir, output.PlainPresenter{})
}

func (p project) read(name string) string {
	p.t.Helper()
	data, err := os.ReadFile(filepath.Join(p.dir, name))
	if err != nil {
		p.t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func (p project) exists(name string) bool {
	_, err := os.Stat(filepath.Join(p.dir, name))
	return err == nil
}

func (p project) write(name, content string) {
	p.t.Helper()
	full := filepath.Join(p.dir, name)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

// oneX builds a clean 1.x project from files, as 1.x `init`, `link`, and
// `reset` of every closure would leave it: the 1.x scan is the baseline, and
// each pair (marker, spec) is a stored link. The CLI reads only 2.0, so the
// fixture writes the 1.x state directly.
func oneX(t *testing.T, files map[string]string, links ...[2]string) project {
	t.Helper()
	p := project{t: t, dir: t.TempDir()}
	for name, content := range files {
		p.write(name, content)
	}
	oneXState(t, p.dir, links...)
	return p
}

// initState creates .drift/ with an empty state, plus the lock file and the
// gitignore, and no drift.jsonc. Use it to initialize a 1.x fixture: a 2.0
// init writes drift.jsonc, and the migration refuses such a project.
func initState(t *testing.T, dir string) {
	t.Helper()
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if err := statestore.NewFileStateStore(dir).Save(sess, statestore.State{}); err != nil {
		t.Fatal(err)
	}
	p := project{t: t, dir: dir}
	p.write(".drift/state.lock", "")
	p.write(".drift/.gitignore", "# User-specific settings — not committed\nuser-settings.xml\n# Runtime lock file — not committed\nstate.lock\n# Rate-limit telemetry — not committed\nfriction.json\n")
}

// oneXState writes the state, lock file, and gitignore of an initialized 1.x
// project into dir, without drift.jsonc. A 2.0 init must not be used on a 1.x
// fixture: the migration refuses a project that has drift.jsonc.
func oneXState(t *testing.T, dir string, links ...[2]string) {
	t.Helper()
	scan, err := scanner.NewFileScanner(dir).WithOneX().Scan()
	if err != nil {
		t.Fatalf("1.x scan: %v", err)
	}
	state := statestore.State{Specs: scan.Specs, Markers: scan.Markers, Edges: scan.Edges}
	for _, l := range links {
		state.Edges = append(state.Edges, core.Edge{From: l[0], To: l[1]})
	}
	sess, err := fileio.BeginCreate(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if err := statestore.NewFileStateStore(dir).Save(sess, state); err != nil {
		t.Fatal(err)
	}
	project{t: t, dir: dir}.write(".drift/state.lock", "")
	project{t: t, dir: dir}.write(".drift/.gitignore", "# User-specific settings — not committed\nuser-settings.xml\n# Runtime lock file — not committed\nstate.lock\n# Rate-limit telemetry — not committed\nfriction.json\n")
}

func (p project) migrate(wantCode int, args ...string) string {
	p.t.Helper()
	out, code := p.run(append([]string{"doctor", "version-migrate"}, args...)...)
	if code != wantCode {
		p.t.Fatalf("migrate: code=%d want %d\n%s", code, wantCode, out)
	}
	return out
}

// todo2 runs a 2.0 todo through the orchestrator.
func (p project) todo2() core.EvaluatedState {
	p.t.Helper()
	sess, err := fileio.Begin(p.dir)
	if err != nil {
		p.t.Fatal(err)
	}
	defer sess.Close()
	orch := orchestrator.NewOrchestrator(statestore.NewFileStateStore(p.dir),
		scanner.NewFileScanner(p.dir), statestore.NewBaselineStore())
	state, err := orch.Todo(sess)
	if err != nil {
		p.t.Fatalf("2.0 todo: %v", err)
	}
	return state
}

func (p project) assertClean2() {
	p.t.Helper()
	s := p.todo2()
	if len(s.Closures) != 0 {
		p.t.Fatalf("2.0 scan opened %d closures: %+v", len(s.Closures), s.Closures)
	}
	if len(s.Orphans) != 0 {
		p.t.Fatalf("2.0 scan has orphans: %v", s.Orphans)
	}
	linked := map[string]bool{}
	for _, e := range s.LinkEdges {
		linked[e.From] = true
	}
	for _, m := range s.Markers {
		if !linked[m.ID] {
			p.t.Fatalf("2.0 scan: marker %s is unlinked", m.ID)
		}
	}
}

// snapshot returns every file of the project with its bytes.
func (p project) snapshot() map[string]string {
	p.t.Helper()
	snap := map[string]string{}
	filepath.Walk(p.dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(p.dir, path)
		data, _ := os.ReadFile(path)
		snap[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return snap
}

func assertSameTree(t *testing.T, before, after map[string]string) {
	t.Helper()
	var diffs []string
	for k, v := range before {
		if a, ok := after[k]; !ok || a != v {
			diffs = append(diffs, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			diffs = append(diffs, "+"+k)
		}
	}
	sort.Strings(diffs)
	if len(diffs) > 0 {
		t.Fatalf("files changed: %v", diffs)
	}
}

func mk(id string) string  { return "// D! id=" + id + " range-start" }
func end(id string) string { return "// D! id=" + id + " range-end" }

// TestMigrate_OneSpecOneMarker pins the basic conversion: the spec file, the
// marker lines with the link, the report, and a clean 2.0 scan, without git.
func TestMigrate_OneSpecOneMarker(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">Spec a.</spec></main>`,
		"x.go":           "package x\n" + mk("ma") + "\nfunc a() {}\n" + end("ma") + "\n",
	}, [2]string{"ma", "main.a"})
	if p.exists(".git") {
		t.Fatal("fixture must have no git repository")
	}
	out := p.migrate(0)
	if p.exists("main.drift.xml") || !p.exists("main.drift.md") {
		t.Fatal("spec file not converted")
	}
	if got := p.read("main.drift.md"); got != "# main\n\n## a\n\nSpec a.\n" {
		t.Fatalf("main.drift.md:\n%q", got)
	}
	if got := p.read("x.go"); got != "package x\n// d~start(+ma, :main.a)\nfunc a() {}\n// d~end(+ma)\n" {
		t.Fatalf("x.go:\n%q", got)
	}
	for _, want := range []string{"main.drift.xml → main.drift.md", "x.go"} {
		if !strings.Contains(out, want) {
			t.Fatalf("report misses %q:\n%s", want, out)
		}
	}
	if p.exists(".drift/state.lock") {
		t.Fatal(".drift/state.lock must be deleted")
	}
	p.assertClean2()
}

// TestMigrate_RefsAndEntities pins refs across files, same-file refs,
// self-closing refs, and XML entities, which must keep every spec hash.
func TestMigrate_RefsAndEntities(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml":      `<main><import path="./auth/auth.drift.xml"/><spec id="top">Top uses <ref spec="auth.login">login</ref> and <ref spec="main.base"/>.</spec><spec id="base">a &lt; b &amp;&amp; c</spec></main>`,
		"auth/auth.drift.xml": `<module name="auth"><spec id="login">Login cites <ref spec="main.base">base</ref>.</spec></module>`,
		"x.go":                "package x\n" + mk("mx") + "\nx\n" + end("mx") + "\n",
	}, [2]string{"mx", "main.top"})
	p.migrate(0)
	main := p.read("main.drift.md")
	for _, want := range []string{
		"# main\n\n## Imports\n\n- [auth](./auth/auth.drift.md)\n",
		"Top uses [login](./auth/auth.drift.md#login) and [](#base).",
		"a &lt; b &amp;&amp; c",
	} {
		if !strings.Contains(main, want) {
			t.Fatalf("main.drift.md misses %q:\n%s", want, main)
		}
	}
	if auth := p.read("auth/auth.drift.md"); !strings.Contains(auth, "Login cites [base](../main.drift.md#base).") {
		t.Fatalf("auth.drift.md:\n%s", auth)
	}
	p.assertClean2()
}

// TestMigrate_RefLabelWhitespace pins that whitespace at the start or end of a
// ref label goes outside the link brackets, so the canonical text and the hash
// do not change and no drift opens.
func TestMigrate_RefLabelWhitespace(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": "<main><spec id=\"a\">see <ref spec=\"main.b\">\nbee </ref>here</spec><spec id=\"b\">B.</spec></main>",
		"x.go":           "package x\n" + mk("mx") + "\nx\n" + end("mx") + "\n",
	}, [2]string{"mx", "main.a"})
	p.migrate(0)
	if main := p.read("main.drift.md"); !strings.Contains(main, "see \n[bee](#b) here") {
		t.Fatalf("main.drift.md:\n%s", main)
	}
	p.assertClean2()
}

// TestMigrate_MeaningChangeFails pins the structure check: spec text that
// Markdown reads as a heading must fail, name the spec, and change nothing.
func TestMigrate_MeaningChangeFails(t *testing.T) {
	for name, text := range map[string]string{
		"atx":    "first line\n## sneaky\nmore",
		"h1":     "first line\n# sneaky\nmore",
		"setext": "first line\n---\nmore",
		"link":   "see [b](#b) here",
	} {
		t.Run(name, func(t *testing.T) {
			p := oneX(t, map[string]string{
				"main.drift.xml": "<main><spec id=\"a\">" + text + "</spec><spec id=\"b\">B.</spec></main>",
			})
			before := p.snapshot()
			out := p.migrate(2)
			if !strings.Contains(out, "main.a") {
				t.Fatalf("error must name the spec:\n%s", out)
			}
			assertSameTree(t, before, p.snapshot())
		})
	}
}

// TestMigrate_OpenDriftStays pins that drift open before the migration stays
// open after it, for a spec and for a marker.
func TestMigrate_OpenDriftStays(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">Spec a.</spec><spec id="b">Spec b.</spec></main>`,
		"x.go":           mk("ma") + "\nold\n" + end("ma") + "\n" + mk("mb") + "\nb\n" + end("mb") + "\n",
	}, [2]string{"ma", "main.a"}, [2]string{"mb", "main.b"})
	p.write("main.drift.xml", `<main><spec id="a">Spec a, changed.</spec><spec id="b">Spec b.</spec></main>`)
	p.write("x.go", mk("ma")+"\nold\n"+end("ma")+"\n"+mk("mb")+"\nb changed\n"+end("mb")+"\n")
	out := p.migrate(0)
	if !strings.Contains(out, "main.a") || !strings.Contains(out, "mb") {
		t.Fatalf("report must list the open drift:\n%s", out)
	}
	s := p.todo2()
	seeds := map[string]bool{}
	for _, c := range s.Closures {
		for _, ev := range c.Events {
			if ev.Kind != core.EventNodeChanged {
				t.Fatalf("unexpected event %+v", ev)
			}
			seeds[ev.Seed] = true
		}
	}
	if len(seeds) != 2 || !seeds["main.a"] || !seeds["mb"] {
		t.Fatalf("open drift lost or added: %v", seeds)
	}
}

// TestMigrate_ThreeSpecsOneLine pins decision D1: a marker with three links
// gets a one-line declaration, with the specs sorted.
func TestMigrate_ThreeSpecsOneLine(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="c">C.</spec><spec id="a">A.</spec><spec id="b">B.</spec></main>`,
		"x.go":           mk("m3") + "\nx\n" + end("m3") + "\n",
	}, [2]string{"m3", "main.c"}, [2]string{"m3", "main.a"}, [2]string{"m3", "main.b"})
	p.migrate(0)
	if got := p.read("x.go"); !strings.HasPrefix(got, "// d~start(+m3, :main.a, :main.b, :main.c)\nx\n") {
		t.Fatalf("x.go:\n%s", got)
	}
	p.assertClean2()
}

func markerHash(t *testing.T, dir, id string) string {
	t.Helper()
	sess, err := fileio.Begin(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	st, err := statestore.NewFileStateStore(dir).Load(sess)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range st.Markers {
		if m.ID == id {
			return m.Hash
		}
	}
	t.Fatalf("marker %s not in state", id)
	return ""
}

// TestMigrate_NestedKeepsOuterHash pins decision D1: the hash of a region
// that holds a nested marker does not change in the migration.
func TestMigrate_NestedKeepsOuterHash(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec><spec id="b">B.</spec><spec id="c">C.</spec></main>`,
		"x.go":           mk("outer") + "\nfunc a() {\n\t" + mk("inner") + "\n\tb()\n\t" + end("inner") + "\n}\n" + end("outer") + "\n",
	}, [2]string{"outer", "main.a"}, [2]string{"inner", "main.b"}, [2]string{"inner", "main.c"})
	before := markerHash(t, p.dir, "outer")
	p.migrate(0)
	if after := markerHash(t, p.dir, "outer"); after != before {
		t.Fatalf("outer hash changed: %s → %s", before, after)
	}
	p.assertClean2()
}

// TestMigrate_IgnoreSpanInRegion pins the one 1.x hash difference: ignore
// lines inside a region are now blanked. The hash changes, the report says
// why, and the baseline is carried, so no closure opens.
func TestMigrate_IgnoreSpanInRegion(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"x.go":           mk("ma") + "\n// D! instruction=ignore-span-start\n// D! id=example range-start\n// D! instruction=ignore-span-end\nx\n" + end("ma") + "\n",
	}, [2]string{"ma", "main.a"})
	before := markerHash(t, p.dir, "ma")
	out := p.migrate(0)
	if got := p.read("x.go"); !strings.Contains(got, "// d~ignoreStart()\n// D! id=example range-start\n// d~ignoreEnd()\n") {
		t.Fatalf("x.go:\n%s", got)
	}
	if after := markerHash(t, p.dir, "ma"); after == before {
		t.Fatal("hash must change: ignore lines are blanked in 2.0")
	}
	if !strings.Contains(out, "ma") || !strings.Contains(out, "ignore") {
		t.Fatalf("report must give the reason:\n%s", out)
	}
	p.assertClean2()
}

// TestMigrate_DryRun pins that --dry-run prints the report, writes nothing,
// and exits 3.
func TestMigrate_DryRun(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">Spec a.</spec></main>`,
		"x.go":           mk("ma") + "\nx\n" + end("ma") + "\n",
	}, [2]string{"ma", "main.a"})
	p.write(".drift/coverage.xml", `<coverage><target lines="50"/></coverage>`)
	before := p.snapshot()
	out := p.migrate(3, "--dry-run")
	if !strings.Contains(out, "main.drift.xml → main.drift.md") {
		t.Fatalf("dry run must print the report:\n%s", out)
	}
	assertSameTree(t, before, p.snapshot())
}

// TestMigrate_BrokenRefFails pins decision 2: a ref to a missing spec stops
// the migration, names the ref, and changes nothing.
func TestMigrate_BrokenRefFails(t *testing.T) {
	p := project{t: t, dir: t.TempDir()}
	p.write("main.drift.xml", `<main><spec id="a">A cites <ref spec="main.gone">gone</ref>.</spec></main>`)
	initState(t, p.dir)
	before := p.snapshot()
	out := p.migrate(2)
	if !strings.Contains(out, "main.a") || !strings.Contains(out, "main.gone") {
		t.Fatalf("error must name the ref:\n%s", out)
	}
	assertSameTree(t, before, p.snapshot())
}

// TestMigrate_LowercaseIDs pins decision 3: module, spec, and marker IDs
// become lowercase everywhere, and the project stays clean.
func TestMigrate_LowercaseIDs(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><import path="./auth.drift.xml"/><spec id="Top">Top cites <ref spec="Auth.LogIn">login</ref>.</spec></main>`,
		"auth.drift.xml": `<module name="Auth"><spec id="LogIn">Login.</spec></module>`,
		"x.go":           mk("cVal") + "\nx\n" + end("cVal") + "\n",
	}, [2]string{"cVal", "Auth.LogIn"}, [2]string{"cVal", "main.Top"})
	out := p.migrate(0)
	if got := p.read("auth.drift.md"); got != "# auth\n\n## login\n\nLogin.\n" {
		t.Fatalf("auth.drift.md:\n%q", got)
	}
	if !strings.Contains(p.read("main.drift.md"), "## top\n\nTop cites [login](./auth.drift.md#login).") {
		t.Fatalf("main.drift.md:\n%s", p.read("main.drift.md"))
	}
	if !strings.HasPrefix(p.read("x.go"), "// d~start(+cval, :auth.login, :main.top)\n") {
		t.Fatalf("x.go:\n%s", p.read("x.go"))
	}
	if !strings.Contains(out, "cVal → cval") || !strings.Contains(out, "Auth.LogIn → auth.login") {
		t.Fatalf("report must list the renames:\n%s", out)
	}
	p.assertClean2()
}

// TestMigrate_LowercaseCollisionFails pins that two IDs that become the same
// stop the migration and are both named.
func TestMigrate_LowercaseCollisionFails(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"x.go":           mk("ab") + "\nx\n" + end("ab") + "\n" + mk("AB") + "\ny\n" + end("AB") + "\n",
	}, [2]string{"ab", "main.a"}, [2]string{"AB", "main.a"})
	before := p.snapshot()
	out := p.migrate(2)
	if !strings.Contains(out, "ab") || !strings.Contains(out, "AB") {
		t.Fatalf("error must name both IDs:\n%s", out)
	}
	assertSameTree(t, before, p.snapshot())
}

// TestMigrate_SigilConflictFails pins decision 4: existing text that a 2.0
// scan would read as a declaration stops the migration with file and line.
func TestMigrate_SigilConflictFails(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"x.go":           mk("ma") + "\nx\n" + end("ma") + "\n",
		"notes.txt":      "line one\nuse d~start to begin\n",
	}, [2]string{"ma", "main.a"})
	before := p.snapshot()
	out := p.migrate(2)
	if !strings.Contains(out, "notes.txt:2") {
		t.Fatalf("error must name the file and line:\n%s", out)
	}
	assertSameTree(t, before, p.snapshot())
}

// TestMigrate_DriftFolder pins the .drift/ changes: coverage.xml becomes
// drift.jsonc with its comment, and the theme and user-settings files go.
func TestMigrate_DriftFolder(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"x.go":           mk("ma") + "\nx\n" + end("ma") + "\n",
	}, [2]string{"ma", "main.a"})
	p.write(".drift/coverage.xml", "<coverage>\n  <!-- baseline: 63% -->\n  <target lines=\"80\"/>\n  <path pattern=\"cmd/\" target=\"90\"/>\n</coverage>\n")
	p.write(".drift/theme.xml", "<theme/>")
	p.write(".drift/user-settings.xml", "<settings/>")
	p.migrate(0)
	for _, gone := range []string{".drift/coverage.xml", ".drift/theme.xml", ".drift/user-settings.xml"} {
		if p.exists(gone) {
			t.Fatalf("%s must be deleted", gone)
		}
	}
	jsonc := p.read("drift.jsonc")
	for _, want := range []string{
		`"$schema": "https://raw.githubusercontent.com/SteelSprint/Drift/v2.0.0/schema/drift.schema.json"`,
		`"version": 1`, `"noColor": false`,
		"// baseline: 63%", `"coverage": {`, `"target": 80`, `{ "pattern": "cmd/", "target": 90 }`,
	} {
		if !strings.Contains(jsonc, want) {
			t.Fatalf("drift.jsonc misses %q:\n%s", want, jsonc)
		}
	}
	p.assertClean2()
}

// TestMigrate_NoCoverageTemplate pins that without coverage.xml, drift.jsonc
// is the template with the coverage section commented out.
func TestMigrate_NoCoverageTemplate(t *testing.T) {
	p := oneX(t, map[string]string{"main.drift.xml": `<main></main>`})
	p.migrate(0)
	jsonc := p.read("drift.jsonc")
	if !strings.Contains(jsonc, `// "coverage": {`) || strings.Contains(jsonc, "\n  \"coverage\"") {
		t.Fatalf("drift.jsonc:\n%s", jsonc)
	}
}

// TestMigrate_OldCommandsReported pins decision 7: 1.x commands in any text
// file are reported with their 2.0 replacement and are not changed.
func TestMigrate_OldCommandsReported(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">Run drift list to see specs.</spec></main>`,
		"Makefile":       "gate:\n\t./drift todo\n",
		"README.md":      "Use `drift reset <hash>` after review.\n",
	})
	out := p.migrate(0)
	for _, want := range []string{"Makefile:2", "drift check", "README.md:1", "drift accept", "main.drift.md:5", "drift inspect"} {
		if !strings.Contains(out, want) {
			t.Fatalf("report misses %q:\n%s", want, out)
		}
	}
	if p.read("Makefile") != "gate:\n\t./drift todo\n" {
		t.Fatal("Makefile must not change")
	}
}

// TestMigrate_MarkdownLinksToXML pins that an existing Markdown spec file
// keeps its text, and its links to XML spec files point to the new files.
func TestMigrate_MarkdownLinksToXML(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><import path="./notes.drift.md"/><import path="./auth.drift.xml"/></main>`,
		"auth.drift.xml": `<module name="auth"><spec id="Login">Login.</spec></module>`,
		"notes.drift.md": "# notes\n\n## n\n\nNotes cite [login](./auth.drift.xml#Login).\n",
		"x.go":           mk("mn") + "\nx\n" + end("mn") + "\n",
	}, [2]string{"mn", "notes.n"}, [2]string{"mn", "auth.Login"})
	out := p.migrate(0)
	if got := p.read("notes.drift.md"); got != "# notes\n\n## n\n\nNotes cite [login](./auth.drift.md#login).\n" {
		t.Fatalf("notes.drift.md:\n%q", got)
	}
	if !strings.Contains(out, "notes.drift.md") {
		t.Fatalf("report must list the Markdown file:\n%s", out)
	}
	p.assertClean2()
}

// TestMigrate_Preconditions pins the precondition errors: an already
// migrated project and an existing drift.jsonc.
func TestMigrate_Preconditions(t *testing.T) {
	p := oneX(t, map[string]string{"main.drift.md": "# main\n"})
	if out := p.migrate(2); !strings.Contains(out, "main.drift.xml") {
		t.Fatalf("want the 1.x entry error:\n%s", out)
	}
	p = oneX(t, map[string]string{"main.drift.xml": `<main></main>`, "drift.jsonc": "{}"})
	if out := p.migrate(2); !strings.Contains(out, "drift.jsonc") {
		t.Fatalf("want the drift.jsonc error:\n%s", out)
	}
}

// TestMigrate_UnimportedXMLFails pins that an XML spec file outside the
// import graph stops the migration, because 2.0 rejects any XML spec file.
func TestMigrate_UnimportedXMLFails(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml":  `<main></main>`,
		"stray.drift.xml": `<module name="stray"><spec id="s">S.</spec></module>`,
	})
	if out := p.migrate(2); !strings.Contains(out, "stray.drift.xml") {
		t.Fatalf("error must name the file:\n%s", out)
	}
}

// TestDoctor_NeedsSubcommand pins that `drift doctor` alone, or with an
// unknown subcommand, is an error that lists version-migrate.
func TestDoctor_NeedsSubcommand(t *testing.T) {
	p := oneX(t, map[string]string{"main.drift.xml": `<main></main>`})
	for _, args := range [][]string{{"doctor"}, {"doctor", "bogus"}} {
		out, code := p.run(args...)
		if code != 2 || !strings.Contains(out, "version-migrate") {
			t.Fatalf("%v: code=%d\n%s", args, code, out)
		}
	}
}

// TestMigrate_DeletedMarkerKeepsDrift pins a marker that is in the baseline
// but no longer on disk: its stored link cannot be written to code, the
// migration still succeeds, and the removal stays open in 2.0.
func TestMigrate_DeletedMarkerKeepsDrift(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"x.go":           mk("ma") + "\nx\n" + end("ma") + "\n" + mk("gone") + "\ny\n" + end("gone") + "\n",
	}, [2]string{"ma", "main.a"}, [2]string{"gone", "main.a"})
	p.write("x.go", mk("ma")+"\nx\n"+end("ma")+"\n")
	out := p.migrate(0)
	if !strings.Contains(out, "gone") {
		t.Fatalf("report must list the open drift:\n%s", out)
	}
	s := p.todo2()
	if len(s.Closures) != 1 {
		t.Fatalf("want one closure, got %+v", s.Closures)
	}
	for _, ev := range s.Closures[0].Events {
		if ev.Seed != "gone" {
			t.Fatalf("unexpected event %+v", ev)
		}
	}
}

// TestMigrate_CRLF pins that CRLF spec and code files migrate with their
// hashes carried, so no closure opens.
func TestMigrate_CRLF(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": "<main>\r\n<spec id=\"a\">Line one.\r\nLine two.</spec>\r\n</main>\r\n",
		"x.go":           mk("ma") + "\r\nx\r\n" + end("ma") + "\r\n",
	}, [2]string{"ma", "main.a"})
	p.migrate(0)
	if got := p.read("x.go"); got != "// d~start(+ma, :main.a)\r\nx\r\n// d~end(+ma)\r\n" {
		t.Fatalf("x.go:\n%q", got)
	}
	p.assertClean2()
}

// TestMigrate_KeepsFileMode pins that a rewritten script keeps its mode.
func TestMigrate_KeepsFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not kept on Windows")
	}
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><spec id="a">A.</spec></main>`,
		"run.sh":         "#!/bin/sh\n# D! id=ma range-start\necho hi\n# D! id=ma range-end\n",
	}, [2]string{"ma", "main.a"})
	if err := os.Chmod(filepath.Join(p.dir, "run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.migrate(0)
	info, err := os.Stat(filepath.Join(p.dir, "run.sh"))
	if err != nil || info.Mode().Perm() != 0o755 {
		t.Fatalf("mode lost: %v %v", info.Mode(), err)
	}
	p.assertClean2()
}

// TestMigrate_MarkdownImportsXML pins that a Markdown spec file that imports
// an XML spec file gets the new import path.
func TestMigrate_MarkdownImportsXML(t *testing.T) {
	p := oneX(t, map[string]string{
		"main.drift.xml": `<main><import path="./hub.drift.md"/></main>`,
		"hub.drift.md":   "# hub\n\n## Imports\n\n- [leaf](./leaf.drift.xml)\n\n## h\n\nHub.\n",
		"leaf.drift.xml": `<module name="leaf"><spec id="l">Leaf.</spec></module>`,
		"x.go":           mk("mh") + "\nx\n" + end("mh") + "\n",
	}, [2]string{"mh", "hub.h"}, [2]string{"mh", "leaf.l"})
	p.migrate(0)
	if got := p.read("hub.drift.md"); !strings.Contains(got, "- [leaf](./leaf.drift.md)\n") {
		t.Fatalf("hub.drift.md:\n%s", got)
	}
	p.assertClean2()
}

// TestMigrate_GitignoreLockLine pins that the 1.x lock line in
// .drift/.gitignore becomes the 2.0 lock line, every other line stays, the
// report lists the change, and a .gitignore without the line is not touched.
func TestMigrate_GitignoreLockLine(t *testing.T) {
	p := oneX(t, map[string]string{"main.drift.xml": `<main><spec id="a">A.</spec></main>`})
	p.write(".drift/.gitignore", "# Runtime lock file — not committed\nstate.lock\r\nfriction.json\n/state.lock.bak\n")
	if out := p.migrate(3, "--dry-run"); !strings.Contains(out, ".drift/.gitignore: state.lock becomes drift-session.lock") {
		t.Fatalf("dry-run report misses the .gitignore change:\n%s", out)
	}
	out := p.migrate(0)
	if !strings.Contains(out, ".drift/.gitignore: state.lock becomes drift-session.lock") {
		t.Fatalf("report misses the .gitignore change:\n%s", out)
	}
	if got := p.read(".drift/.gitignore"); got != "# Runtime lock file — not committed\ndrift-session.lock\r\nfriction.json\n/state.lock.bak\n" {
		t.Fatalf(".drift/.gitignore:\n%q", got)
	}

	q := oneX(t, map[string]string{"main.drift.xml": `<main><spec id="a">A.</spec></main>`})
	q.write(".drift/.gitignore", "friction.json\n")
	if out := q.migrate(0); strings.Contains(out, ".gitignore") {
		t.Fatalf("report names an unchanged .gitignore:\n%s", out)
	}
	if got := q.read(".drift/.gitignore"); got != "friction.json\n" {
		t.Fatalf(".drift/.gitignore changed:\n%q", got)
	}
}
