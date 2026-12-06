package cli_test

import (
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// TestSkill_NamesReviewGate pins that the skill guide names the review gate and
// the token, and that `accept --help` mentions the token (cli.accept_review_gate,
// cli.skill).
func TestSkill_NamesReviewGate(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"skill"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("skill: code=%d\n%s", code, out)
	}
	for _, want := range []string{"-vvv", "drift accept <hash> <token>", "review token"} {
		if !strings.Contains(out, want) {
			t.Errorf("skill must name %q", want)
		}
	}
	help, _ := cli.RunWithRender([]string{"accept", "--help"}, dir, output.PlainPresenter{})
	if !strings.Contains(help, "token") {
		t.Errorf("accept --help must mention the token:\n%s", help)
	}
}

// TestSkill_NamesCompletion pins that the skill guide names the completion
// command and at least two shells (cli.completion_command, cli.skill).
func TestSkill_NamesCompletion(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"skill"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("skill: code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "drift completion") {
		t.Errorf("skill must name `drift completion`")
	}
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		if !strings.Contains(out, "drift completion "+shell) {
			t.Errorf("skill must name the %s script", shell)
		}
	}
}

// TestSkill_ArchitectGoodSpecs pins that the skill guide teaches how to
// architect good specs (layering, prose vs requirements, consistency, current
// state) and that the matching docs chapter is embedded.
func TestSkill_ArchitectGoodSpecs(t *testing.T) {
	dir := t.TempDir()
	out, code := cli.RunWithRender([]string{"skill"}, dir, output.PlainPresenter{})
	if code != 0 {
		t.Fatalf("skill: code=%d\n%s", code, out)
	}
	for _, want := range []string{
		"## Architect good specs",
		"intent",
		"implementation",
		"current state",
		"one term",
	} {
		if !strings.Contains(strings.ToLower(out), strings.ToLower(want)) {
			t.Errorf("skill must cover %q", want)
		}
	}
	doc, code := cli.RunWithRender([]string{"docs", "how-to-architect-good-specs"}, dir, output.PlainPresenter{})
	if code != 0 || !strings.Contains(doc, "How to architect good specs") {
		t.Fatalf("docs how-to-architect-good-specs: code=%d\n%s", code, doc)
	}
}
