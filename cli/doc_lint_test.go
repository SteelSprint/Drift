package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestSkill_CommandTableWellFormed pins that every row of the CLI command
// table in the guide has exactly three pipes, so a merged row cannot slip in.
// Catches the earlier merge of the check and mark rows.
func TestSkill_CommandTableWellFormed(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"skill"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("skill: code=%d", code)
	}
	inTable := false
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "## CLI command reference") {
			inTable = true
			continue
		}
		if inTable && strings.HasPrefix(l, "Global flags") {
			break
		}
		if !inTable || !strings.HasPrefix(l, "|") {
			continue
		}
		if n := strings.Count(l, "|"); n != 3 {
			t.Fatalf("command table row has %d pipes, want 3: %q", n, l)
		}
	}
}
