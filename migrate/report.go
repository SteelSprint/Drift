package migrate

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// d~start(+mgjsonc, :migrate.drift_folder)

const jsoncHead = `{
  // The JSON schema for this file. Editors use it for completion and validation.
  "$schema": "https://raw.githubusercontent.com/SteelSprint/Drift/v2.0.0/schema/drift.schema.json",

  // The version of this file's format. Drift uses it for migrations.
  "version": 1,

  "options": {
    // Turn colored output off. The NO_COLOR environment variable overrides this.
    "noColor": false
  }`

const jsoncCoverageHelp = `  // Coverage targets for ` + "`drift check`" + `.
  // "target" is the minimum percentage of lines under linked markers, for the
  // whole project. Each entry in "paths" adds a stricter or looser minimum for
  // the files whose path starts with "pattern".`

const jsoncCoverageOff = `

  // Coverage targets for ` + "`drift check`" + `. Remove the comment markers to use them.
  // "target" is the minimum percentage of lines under linked markers, for the
  // whole project. Each entry in "paths" adds a stricter or looser minimum for
  // the files whose path starts with "pattern".
  //
  // "coverage": {
  //   "target": 80,
  //   "paths": [
  //     { "pattern": "cmd/", "target": 90 }
  //   ]
  // }
}
`

type coverageXML struct {
	Target struct {
		Lines string `xml:"lines,attr"`
	} `xml:"target"`
	Paths []struct {
		Pattern string `xml:"pattern,attr"`
		Target  string `xml:"target,attr"`
	} `xml:"path"`
}

// driftFolder plans drift.jsonc and the .drift/ files to delete. See
// migrate.drift_folder.
func (m *migration) driftFolder() error {
	data, err := os.ReadFile(filepath.Join(m.dir, ".drift", "coverage.xml"))
	switch {
	case os.IsNotExist(err):
		m.jsonc = jsoncHead + jsoncCoverageOff
	case err != nil:
		return err
	default:
		var c coverageXML
		if err := xml.Unmarshal(data, &c); err != nil {
			return &Error{Problems: []string{".drift/coverage.xml: " + err.Error()}}
		}
		var b strings.Builder
		b.WriteString(jsoncHead + ",\n\n" + jsoncCoverageHelp + "\n")
		for _, comment := range xmlComments(data) {
			b.WriteString("  // " + comment + "\n")
		}
		b.WriteString("  \"coverage\": {\n    \"target\": " + strings.TrimSpace(c.Target.Lines))
		if len(c.Paths) > 0 {
			b.WriteString(",\n    \"paths\": [\n")
			for i, p := range c.Paths {
				sep := ","
				if i == len(c.Paths)-1 {
					sep = ""
				}
				fmt.Fprintf(&b, "      { \"pattern\": %q, \"target\": %s }%s\n", p.Pattern, strings.TrimSpace(p.Target), sep)
			}
			b.WriteString("    ]")
		}
		b.WriteString("\n  }\n}\n")
		m.jsonc = b.String()
		m.driftGone = append(m.driftGone, "coverage.xml")
		m.report.DriftFiles = append(m.report.DriftFiles, ".drift/coverage.xml: moved into drift.jsonc")
	}
	m.report.DriftFiles = append([]string{"drift.jsonc: created"}, m.report.DriftFiles...)
	for _, name := range []string{"theme.xml", "user-settings.xml"} {
		if m.exists(filepath.Join(".drift", name)) {
			m.driftGone = append(m.driftGone, name)
			m.report.DriftFiles = append(m.report.DriftFiles, ".drift/"+name+": deleted")
		}
	}
	m.report.DriftFiles = append(m.report.DriftFiles, ".drift/state.lock: deleted")
	return m.gitignoreLockLine()
}

// gitignoreLockLine plans the change of the 1.x lock line in .drift/.gitignore
// to the 2.0 lock file. Other lines and the line endings stay. See
// migrate.drift_folder.
func (m *migration) gitignoreLockLine() error {
	data, err := os.ReadFile(filepath.Join(m.dir, ".drift", ".gitignore"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	changed := false
	for i, l := range lines {
		body := strings.TrimSuffix(l, "\r")
		if strings.TrimSpace(body) == "state.lock" {
			lines[i] = strings.Replace(l, "state.lock", "drift-session.lock", 1)
			changed = true
		}
	}
	if changed {
		m.gitignore = strings.Join(lines, "\n")
		m.report.DriftFiles = append(m.report.DriftFiles, ".drift/.gitignore: state.lock becomes drift-session.lock")
	}
	return nil
}

// xmlComments returns the trimmed text of each XML comment in data.
func xmlComments(data []byte) []string {
	var out []string
	dec := xml.NewDecoder(strings.NewReader(string(data)))
	for {
		tok, err := dec.Token()
		if err != nil {
			return out
		}
		if c, ok := tok.(xml.Comment); ok {
			for _, line := range strings.Split(strings.TrimSpace(string(c)), "\n") {
				out = append(out, strings.TrimSpace(line))
			}
		}
	}
}

// d~end(+mgjsonc)

// d~start(+mgold, :migrate.old_commands)

var oldCommand = regexp.MustCompile(`\bdrift\s+(todo|diff\s+--all|diff|show|list|reset|link|unlink|coverage\s+--check)\b`)

var newCommand = map[string]string{
	"todo":             "`drift status` (view) or `drift check` (gate)",
	"diff --all":       "`drift status -vvv`",
	"diff":             "`drift status <hash>`",
	"show":             "`drift inspect <ref>`",
	"list":             "`drift inspect`",
	"reset":            "`drift accept <hash>`",
	"link":             "the links on the start declaration in the code",
	"unlink":           "the links on the start declaration in the code",
	"coverage --check": "`drift check`, with coverage targets in drift.jsonc",
}

// findOldCommands reports the 1.x commands in every walked text file and
// every converted spec file. It changes nothing. See migrate.old_commands.
func (m *migration) findOldCommands() {
	files := map[string]string{}
	for _, rel := range m.scan1.FilesWalked {
		if content, ok := m.codeOut[rel]; ok {
			files[rel] = content
		} else if data, err := os.ReadFile(filepath.Join(m.dir, filepath.FromSlash(rel))); err == nil {
			files[rel] = string(data)
		}
	}
	for rel, content := range m.specOut {
		files[rel] = content
	}
	for rel, content := range files {
		for i, line := range strings.Split(content, "\n") {
			for _, g := range oldCommand.FindAllStringSubmatch(line, -1) {
				key := strings.Join(strings.Fields(g[1]), " ")
				m.report.OldCommands = append(m.report.OldCommands, OldCommand{
					File: rel, Line: i + 1, Old: "drift " + key, New: newCommand[key],
				})
			}
		}
	}
	sort.Slice(m.report.OldCommands, func(a, b int) bool {
		x, y := m.report.OldCommands[a], m.report.OldCommands[b]
		if x.File != y.File {
			return x.File < y.File
		}
		return x.Line < y.Line
	})
}

// d~end(+mgold)

// d~start(+mgtext, :migrate.report)

// Text renders the report for the CLI. See migrate.report.
func (r Report) Text() string {
	var b strings.Builder
	if r.DryRun {
		b.WriteString("Dry run: the migration to Drift 2.0 would make these changes. Nothing was written.\n")
	} else {
		b.WriteString("The project now uses the Drift 2.0 format.\n")
	}
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n" + title + "\n")
		for _, l := range lines {
			b.WriteString("  " + l + "\n")
		}
	}
	var lines []string
	for _, f := range r.SpecFiles {
		lines = append(lines, f.From+" → "+f.To)
	}
	section("Spec files converted:", lines)
	section("Markdown spec files with changed links:", r.LinkFiles)
	section("Code files with changed marker lines:", r.CodeFiles)
	lines = nil
	for _, f := range r.IDRenames {
		lines = append(lines, f.From+" → "+f.To)
	}
	section("IDs changed to lowercase:", lines)
	lines = nil
	for _, h := range r.HashChanges {
		lines = append(lines, h.ID+": "+h.Reason+". The baseline was carried forward.")
	}
	section("Hashes that changed:", lines)
	section("Drift that stays open (these nodes keep their old baseline):", r.OpenDrift)
	section("Settings and .drift/ files:", r.DriftFiles)
	lines = nil
	for _, c := range r.OldCommands {
		lines = append(lines, fmt.Sprintf("%s:%d: `%s` → %s", c.File, c.Line, c.Old, c.New))
	}
	section("1.x commands to edit by hand (the migration did not change them):", lines)
	return b.String()
}

// d~end(+mgtext)
