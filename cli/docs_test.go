package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestDocs_SectionsAreUserDocs pins that `drift docs` lists only user
// documentation, never a spec file. Catches the embed of docs/docs.drift.md.
func TestDocs_SectionsAreUserDocs(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"docs"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("docs: code=%d\n%s", code, out)
	}
	if strings.Contains(out, "docs.drift") {
		t.Fatalf("internal spec leaked into the section list:\n%s", out)
	}
	for _, l := range strings.Split(out, "\n") {
		if strings.HasSuffix(strings.TrimSpace(l), ".drift") {
			t.Fatalf("internal section leaked: %q\n%s", l, out)
		}
	}
	if !strings.Contains(out, "why-drift-exists") {
		t.Fatalf("missing a user section:\n%s", out)
	}
}

// TestDocs_PrintsSection pins that a listed section prints and the migration
// guide is reachable.
func TestDocs_PrintsSection(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"docs", "migrate-from-1.6.x-to-2.0.0"}, dir, output.PlainPresenter{})
	if code != 0 || !strings.Contains(out, "Migrate from Drift 1.6.x to 2.0.0") {
		t.Fatalf("migration guide: code=%d\n%s", code, out)
	}
	if _, code := cli.RunWithRender([]string{"docs", "nope"}, dir, output.PlainPresenter{}); code != 2 {
		t.Fatalf("unknown section must exit 1")
	}
}

// TestDocs_EveryListedSectionPrints pins that each section the list names can
// be printed. Catches a name-mapping mismatch between list and print.
func TestDocs_EveryListedSectionPrints(t *testing.T) {
	dir := t.TempDir()
	list, code := cli.RunWithRender([]string{"docs"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("docs: %d", code)
	}
	for _, l := range strings.Split(list, "\n") {
		s := strings.TrimSpace(l)
		if s == "" || strings.HasPrefix(s, "Drift") || strings.HasPrefix(s, "Run ") {
			continue
		}
		out, code := cli.RunWithRender([]string{"docs", s}, dir, output.PlainPresenter{})
		if code != 0 || strings.TrimSpace(out) == "" {
			t.Errorf("section %q: code=%d, empty=%v", s, code, strings.TrimSpace(out) == "")
		}
	}
}
