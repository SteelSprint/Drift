// Package migrate converts a Drift 1.x project to the 2.0 format. See
// migrate/migrate.drift.md and DESIGN.md section 4.8.
package migrate

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"drift/core"
	"drift/internal/fileio"
	"drift/scanner"
	"drift/statestore"
)

// This file never writes the 2.0 sigil as one literal, so a 2.0 scan of
// this file finds no declarations in its strings.
const sigil = "d" + "~"

// d~start(+mgtypes, :migrate.report)

// Options control one migration run.
type Options struct {
	DryRun bool
}

// Rename is one changed name.
type Rename struct{ From, To string }

// HashChange is one node whose baseline hash changed, with the reason.
type HashChange struct{ ID, Reason string }

// OldCommand is one 1.x command found in a text file.
type OldCommand struct {
	File     string
	Line     int
	Old, New string
}

// Report describes what the migration did, or would do in a dry run.
type Report struct {
	DryRun      bool
	SpecFiles   []Rename
	LinkFiles   []string
	CodeFiles   []string
	IDRenames   []Rename
	HashChanges []HashChange
	OpenDrift   []string
	DriftFiles  []string
	OldCommands []OldCommand
}

// Error is a migration that stopped before it wrote anything.
type Error struct{ Problems []string }

func (e *Error) Error() string {
	return "version-migrate stopped. Nothing was written.\n  " + strings.Join(e.Problems, "\n  ")
}

// d~end(+mgtypes)

// d~start(+mgrun, :migrate.plan_then_write)

// migration holds the state of one run, from the plan to the writes.
type migration struct {
	dir   string
	sess  *fileio.Session
	state statestore.State
	scan1 scanner.ScanResult
	graph []*specFile
	probs []string

	moduleNew map[string]string // 1.x module → 2.0 module
	specNew   map[string]string // 1.x qualified spec ID → 2.0
	markerNew map[string]string // 1.x marker ID → 2.0
	fileNew   map[string]string // 1.x spec file path → 2.0 path
	fileOfMod map[string]string // 1.x module → 1.x spec file path

	specOut    map[string]string // 2.0 spec file path → content
	specLines  map[string][]lineSpec
	codeOut    map[string]string // code file path → rewritten content
	decls      map[string]scanner.DeclaredMarker
	scan2      scanner.ScanResult
	stageDir   string
	newState   statestore.State
	baselines  map[string]string
	jsonc      string
	driftGone  []string
	gitignore  string // new .drift/.gitignore, "" when it does not change
	deleteSpec []string

	report Report
}

// lineSpec maps the first line of a converted spec section to its 2.0 ID.
type lineSpec struct {
	line int
	id   string
}

// Run plans the migration of the 1.x project in dir and, unless DryRun is
// set, writes it. sess must hold the project lock. Nothing is written when
// an error is returned. See migrate.plan_then_write.
func Run(dir string, sess *fileio.Session, opts Options) (Report, error) {
	m := &migration{dir: dir, sess: sess}
	defer func() {
		if m.stageDir != "" {
			os.RemoveAll(m.stageDir)
		}
	}()
	steps := []func() error{
		m.preconditions, m.read, m.checkBrokenRefs, m.renameIDs,
		m.convertSpecs, m.rewriteMarkdown, m.rewriteMarkers, m.checkSigils,
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return Report{}, err
		}
		if len(m.probs) > 0 {
			return Report{}, &Error{Problems: m.probs}
		}
	}
	if err := m.verify(); err != nil {
		return Report{}, err
	}
	if len(m.probs) > 0 {
		return Report{}, &Error{Problems: m.probs}
	}
	if err := m.carryBaseline(); err != nil {
		return Report{}, err
	}
	if err := m.driftFolder(); err != nil {
		return Report{}, err
	}
	m.findOldCommands()
	m.report.DryRun = opts.DryRun
	if opts.DryRun {
		return m.report, nil
	}
	if err := m.write(); err != nil {
		return Report{}, err
	}
	return m.report, nil
}

// d~end(+mgrun)

// d~start(+mgpre, :migrate.broken_refs, :migrate.preconditions)

func (m *migration) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(m.dir, rel))
	return err == nil
}

// preconditions checks that the project is a 1.x project that can be
// migrated. See migrate.preconditions.
func (m *migration) preconditions() error {
	switch {
	case m.exists("main.drift.md"):
		return &Error{Problems: []string{"main.drift.md already exists: the project already uses the 2.0 entry file. The migration needs main.drift.xml and no main.drift.md."}}
	case !m.exists("main.drift.xml"):
		return &Error{Problems: []string{"main.drift.xml not found: this is not a Drift 1.x project."}}
	case m.exists("drift.jsonc"):
		return &Error{Problems: []string{"drift.jsonc already exists. Move it away, then run the migration again."}}
	}
	return nil
}

// read loads the state, the 1.x scan, and the spec graph.
func (m *migration) read() error {
	var err error
	if m.state, err = statestore.NewFileStateStore(m.dir).Load(m.sess); err != nil {
		return err
	}
	if m.scan1, err = scanner.NewFileScanner(m.dir).WithOneX().Scan(); err != nil {
		return &Error{Problems: []string{"the 1.x scan fails: " + err.Error()}}
	}
	for _, f := range m.scan1.UnimportedSpecFiles {
		if hasSuffixFold(f, ".drift.xml") {
			m.probs = append(m.probs, f+": this XML spec file is not imported. Drift 2.0 rejects every XML spec file. Import it or delete it.")
		}
	}
	if m.graph, err = readGraph(m.dir); err != nil {
		return err
	}
	return nil
}

// checkBrokenRefs stops on any ref to a spec that does not exist. See
// migrate.broken_refs.
func (m *migration) checkBrokenRefs() error {
	specs := map[string]bool{}
	for _, s := range m.scan1.Specs {
		specs[s.ID] = true
	}
	for _, e := range m.scan1.Edges {
		if specs[e.From] && !specs[e.To] {
			m.probs = append(m.probs, fmt.Sprintf("spec %s: the ref to %s names a spec that does not exist. Fix the ref.", e.From, e.To))
		}
	}
	sort.Strings(m.probs)
	return nil
}

// d~end(+mgpre)

// d~start(+mgids, :migrate.id_lowercase)

var idRule = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// renameIDs lowercases module, spec, and marker IDs and checks the 2.0 ID
// rule and collisions. See migrate.id_lowercase.
func (m *migration) renameIDs() error {
	m.moduleNew, m.specNew, m.markerNew = map[string]string{}, map[string]string{}, map[string]string{}
	m.fileNew, m.fileOfMod = map[string]string{}, map[string]string{}
	for _, f := range m.graph {
		m.fileOfMod[f.module] = f.rel
		m.fileNew[f.rel] = f.rel
		if f.isXML {
			m.fileNew[f.rel] = f.rel[:len(f.rel)-len(".drift.xml")] + ".drift.md"
		}
	}
	lower := func(kind string, olds []string, out map[string]string, check func(string) bool) {
		byNew := map[string]string{}
		sort.Strings(olds)
		for _, old := range olds {
			if _, done := out[old]; done {
				continue
			}
			nw := strings.ToLower(old)
			out[old] = nw
			if first, ok := byNew[nw]; ok {
				m.probs = append(m.probs, fmt.Sprintf("%s IDs `%s` and `%s` both become `%s`. Rename one of them.", kind, first, old, nw))
				continue
			}
			byNew[nw] = old
			if !check(nw) {
				m.probs = append(m.probs, fmt.Sprintf("%s ID `%s` breaks the 2.0 ID rule ^[a-z0-9][a-z0-9_-]*$. Rename it.", kind, old))
			}
		}
	}
	var mods, specs, markers []string
	for mod := range m.fileOfMod {
		mods = append(mods, mod)
	}
	for _, s := range m.scan1.Specs {
		specs = append(specs, s.ID)
	}
	for _, s := range m.state.Specs {
		specs = append(specs, s.ID)
	}
	for _, mk := range m.scan1.Markers {
		markers = append(markers, mk.ID)
	}
	for _, mk := range m.state.Markers {
		markers = append(markers, mk.ID)
	}
	lower("module", mods, m.moduleNew, idRule.MatchString)
	lower("spec", specs, m.specNew, func(id string) bool {
		parts := strings.Split(id, ".")
		return len(parts) == 2 && idRule.MatchString(parts[0]) && idRule.MatchString(parts[1])
	})
	lower("marker", markers, m.markerNew, idRule.MatchString)
	for _, table := range []map[string]string{m.moduleNew, m.specNew, m.markerNew} {
		for old, nw := range table {
			if old != nw {
				m.report.IDRenames = append(m.report.IDRenames, Rename{old, nw})
			}
		}
	}
	sort.Slice(m.report.IDRenames, func(a, b int) bool { return m.report.IDRenames[a].From < m.report.IDRenames[b].From })
	return nil
}

func (m *migration) newSpec(id string) string {
	if nw, ok := m.specNew[id]; ok {
		return nw
	}
	return strings.ToLower(id)
}

func (m *migration) newMarker(id string) string {
	if nw, ok := m.markerNew[id]; ok {
		return nw
	}
	return strings.ToLower(id)
}

// d~end(+mgids)

// d~start(+mgconv, :migrate.markdown_links, :migrate.spec_conversion)

// relLink returns the link destination from spec file from to spec file to,
// both 2.0 paths relative to the project root.
func relLink(from, to string) string {
	r, err := filepath.Rel(filepath.Dir(filepath.FromSlash(from)), filepath.FromSlash(to))
	if err != nil {
		return to
	}
	r = filepath.ToSlash(r)
	if !strings.HasPrefix(r, "../") {
		r = "./" + r
	}
	return r
}

// convertSpecs builds the Markdown text of every XML spec file. See
// migrate.spec_conversion.
func (m *migration) convertSpecs() error {
	m.specOut, m.specLines = map[string]string{}, map[string][]lineSpec{}
	for _, f := range m.graph {
		if !f.isXML {
			continue
		}
		out := m.fileNew[f.rel]
		mod := m.moduleNew[f.module]
		var b strings.Builder
		b.WriteString("# " + mod + "\n")
		if len(f.imports) > 0 {
			b.WriteString("\n## Imports\n\n")
			for _, imp := range f.imports {
				label := m.moduleNew[m.moduleOf(imp)]
				b.WriteString("- [" + label + "](" + relLink(out, m.fileNew[imp]) + ")\n")
			}
		}
		var lines []lineSpec
		for _, s := range f.specs {
			newID := m.newSpec(f.module + "." + s.id)
			text := refPattern.ReplaceAllStringFunc(s.inner, func(ref string) string {
				g := refPattern.FindStringSubmatch(ref)
				lead, label, trail := splitSpace(g[2])
				return lead + "[" + label + "](" + m.refDest(f, out, g[1]) + ")" + trail
			})
			b.WriteString("\n")
			lines = append(lines, lineSpec{line: strings.Count(b.String(), "\n") + 1, id: newID})
			b.WriteString("## " + localPart(newID) + "\n")
			if text = strings.TrimSpace(text); text != "" {
				b.WriteString("\n" + text + "\n")
			}
		}
		m.specOut[out] = b.String()
		m.specLines[out] = lines
		m.deleteSpec = append(m.deleteSpec, f.rel)
		m.report.SpecFiles = append(m.report.SpecFiles, Rename{f.rel, out})
	}
	return nil
}

func (m *migration) moduleOf(rel string) string {
	for _, f := range m.graph {
		if f.rel == rel {
			return f.module
		}
	}
	return ""
}

// splitSpace splits s into its leading whitespace, its trimmed text, and its
// trailing whitespace. Whitespace-only s is all leading. See
// migrate.spec_conversion.
func splitSpace(s string) (lead, text, trail string) {
	text = strings.TrimLeftFunc(s, unicode.IsSpace)
	lead = s[:len(s)-len(text)]
	trimmed := strings.TrimRightFunc(text, unicode.IsSpace)
	return lead, trimmed, text[len(trimmed):]
}

// refDest returns the 2.0 link destination for a 1.x ref target.
func (m *migration) refDest(f *specFile, out, target string) string {
	mod, _, _ := strings.Cut(target, ".")
	local := localPart(m.newSpec(target))
	if mod == f.module {
		return "#" + local
	}
	return relLink(out, m.fileNew[m.fileOfMod[mod]]) + "#" + local
}

func localPart(id string) string {
	_, local, _ := strings.Cut(id, ".")
	return local
}

// mdXMLLink matches a Markdown link destination or reference definition that
// names an XML spec file.
var mdXMLLink = regexp.MustCompile(`(\]\(\s*<?|(?m)^[ \t]{0,3}\[[^\]]+\]:[ \t]*<?)([^)\s>#]+\.(?i:drift\.xml))(#[^)\s>]*)?`)

// rewriteMarkdown points the links of existing Markdown spec files to the
// converted files. See migrate.markdown_links.
func (m *migration) rewriteMarkdown() error {
	for _, f := range m.graph {
		if f.isXML {
			continue
		}
		text := mdXMLLink.ReplaceAllStringFunc(f.raw, func(s string) string {
			g := mdXMLLink.FindStringSubmatch(s)
			target := joinRel(f.rel, g[2])
			dest := g[2][:len(g[2])-len(".drift.xml")] + ".drift.md"
			anchor := g[3]
			if anchor != "" {
				anchor = "#" + localPart(m.newSpec(m.moduleOf(target)+"."+anchor[1:]))
			}
			return g[1] + dest + anchor
		})
		m.specOut[f.rel] = text
		if text != f.raw {
			m.report.LinkFiles = append(m.report.LinkFiles, f.rel)
		}
	}
	return nil
}

// d~end(+mgconv)

// d~start(+mgmark, :migrate.marker_rewrite, :migrate.sigil_conflicts)

// rewriteMarkers changes the 1.x marker lines of every walked file. See
// migrate.marker_rewrite.
func (m *migration) rewriteMarkers() error {
	links := map[string][]string{}
	for _, e := range core.LinkEdges(m.state.Edges) {
		links[e.From] = append(links[e.From], m.newSpec(e.To))
	}
	m.codeOut = map[string]string{}
	for _, rel := range m.scan1.FilesWalked {
		data, err := os.ReadFile(filepath.Join(m.dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		lines := strings.Split(string(data), "\n")
		changed, inIgnore := false, false
		for i, line := range lines {
			if loc := oneXIgnore.FindStringSubmatchIndex(line); loc != nil {
				cmd := "ignoreStart()"
				if line[loc[2]:loc[3]] == "ignore-span-end" {
					cmd = "ignoreEnd()"
				}
				inIgnore = cmd == "ignoreStart()"
				lines[i] = line[:loc[0]] + sigil + cmd + line[loc[1]:]
				changed = true
				continue
			}
			if inIgnore {
				continue
			}
			loc := oneXMarker.FindStringSubmatchIndex(line)
			if loc == nil {
				continue
			}
			id := line[loc[2]:loc[3]]
			decl := sigil + "end(+" + m.newMarker(id) + ")"
			if line[loc[4]:loc[5]] == "range-start" {
				specs := append([]string(nil), links[id]...)
				sort.Strings(specs)
				decl = sigil + "start(+" + m.newMarker(id)
				for _, s := range specs {
					decl += ", :" + s
				}
				decl += ")"
			}
			lines[i] = line[:loc[0]] + decl + line[loc[1]:]
			changed = true
		}
		if changed {
			m.codeOut[rel] = strings.Join(lines, "\n")
			m.report.CodeFiles = append(m.report.CodeFiles, rel)
		}
	}
	return nil
}

// checkSigils parses every walked file as 2.0 declarations. See
// migrate.sigil_conflicts.
func (m *migration) checkSigils() error {
	m.decls = map[string]scanner.DeclaredMarker{}
	for _, rel := range m.scan1.FilesWalked {
		content, ok := m.codeOut[rel]
		if !ok {
			data, err := os.ReadFile(filepath.Join(m.dir, filepath.FromSlash(rel)))
			if err != nil {
				return err
			}
			content = string(data)
		}
		decls, err := scanner.ParseDeclarations(rel, []byte(content))
		if err != nil {
			m.probs = append(m.probs, err.Error()+" — add an ignore span or a drift.ignore entry.")
			continue
		}
		for _, d := range decls {
			m.decls[d.ID] = d
		}
	}
	return nil
}

// d~end(+mgmark)

// d~start(+mgver, :migrate.verify)

// verify stages the result outside the project and scans it in 2.0 mode.
// See migrate.verify.
func (m *migration) verify() error {
	stage, err := os.MkdirTemp("", "drift-migrate-")
	if err != nil {
		return err
	}
	m.stageDir = stage
	files := map[string]string{}
	for k, v := range m.specOut {
		files[k] = v
	}
	for k, v := range m.codeOut {
		files[k] = v
	}
	if data, err := os.ReadFile(filepath.Join(m.dir, "drift.ignore")); err == nil {
		files["drift.ignore"] = string(data)
	}
	for rel, content := range files {
		p := filepath.Join(stage, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			return err
		}
	}
	m.scan2, err = scanner.NewFileScanner(stage).Scan()
	if err != nil {
		m.probs = append(m.probs, m.explainScanError(strings.ReplaceAll(err.Error(), stage+string(filepath.Separator), "")))
		return nil
	}
	m.compareSpecs()
	m.compareEdges()
	return nil
}

var mdErrLoc = regexp.MustCompile(`([^\s:]+\.drift\.md):(\d+)`)

// explainScanError names the converted spec whose text made the 2.0 scan
// fail, when the error points into a converted file.
func (m *migration) explainScanError(msg string) string {
	if g := mdErrLoc.FindStringSubmatch(msg); g != nil {
		var line int
		fmt.Sscanf(g[2], "%d", &line)
		if id := specAtLine(m.specLines[filepath.ToSlash(g[1])], line); id != "" {
			return fmt.Sprintf("spec %s: its text changes meaning in Markdown (%s). Change the text, for example so that no line reads as a heading.", id, msg)
		}
	}
	return "the 2.0 scan of the result fails: " + msg
}

func specAtLine(lines []lineSpec, line int) string {
	id := ""
	for _, ls := range lines {
		if ls.line <= line {
			id = ls.id
		}
	}
	return id
}

// compareSpecs checks that each converted file has the same specs in the
// same order, and records the specs whose hash changed.
func (m *migration) compareSpecs() {
	got := map[string][]string{}
	for _, s := range m.scan2.Specs {
		got[s.Filepath] = append(got[s.Filepath], s.ID)
	}
	for _, f := range m.graph {
		path := m.fileNew[f.rel]
		var want []string
		for _, s := range m.scan1.Specs {
			if s.Filepath == f.rel {
				want = append(want, m.newSpec(s.ID))
			}
		}
		have := got[path]
		wantSet := map[string]bool{}
		for _, id := range want {
			wantSet[id] = true
		}
		j, last := 0, ""
		for _, h := range have {
			if !wantSet[h] {
				m.probs = append(m.probs, fmt.Sprintf("spec %s: its text reads as a new Markdown section `%s`. Change the text so that no line reads as a heading.", last, h))
				return
			}
			if h != want[j] {
				break
			}
			last = h
			j++
		}
		if j < len(want) {
			m.probs = append(m.probs, fmt.Sprintf("spec %s: the 2.0 scan does not find it in %s. Check the text before it.", want[j], path))
			return
		}
	}
}

// compareEdges checks that the 2.0 scan has the same refs and links as the
// 1.x project, with the renamed IDs.
func (m *migration) compareEdges() {
	want := map[core.Edge]bool{}
	for _, e := range m.scan1.Edges {
		want[core.Edge{From: m.newSpec(e.From), To: m.newSpec(e.To)}] = true
	}
	onDisk := map[string]bool{}
	for _, mk := range m.scan1.Markers {
		onDisk[mk.ID] = true
	}
	for _, e := range core.LinkEdges(m.state.Edges) {
		if onDisk[e.From] {
			want[core.Edge{From: m.newMarker(e.From), To: m.newSpec(e.To)}] = true
		}
	}
	have := map[core.Edge]bool{}
	for _, e := range m.scan2.Edges {
		have[e] = true
	}
	var diffs []string
	for e := range want {
		if !have[e] {
			diffs = append(diffs, fmt.Sprintf("%s: the 2.0 scan lost the edge to %s.", e.From, e.To))
		}
	}
	for e := range have {
		if !want[e] {
			diffs = append(diffs, fmt.Sprintf("%s: the 2.0 scan finds a new edge to %s. Check its text for a link.", e.From, e.To))
		}
	}
	sort.Strings(diffs)
	m.probs = append(m.probs, diffs...)
	markers := map[string]bool{}
	for _, mk := range m.scan2.Markers {
		markers[mk.ID] = true
	}
	for _, mk := range m.scan1.Markers {
		if !markers[m.newMarker(mk.ID)] {
			m.probs = append(m.probs, fmt.Sprintf("marker %s: the 2.0 scan does not find it.", mk.ID))
		}
	}
	if len(m.scan2.Markers) != len(m.scan1.Markers) {
		m.probs = append(m.probs, fmt.Sprintf("the 2.0 scan finds %d markers, the 1.x scan %d.", len(m.scan2.Markers), len(m.scan1.Markers)))
	}
}

// d~end(+mgver)

// d~start(+mgbase, :migrate.baseline_carry)

// carryBaseline builds the 2.0 state. See migrate.baseline_carry.
func (m *migration) carryBaseline() error {
	hash1 := map[string]string{}
	for _, s := range m.scan1.Specs {
		hash1[s.ID] = s.Hash
	}
	for _, mk := range m.scan1.Markers {
		hash1[mk.ID] = mk.Hash
	}
	specs2 := map[string]core.Spec{}
	for _, s := range m.scan2.Specs {
		specs2[s.ID] = s
	}
	markers2 := map[string]core.Marker{}
	for _, mk := range m.scan2.Markers {
		markers2[mk.ID] = mk
	}
	m.baselines = map[string]string{}
	open := func(id string) { m.report.OpenDrift = append(m.report.OpenDrift, id) }

	for _, s := range m.state.Specs {
		nid := m.newSpec(s.ID)
		ns := s
		ns.ID, ns.Module = nid, m.moduleNew[s.Module]
		if np, ok := m.fileNew[s.Filepath]; ok {
			ns.Filepath = np
		}
		cur, ok := specs2[nid]
		if h, scanned := hash1[s.ID]; scanned && h == s.Hash && ok {
			if cur.Hash != s.Hash {
				m.report.HashChanges = append(m.report.HashChanges, HashChange{nid, "the Markdown text differs from the XML text"})
			}
			content, err := scanner.ReadSpecContent(filepath.Join(m.stageDir, filepath.FromSlash(cur.Filepath)), nid)
			if err != nil {
				return err
			}
			ns.Hash, ns.Filepath = cur.Hash, cur.Filepath
			m.baselines[cur.Hash] = content
		} else {
			open(nid)
		}
		m.newState.Specs = append(m.newState.Specs, ns)
	}
	for _, mk := range m.state.Markers {
		nid := m.newMarker(mk.ID)
		nm := mk
		nm.ID = nid
		cur, ok := markers2[nid]
		if ok {
			nm.Filepath, nm.LineNumber, nm.EndLineNumber = cur.Filepath, cur.LineNumber, cur.EndLineNumber
		}
		if h, scanned := hash1[mk.ID]; scanned && h == mk.Hash && ok {
			if cur.Hash != mk.Hash {
				m.report.HashChanges = append(m.report.HashChanges, HashChange{nid, "a 1.x ignore line in the region is now a Drift line, and Drift lines are blanked in the hash"})
			}
			nm.Hash = cur.Hash
			m.baselines[cur.Hash] = m.decls[nid].Content
		} else {
			open(nid)
		}
		m.newState.Markers = append(m.newState.Markers, nm)
	}
	seen := map[core.Edge]bool{}
	for _, e := range m.state.Edges {
		ne := core.Edge{From: m.newMarker(e.From), To: m.newSpec(e.To)}
		if strings.Contains(e.From, ".") {
			ne.From = m.newSpec(e.From)
		}
		if !seen[ne] {
			seen[ne] = true
			m.newState.Edges = append(m.newState.Edges, ne)
		}
	}
	sort.Strings(m.report.OpenDrift)
	return nil
}

// d~end(+mgbase)

// d~start(+mgwrite, :migrate.drift_folder, :migrate.plan_then_write)

// write applies the planned changes to the project.
func (m *migration) write() error {
	var paths []string
	for p := range m.specOut {
		paths = append(paths, p)
	}
	for p := range m.codeOut {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		content, ok := m.specOut[p]
		if !ok {
			content = m.codeOut[p]
		}
		if err := writeAtomic(filepath.Join(m.dir, filepath.FromSlash(p)), content); err != nil {
			return err
		}
	}
	if err := writeAtomic(filepath.Join(m.dir, "drift.jsonc"), m.jsonc); err != nil {
		return err
	}
	if err := statestore.NewFileStateStore(m.dir).Save(m.sess, m.newState); err != nil {
		return err
	}
	store := statestore.NewBaselineStore()
	var hashes []string
	for h := range m.baselines {
		hashes = append(hashes, h)
	}
	sort.Strings(hashes)
	for _, h := range hashes {
		if err := store.Write(m.sess, h, m.baselines[h]); err != nil {
			return err
		}
	}
	for _, p := range m.deleteSpec {
		if err := os.Remove(filepath.Join(m.dir, filepath.FromSlash(p))); err != nil {
			return err
		}
	}
	if m.gitignore != "" {
		if err := m.sess.Write(".gitignore", []byte(m.gitignore)); err != nil {
			return err
		}
	}
	for _, name := range m.driftGone {
		if err := m.sess.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

// writeAtomic writes path through a temp file and a rename. An existing
// file keeps its mode.
func writeAtomic(path, content string) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp := path + ".drift-migrate.tmp"
	if err := os.WriteFile(tmp, []byte(content), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// d~end(+mgwrite)
