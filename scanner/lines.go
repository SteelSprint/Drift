package scanner

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file never writes the sigil as one literal, so a 2.0 scan of this
// file finds no declarations in its strings and comments.

// d~start(+lerr, :lines.errors)

// ErrDeclaration is wrapped by every error from ParseDeclarations.
var ErrDeclaration = errors.New("drift declaration")

type declError struct{ msg string }

func (e *declError) Error() string { return e.msg }
func (e *declError) Unwrap() error { return ErrDeclaration }

func declErr(path string, line int, format string, args ...any) error {
	return &declError{msg: fmt.Sprintf("%s:%d: ", path, line) + fmt.Sprintf(format, args...)}
}

// d~end(+lerr)

// d~start(+lsig, :lines.sigil)

// sigil starts every Drift declaration.
const sigil = "d" + "~"

// findSigil returns the byte offset of the first sigil in s at or after
// from, or -1. A letter, digit, or underscore before the sigil means no match.
func findSigil(s string, from int) int {
	for i := from; i < len(s); {
		j := strings.Index(s[i:], sigil)
		if j < 0 {
			return -1
		}
		j += i
		if j == 0 {
			return j
		}
		r, _ := utf8.DecodeLastRuneInString(s[:j])
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
			return j
		}
		i = j + 1
	}
	return -1
}

// d~end(+lsig)

// d~start(+ltypes, :lines.locations)

// DeclaredMarker is one marker region read by ParseDeclarations.
type DeclaredMarker struct {
	ID              string
	Specs           []string // linked specs as "module.spec", in declaration order
	StartLine       int      // line of the sigil that opens the start declaration
	RegionStartLine int      // first line of the region
	EndLine         int      // line of the sigil that opens the end declaration
	Hash            string
	Content         string // the hashed region text
}

type declParam struct {
	text string
	line int // line of the first character, or of the nearest comma when empty
}

type declaration struct {
	command   string
	line      int // line of the opening sigil
	closeLine int // line of ")"
	marker    string
	specs     []string
}

type lineParser struct {
	path  string
	lines []string    // raw lines, "\r" kept
	cut   map[int]int // Drift line index -> sigil offset
}

// d~end(+ltypes)

// d~start(+lmain, :lines.ignore_spans, :lines.line_endings)

// ParseDeclarations reads the Drift 2.0 declarations in one code file and
// returns its marker regions, sorted by StartLine. See scanner/lines.drift.md.
func ParseDeclarations(path string, data []byte) ([]DeclaredMarker, error) {
	_, out, err := parseLines(path, data)
	return out, err
}

// parseLines is ParseDeclarations, and it also returns the parser, which
// knows the Drift lines of the file.
func parseLines(path string, data []byte) (*lineParser, []DeclaredMarker, error) {
	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	p := &lineParser{path: path, lines: lines, cut: map[int]int{}}

	var decls []declaration
	ignoreOpen := 0 // line of the open ignoreStart, 0 when no span is open
	for i := 0; i < len(lines); i++ {
		line := strings.TrimSuffix(lines[i], "\r")
		at := findSigil(line, 0)
		if at < 0 {
			continue
		}
		if ignoreOpen != 0 {
			switch commandWord(line[at+len(sigil):]) {
			case "ignoreEnd":
			case "ignoreStart":
				return nil, nil, declErr(path, i+1, "`ignoreStart()` inside an ignore span; the span opens at line %d", ignoreOpen)
			default:
				continue
			}
		}
		d, last, err := p.readDeclaration(i, at)
		if err != nil {
			return nil, nil, err
		}
		i = last
		switch d.command {
		case "ignoreStart":
			ignoreOpen = d.line
		case "ignoreEnd":
			if ignoreOpen == 0 {
				return nil, nil, declErr(path, d.line, "`ignoreEnd()` has no open ignore span")
			}
			ignoreOpen = 0
		default:
			decls = append(decls, d)
		}
	}
	if ignoreOpen != 0 {
		return nil, nil, declErr(path, ignoreOpen, "`ignoreStart()` has no `ignoreEnd()` before the end of the file")
	}
	out, err := p.pair(decls)
	return p, out, err
}

// d~end(+lmain)

// d~start(+lread, :lines.after_close, :lines.multiline, :lines.shape)

// commandWord returns the command word after a sigil.
func commandWord(rest string) string {
	rest = strings.TrimLeft(rest, " \t")
	n := 0
	for n < len(rest) {
		c := rest[n]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			break
		}
		n++
	}
	return rest[:n]
}

// readDeclaration reads the declaration whose sigil is at offset at on line
// index i. It returns the declaration and the index of its last line.
func (p *lineParser) readDeclaration(i, at int) (declaration, int, error) {
	line := strings.TrimSuffix(p.lines[i], "\r")
	p.cut[i] = at
	rest := strings.TrimLeft(line[at+len(sigil):], " \t")
	word := commandWord(rest)
	d := declaration{command: word, line: i + 1}
	if word == "" {
		return d, i, declErr(p.path, i+1, "`%s` must be followed by a command, for example `%sstart(+marker)`", sigil, sigil)
	}
	if !isCommand(word) {
		return d, i, declErr(p.path, i+1, "%s", unknownCommand(word))
	}
	after := strings.TrimLeft(rest[len(word):], " \t")
	if !strings.HasPrefix(after, "(") {
		return d, i, declErr(p.path, i+1, "`%s%s` needs parentheses: `%s%s(...)`", sigil, word, sigil, word)
	}
	body := after[1:]

	var params []declParam
	var cur strings.Builder
	curLine, sepLine := 0, 0 // line of the token's first character; line of the comma before it
	flush := func(endLine int) {
		pl := curLine
		if pl == 0 {
			pl = sepLine
			if pl == 0 {
				pl = endLine
			}
		}
		params = append(params, declParam{text: cur.String(), line: pl})
		cur.Reset()
		curLine = 0
	}
	li := i
	for {
		closeAt := strings.IndexByte(body, ')')
		chunk := body
		if closeAt >= 0 {
			chunk = body[:closeAt]
		}
		for k := 0; k < len(chunk); k++ {
			c := chunk[k]
			if c == ',' {
				flush(li + 1)
				sepLine = li + 1
				continue
			}
			if curLine == 0 && c != ' ' && c != '\t' {
				curLine = li + 1
			}
			cur.WriteByte(c)
		}
		if closeAt >= 0 {
			flush(li + 1)
			if findSigil(body[closeAt+1:], 0) >= 0 {
				return d, li, declErr(p.path, li+1, "one declaration per line: the text after `)` must not contain `%s`", sigil)
			}
			d.closeLine = li + 1
			break
		}
		// A line break inside a declaration is whitespace.
		cur.WriteByte(' ')
		li++
		if li >= len(p.lines) {
			return d, li - 1, declErr(p.path, d.line, "`%s%s(` has no `)` before the end of the file", sigil, word)
		}
		next := strings.TrimSuffix(p.lines[li], "\r")
		nat := findSigil(next, 0)
		if nat < 0 {
			return d, li, declErr(p.path, li+1, "`%s%s(` from line %d has no `)`. Continue the declaration on the next line with `%s`.", sigil, word, d.line, sigil)
		}
		p.cut[li] = nat
		body = next[nat+len(sigil):]
	}
	if err := p.checkParams(&d, params); err != nil {
		return d, li, err
	}
	return d, li, nil
}

// d~end(+lread)

// d~start(+lcmd, :lines.commands)

var declCommands = []string{"start", "end", "ignoreStart", "ignoreEnd"}

func isCommand(w string) bool {
	for _, c := range declCommands {
		if c == w {
			return true
		}
	}
	return false
}

// unknownCommand builds the message for an unknown command word, with a
// "Did you mean" hint for a case-insensitive match or a match within two edits.
func unknownCommand(word string) string {
	best := ""
	for _, c := range declCommands {
		if strings.EqualFold(c, word) {
			best = c
			break
		}
	}
	if best == "" {
		bestDist := 3
		for _, c := range declCommands {
			if d := editDistance(word, c); d < bestDist {
				best, bestDist = c, d
			}
		}
	}
	if best != "" {
		return fmt.Sprintf("`%s%s`: unknown command. Did you mean `%s`?", sigil, word, best)
	}
	return fmt.Sprintf("`%s%s`: unknown command. The commands are `start`, `end`, `ignoreStart`, and `ignoreEnd`.", sigil, word)
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// d~end(+lcmd)

// d~start(+lparam, :lines.counts, :lines.id_rule, :lines.parameters)

var declIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// checkID returns an error message for an ID that breaks the ID rule, or "".
func checkID(token, id, kind string) string {
	if declIDPattern.MatchString(id) {
		return ""
	}
	lower := strings.ToLower(id)
	if lower != id && declIDPattern.MatchString(lower) {
		return fmt.Sprintf("`%s`: %s IDs are lowercase. Use `%s`.", token, kind, strings.ToLower(token))
	}
	return fmt.Sprintf("`%s`: invalid %s ID. IDs match `^[a-z0-9][a-z0-9_-]*$`.", token, kind)
}

// checkParams validates the parameters of d and fills its marker and specs.
func (p *lineParser) checkParams(d *declaration, params []declParam) error {
	if len(params) == 1 && strings.Trim(params[0].text, " \t") == "" {
		params = nil // empty parentheses
	}
	var markers []string
	seen := map[string]bool{}
	for n, prm := range params {
		t := strings.Trim(prm.text, " \t")
		if t == "" {
			if n == 0 {
				return declErr(p.path, prm.line, "missing parameter before `,`")
			}
			return declErr(p.path, prm.line, "missing parameter after `,`")
		}
		if strings.ContainsAny(t, " \t") {
			return declErr(p.path, prm.line, "`%s`: separate parameters with commas", t)
		}
		switch t[0] {
		case '+':
			if msg := checkID(t, t[1:], "marker"); msg != "" {
				return declErr(p.path, prm.line, "%s", msg)
			}
			markers = append(markers, t[1:])
		case ':':
			parts := strings.Split(t[1:], ".")
			if len(parts) == 1 {
				return declErr(p.path, prm.line, "A link must name a spec: `%s.<spec>`.", t)
			}
			if len(parts) > 2 {
				return declErr(p.path, prm.line, "`%s`: a link has one dot, as in `:module.spec`", t)
			}
			if msg := checkID(t, parts[0], "module"); msg != "" {
				return declErr(p.path, prm.line, "%s", msg)
			}
			if msg := checkID(t, parts[1], "spec"); msg != "" {
				return declErr(p.path, prm.line, "%s", msg)
			}
			if d.command == "end" {
				return declErr(p.path, prm.line, "`end` takes no spec links: `%send(+marker)`", sigil)
			}
			if seen[t] {
				return declErr(p.path, prm.line, "`%s`: the same spec appears twice in one declaration", t)
			}
			seen[t] = true
			d.specs = append(d.specs, t[1:])
		default:
			return declErr(p.path, prm.line, "`%s`: a parameter starts with `+` (a marker) or `:` (a spec link)", t)
		}
	}
	switch d.command {
	case "start", "end":
		if len(markers) != 1 {
			return declErr(p.path, d.line, "`%s` takes one marker, for example `%s%s(+marker)`", d.command, sigil, d.command)
		}
		d.marker = markers[0]
	default:
		if len(params) > 0 {
			return declErr(p.path, d.line, "`%s` takes no parameters: `%s%s()`", d.command, sigil, d.command)
		}
	}
	return nil
}

// d~end(+lparam)

// d~start(+lpair, :lines.locations, :lines.pairing)

// pair matches start and end declarations and builds the marker regions.
func (p *lineParser) pair(decls []declaration) ([]DeclaredMarker, error) {
	starts := map[string]declaration{}
	ends := map[string]declaration{}
	for _, d := range decls {
		m := starts
		if d.command == "end" {
			m = ends
		}
		if first, ok := m[d.marker]; ok {
			return nil, declErr(p.path, d.line, "`+%s`: a second %s declaration; the first is at line %d", d.marker, d.command, first.line)
		}
		m[d.marker] = d
	}
	for _, d := range decls {
		if d.command == "start" {
			if _, ok := ends[d.marker]; !ok {
				return nil, declErr(p.path, d.line, "`+%s`: the start declaration has no end declaration in this file", d.marker)
			}
			continue
		}
		s, ok := starts[d.marker]
		if !ok {
			return nil, declErr(p.path, d.line, "`+%s`: the end declaration has no start declaration in this file", d.marker)
		}
		if s.line > d.line {
			return nil, declErr(p.path, d.line, "`+%s`: the end declaration comes before the start declaration at line %d", d.marker, s.line)
		}
	}

	var out []DeclaredMarker
	for id, s := range starts {
		e := ends[id]
		content := p.regionContent(s.closeLine, e.line-1)
		out = append(out, DeclaredMarker{
			ID:              id,
			Specs:           s.specs,
			StartLine:       s.line,
			RegionStartLine: s.closeLine + 1,
			EndLine:         e.line,
			Hash:            sha1Hex(content),
			Content:         content,
		})
	}
	sort.Slice(out, func(a, b int) bool { return out[a].StartLine < out[b].StartLine })
	return out, nil
}

// d~end(+lpair)

// d~start(+lhash, :lines.hash_rule)

// regionContent returns the hashed text of the lines with index
// from <= j < to. On a Drift line, only the text before the sigil is kept.
func (p *lineParser) regionContent(from, to int) string {
	var b strings.Builder
	for j := from; j < to; j++ {
		line := p.lines[j]
		if at, ok := p.cut[j]; ok {
			line = line[:at]
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// d~end(+lhash)
