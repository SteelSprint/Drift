package cli_test

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/commands"
	"drift/cli/output"
	"drift/internal/testutil"
)

// CLI tests for the --dry-run class (cli.dry_run): every command declares
// reader or writer, a reader ignores the flag, and every writer writes
// nothing and exits 3.

// TestDryRun_EveryCommandHasClass walks the registry.
func TestDryRun_EveryCommandHasClass(t *testing.T) {
	for name, cmd := range cli.Registry {
		if cmd.Meta().Class == commands.ClassUnset {
			t.Errorf("command %q has no reader/writer class", name)
		}
	}
}

// TestDryRun_WritersWriteNothing runs every writer with --dry-run on a
// fixture and checks exit 3 and an unchanged tree.
func TestDryRun_WritersWriteNothing(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", "// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d %s", code, out)
	}
	out, _ := run("status")
	hash := firstClosureHash(t, out)

	// A 1.x project for doctor.
	legacy := t.TempDir()
	testutil.WriteSpecFile(t, legacy, "main.drift.xml", `<main><spec id="a">A.</spec></main>`)
	initState(t, legacy)

	cases := []struct {
		dir   string
		args  []string
		class commands.Class
	}{
		{dir, []string{"init"}, commands.ClassWriter},
		{dir, []string{"accept", hash}, commands.ClassWriter},
		{legacy, []string{"doctor", "version-migrate"}, commands.ClassWriter},
	}
	for _, c := range cases {
		before := snapshotTree(t, c.dir)
		out, code := cli.RunWithRender(append([]string{c.args[0], "--dry-run"}, c.args[1:]...), c.dir, output.PlainPresenter{})
		if code != 3 {
			t.Errorf("%v --dry-run: code=%d, want 3\n%s", c.args, code, out)
		}
		after := snapshotTree(t, c.dir)
		if diff := treeDiff(before, after); len(diff) > 0 {
			t.Errorf("%v --dry-run changed: %v", c.args, diff)
		}
	}
}

// TestDryRun_DoesNotCreateLockFile pins cli.dry_run and fileio.locking: a
// dry-run writer must not create the lock anchor .drift/drift-session.lock.
// The other writer test cannot see this, because its fixture already has the
// lock file (an earlier non-dry-run init created it).
func TestDryRun_DoesNotCreateLockFile(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", "// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	if out, code := run("init"); code != 0 {
		t.Fatalf("init: %d %s", code, out)
	}
	// Remove the lock anchor so the dry run starts without it.
	lockPath := filepath.Join(dir, ".drift", "drift-session.lock")
	if err := os.Remove(lockPath); err != nil {
		t.Fatalf("precondition: remove lock: %v", err)
	}

	before := snapshotTree(t, dir)
	out, code := run("rename", "--dry-run", "+ca", "+cb")
	if code != 3 {
		t.Fatalf("rename --dry-run: code=%d, want 3\n%s", code, out)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Errorf("rename --dry-run created the lock file: %v", err)
	}
	if diff := treeDiff(before, snapshotTree(t, dir)); len(diff) > 0 {
		t.Errorf("rename --dry-run changed: %v", diff)
	}
}

// TestDryRun_InitDoesNotCreateDriftDir pins that `init --dry-run` on an
// uninitialized folder creates nothing — not even .drift/.
func TestDryRun_InitDoesNotCreateDriftDir(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"init", "--dry-run"}, dir, output.PlainPresenter{})
	if code != 3 {
		t.Fatalf("init --dry-run: code=%d, want 3\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(dir, ".drift")); !os.IsNotExist(err) {
		t.Errorf("init --dry-run created .drift/: %v", err)
	}
}

// TestDryRun_ReadersRunNormally pins that a reader ignores --dry-run and
// keeps its normal exit code.
func TestDryRun_ReadersRunNormally(t *testing.T) {
	dir := t.TempDir()
	for name, content := range testutil.ModuleSpecFiles("m", [2]string{"a", "A."}) {
		testutil.WriteSpecFile(t, dir, name, content)
	}
	testutil.WriteCodeFile(t, dir, "code.go", "// d~start(+ca, :m.a)\npackage main\n// d~end(+ca)\n")
	run := func(args ...string) (string, int) {
		return cli.RunWithRender(args, dir, output.PlainPresenter{})
	}
	run("init")
	if out, code := run("check", "--dry-run"); code != 1 || !strings.Contains(out, "FAIL") {
		t.Fatalf("check --dry-run: code=%d\n%s", code, out)
	}
	if out, code := run("status", "--dry-run"); code != 0 {
		t.Fatalf("status --dry-run: code=%d\n%s", code, out)
	}
	if out, code := run("inspect", "--dry-run"); code != 0 {
		t.Fatalf("inspect --dry-run: code=%d\n%s", code, out)
	}
}

func snapshotTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	snap := map[string]string{}
	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		data, _ := os.ReadFile(path)
		snap[filepath.ToSlash(rel)] = string(data)
		return nil
	})
	return snap
}

func treeDiff(before, after map[string]string) []string {
	var out []string
	for k, v := range before {
		if a, ok := after[k]; !ok || a != v {
			out = append(out, k)
		}
	}
	for k := range after {
		if _, ok := before[k]; !ok {
			out = append(out, "+"+k)
		}
	}
	sort.Strings(out)
	return out
}
