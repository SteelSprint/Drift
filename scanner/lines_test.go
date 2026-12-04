// Unit tests for ParseDeclarations, the Drift 2.0 declaration parser
// (scanner/lines.drift.md). The parser is a pure function over bytes, so
// these tests need no files, except the 1.x hash comparison, which calls
// the 1.x parser on a temp file. Scanner integration is step 4 of PLAN.md
// and is not covered here.
package scanner

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) []DeclaredMarker {
	t.Helper()
	got, err := ParseDeclarations("f.go", []byte(src))
	if err != nil {
		t.Fatalf("unexpected error: %v\nsource:\n%s", err, src)
	}
	return got
}

func mustFail(t *testing.T, src string, wantLine string, wantParts ...string) {
	t.Helper()
	_, err := ParseDeclarations("f.go", []byte(src))
	if err == nil {
		t.Fatalf("expected an error\nsource:\n%s", src)
	}
	if !errors.Is(err, ErrDeclaration) {
		t.Fatalf("error does not wrap ErrDeclaration: %v", err)
	}
	msg := err.Error()
	if !strings.HasPrefix(msg, "f.go:"+wantLine+":") {
		t.Fatalf("error %q does not start with f.go:%s:", msg, wantLine)
	}
	for _, p := range wantParts {
		if !strings.Contains(msg, p) {
			t.Fatalf("error %q does not contain %q", msg, p)
		}
	}
}

func one(t *testing.T, src string) DeclaredMarker {
	t.Helper()
	got := mustParse(t, src)
	if len(got) != 1 {
		t.Fatalf("expected 1 marker, got %d: %+v", len(got), got)
	}
	return got[0]
}

// TestParseDeclarations_SingleLine pins the basic start/end pair: the ID,
// the links in order, the three locations, and the region hash.
func TestParseDeclarations_SingleLine(t *testing.T) {
	src := "package x\n// d~start(+cval, :core.validate, :core.reach)\nfunc a() {}\n// d~end(+cval)\n"
	m := one(t, src)
	want := DeclaredMarker{
		ID:              "cval",
		Specs:           []string{"core.validate", "core.reach"},
		StartLine:       2,
		RegionStartLine: 3,
		EndLine:         4,
		Hash:            sha1Hex("func a() {}\n"),
		Content:         "func a() {}\n",
	}
	if !reflect.DeepEqual(m, want) {
		t.Fatalf("got %+v\nwant %+v", m, want)
	}
}

// TestParseDeclarations_NoDeclarations pins that a file with no sigil gives
// no markers and no error, the common case for most code files.
func TestParseDeclarations_NoDeclarations(t *testing.T) {
	if got := mustParse(t, "package x\nfunc a() {}\n"); len(got) != 0 {
		t.Fatalf("expected no markers, got %+v", got)
	}
	if got := mustParse(t, ""); len(got) != 0 {
		t.Fatalf("expected no markers, got %+v", got)
	}
}

// TestParseDeclarations_EqualLayouts pins rule 8 of DESIGN.md 4.10: every
// layout of one declaration gives the same links and the same hash.
func TestParseDeclarations_EqualLayouts(t *testing.T) {
	body := "func a() {}\n// d~end(+cval)\n"
	layouts := []string{
		"// d~start(+cval, :core.validate, :core.reach)\n",
		"// d~start(+cval,\n// d~  :core.validate, :core.reach)\n",
		"// d~ start(\n// d~   +cval,\n// d~   :core.validate,\n// d~   :core.reach\n// d~ )\n",
		"//\td~\tstart\t(\t+cval\t,:core.validate,:core.reach\t)\n",
		"// d~start(:core.validate, +cval, :core.reach)\n",
	}
	var first DeclaredMarker
	for i, l := range layouts {
		m := one(t, l+body)
		if !reflect.DeepEqual(m.Specs, []string{"core.validate", "core.reach"}) {
			t.Fatalf("layout %d: specs %v", i, m.Specs)
		}
		if i == 0 {
			first = m
			continue
		}
		if m.Hash != first.Hash || m.ID != first.ID {
			t.Fatalf("layout %d differs: %+v vs %+v", i, m, first)
		}
	}
}

// TestParseDeclarations_MultilineLocations pins that the region starts after
// the line with ")", and that StartLine is the first line of the declaration.
func TestParseDeclarations_MultilineLocations(t *testing.T) {
	src := "// d~start(\n// d~ +cval,\n// d~ :core.validate\n// d~ )\nx\n// d~end(\n// d~ +cval)\n"
	m := one(t, src)
	if m.StartLine != 1 || m.RegionStartLine != 5 || m.EndLine != 6 {
		t.Fatalf("locations: %+v", m)
	}
	if m.Hash != sha1Hex("x\n") {
		t.Fatalf("hash covers more than the region")
	}
}

// TestParseDeclarations_CommentStyles pins that every comment style in the
// DESIGN.md 4.5 extension table works with the one-line form, because the
// text after ")" is ignored.
func TestParseDeclarations_CommentStyles(t *testing.T) {
	styles := [][2]string{
		{"// ", ""}, {"/* ", " */"}, {"# ", ""}, {"-- ", ""},
		{"<!-- ", " -->"}, {"@* ", " *@"}, {"{/* ", " */}"},
		{"{{/* ", " */}}"}, {"{{!-- ", " --}}"}, {"{# ", " #}"},
		{"<%# ", " %>"}, {"{{-- ", " --}}"}, {"//- ", ""},
		{"{% comment %} ", " {% endcomment %}"},
		{"(* ", " *)"}, // not in the table: any style works by hand
	}
	for _, s := range styles {
		src := s[0] + "d~start(+cval, :core.validate)" + s[1] + "\nbody\n" + s[0] + "d~end(+cval)" + s[1] + "\n"
		m := one(t, src)
		if m.ID != "cval" || len(m.Specs) != 1 || m.Hash != sha1Hex("body\n") {
			t.Fatalf("style %q: %+v", s[0], m)
		}
	}
}

// TestParseDeclarations_BlockCommentMultiline pins the multi-line form inside
// one block comment, which is how mark writes it for block-comment styles.
func TestParseDeclarations_BlockCommentMultiline(t *testing.T) {
	src := "<!--\nd~start(\nd~  +cval,\nd~  :core.validate\nd~)\n-->\n<p>hi</p>\n<!-- d~end(+cval) -->\n"
	m := one(t, src)
	if m.RegionStartLine != 6 || m.Hash != sha1Hex("-->\n<p>hi</p>\n") {
		t.Fatalf("got %+v", m)
	}
}

// TestParseDeclarations_WordBoundary pins the sigil rule: a letter, digit, or
// underscore before "d" means no sigil, any other character is fine.
func TestParseDeclarations_WordBoundary(t *testing.T) {
	for _, src := range []string{
		"ID~start(+a)\n", "AND~end(+a)\n", "x_d~start(+a)\n", "9d~start(+a)\n",
		"D~start(+a)\n", "éd~start(+a)\n",
	} {
		if got := mustParse(t, src); len(got) != 0 {
			t.Fatalf("%q: expected no markers, got %+v", src, got)
		}
	}
	m := one(t, "//d~start(+a, :m.s)\nx\n//d~end(+a)\n")
	if m.ID != "a" {
		t.Fatalf("//d~ should match: %+v", m)
	}
	m = one(t, "d~start(+a, :m.s)\nx\nd~end(+a)\n")
	if m.ID != "a" {
		t.Fatalf("sigil at line start should match: %+v", m)
	}
}

// TestParseDeclarations_CRLF pins that CRLF files parse like LF files, and
// that non-Drift region lines keep their \r in the hash, as in 1.x.
func TestParseDeclarations_CRLF(t *testing.T) {
	src := "// d~start(\r\n// d~ +cval, :core.validate\r\n// d~ )\r\nfunc a() {}\r\n// d~end(+cval)\r\n"
	m := one(t, src)
	if m.ID != "cval" || m.RegionStartLine != 4 {
		t.Fatalf("got %+v", m)
	}
	if m.Hash != sha1Hex("func a() {}\r\n") {
		t.Fatalf("CRLF hash does not keep \\r")
	}
}

// TestParseDeclarations_HashRule pins rule 10: inside a region, a Drift line
// keeps only the text before the sigil, and every line stays a line.
func TestParseDeclarations_HashRule(t *testing.T) {
	src := "// d~start(+outer, :m.a)\n" +
		"a := 1 // d~start(+inner, :m.b)\n" +
		"b := 2\n" +
		"\t// d~end(+inner)\n" +
		"// d~end(+outer)\n"
	got := mustParse(t, src)
	var outer DeclaredMarker
	for _, m := range got {
		if m.ID == "outer" {
			outer = m
		}
	}
	want := sha1Hex("a := 1 // \nb := 2\n\t// \n")
	if outer.Hash != want {
		t.Fatalf("outer hash %s, want %s", outer.Hash, want)
	}
}

// TestParseDeclarations_NestedLinkChanges pins rule 11: changing links on an
// existing nested line keeps the outer hash, and adding a line changes it.
func TestParseDeclarations_NestedLinkChanges(t *testing.T) {
	outerHash := func(nested string) string {
		src := "// d~start(+outer, :m.a)\n" + nested + "x\n// d~end(+inner)\n// d~end(+outer)\n"
		for _, m := range mustParse(t, src) {
			if m.ID == "outer" {
				return m.Hash
			}
		}
		t.Fatal("no outer marker")
		return ""
	}
	base := outerHash("// d~start(+inner, :m.b)\n")
	if h := outerHash("// d~start(+inner, :m.b, :m.c)\n"); h != base {
		t.Fatalf("a link on the same line changed the outer hash")
	}
	if h := outerHash("// d~start(+inner,\n// d~ :m.b)\n"); h == base {
		t.Fatalf("a new declaration line did not change the outer hash")
	}
}

// TestParseDeclarations_MatchesOneXHash pins that a one-line 2.0 layout hashes
// like the 1.x layout, nested markers included. The migration relies on it.
func TestParseDeclarations_MatchesOneXHash(t *testing.T) {
	v1 := "// D! id=outer range-start\nfunc a() {\n\t// D! id=inner range-start\n\tb()\n\t// D! id=inner range-end\n}\n// D! id=outer range-end\n"
	v2 := "// d~start(+outer, :m.a, :m.b, :m.c)\nfunc a() {\n\t// d~start(+inner, :m.d)\n\tb()\n\t// d~end(+inner)\n}\n// d~end(+outer)\n"
	path := filepath.Join(t.TempDir(), "f.go")
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := parseMarkerFile(path, "f.go")
	if err != nil {
		t.Fatal(err)
	}
	oldHash := map[string]string{}
	for _, m := range old {
		oldHash[m.ID] = m.Hash
	}
	for _, m := range mustParse(t, v2) {
		if oldHash[m.ID] != m.Hash {
			t.Fatalf("marker %s: 2.0 hash %s, 1.x hash %s", m.ID, m.Hash, oldHash[m.ID])
		}
	}
}

// TestParseDeclarations_IgnoreSpans pins that the sigil is not read inside a
// span, that span lines hash as they are, and that the span's own
// declarations are blanked like every Drift line.
func TestParseDeclarations_IgnoreSpans(t *testing.T) {
	src := "// d~start(+a, :m.s)\n" +
		"// d~ignoreStart()\n" +
		"// d~bogus +x, ,\n" +
		"// d~end(+a)\n" +
		"// d~ignoreEnd()\n" +
		"// d~end(+a)\n"
	m := one(t, src)
	want := sha1Hex("// \n// d~bogus +x, ,\n// d~end(+a)\n// \n")
	if m.Hash != want || m.EndLine != 6 {
		t.Fatalf("got %+v", m)
	}
	// a multi-line ignoreEnd is a declaration like any other
	one(t, "// d~ignoreStart()\n// d~ignoreEnd(\n// d~ )\n// d~start(+a)\n// d~end(+a)\n")
}

// TestParseDeclarations_NestingAndOverlap pins that regions of different
// markers may nest or overlap, as in 1.x.
func TestParseDeclarations_NestingAndOverlap(t *testing.T) {
	src := "// d~start(+a)\n// d~start(+b)\nx\n// d~end(+a)\n// d~end(+b)\n"
	got := mustParse(t, src)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("got %+v", got)
	}
}

// TestParseDeclarations_EmptyRegion pins that a start directly followed by
// its end hashes the empty string, as in 1.x.
func TestParseDeclarations_EmptyRegion(t *testing.T) {
	m := one(t, "// d~start(+a)\n// d~end(+a)\n")
	if m.Hash != sha1Hex("") || m.RegionStartLine != 2 {
		t.Fatalf("got %+v", m)
	}
}

// TestParseDeclarations_Errors walks every error path, and checks the line
// number and the key words of each message.
func TestParseDeclarations_Errors(t *testing.T) {
	cases := []struct {
		name, src, line string
		parts           []string
	}{
		{"no command", "// d~ (+a)\n", "1", []string{"command"}},
		{"no command at end", "// d~\n", "1", []string{"command"}},
		{"unknown close", "// d~strat(+a)\n", "1", []string{"unknown command", "Did you mean `start`?"}},
		{"unknown case", "// d~ignorestart()\n", "1", []string{"Did you mean `ignoreStart`?"}},
		{"unknown far", "// d~banana()\n", "1", []string{"unknown command", "start", "end", "ignoreStart", "ignoreEnd"}},
		{"no parens", "// d~start +cval\n", "1", []string{"(", "d~start(...)"}},
		{"no parens at end", "// d~end\n", "1", []string{"d~end(...)"}},
		{"unclosed next line plain", "// d~start(+a,\nfunc x() {}\n", "2", []string{"no `)`", "d~"}},
		{"unclosed blank", "// d~start(+a,\n\n", "2", []string{"no `)`"}},
		{"unclosed eof", "// d~start(+a,\n", "1", []string{"no `)`"}},
		{"trailing comma", "// d~start(+a, :m.s,)\n// d~end(+a)\n", "1", []string{"missing parameter"}},
		{"double comma", "// d~start(+a,, :m.s)\n// d~end(+a)\n", "1", []string{"missing parameter"}},
		{"leading comma", "// d~start(, +a)\n// d~end(+a)\n", "1", []string{"missing parameter"}},
		{"trailing comma multiline", "// d~start(\n// d~ +a,\n// d~ )\n// d~end(+a)\n", "2", []string{"missing parameter"}},
		{"missing comma", "// d~start(+a :m.s)\n// d~end(+a)\n", "1", []string{"`+a :m.s`", "commas"}},
		{"split token", "// d~start(+a, :m.\n// d~ s)\n// d~end(+a)\n", "1", []string{"commas"}},
		{"no sigil param", "// d~start(+a, core.s)\n// d~end(+a)\n", "1", []string{"`core.s`", "+", ":"}},
		{"module only", "// d~start(+a, :core)\n// d~end(+a)\n", "1", []string{"A link must name a spec: `:core.<spec>`"}},
		{"two dots", "// d~start(+a, :core.s.t)\n// d~end(+a)\n", "1", []string{"`:core.s.t`"}},
		{"empty spec part", "// d~start(+a, :core.)\n// d~end(+a)\n", "1", []string{"`:core.`"}},
		{"upper marker", "// d~start(+cVal)\n// d~end(+cVal)\n", "1", []string{"`+cVal`", "lowercase", "`+cval`"}},
		{"upper spec", "// d~start(+a, :Core.s)\n// d~end(+a)\n", "1", []string{"`:Core.s`", "lowercase", "`:core.s`"}},
		{"bad marker", "// d~start(+a!)\n// d~end(+a!)\n", "1", []string{"`+a!`", "[a-z0-9]"}},
		{"bad first char", "// d~start(+_a)\n// d~end(+_a)\n", "1", []string{"`+_a`"}},
		{"empty marker", "// d~start(+)\n", "1", []string{"`+`"}},
		{"start no marker", "// d~start(:m.s)\n", "1", []string{"start", "one marker"}},
		{"start two markers", "// d~start(+a, +b)\n", "1", []string{"start", "one marker"}},
		{"end with spec", "// d~start(+a)\n// d~end(+a, :m.s)\n", "2", []string{"end", "no spec"}},
		{"end no marker", "// d~end()\n", "1", []string{"end", "one marker"}},
		{"ignore with params", "// d~ignoreStart(+a)\n", "1", []string{"ignoreStart", "no parameters"}},
		{"duplicate spec", "// d~start(+a, :m.s, :m.s)\n// d~end(+a)\n", "1", []string{"`:m.s`", "twice"}},
		{"duplicate spec multiline", "// d~start(+a, :m.s,\n// d~ :m.s)\n// d~end(+a)\n", "2", []string{"`:m.s`", "twice"}},
		{"second sigil", "// d~start(+a) d~end(+a)\n", "1", []string{"one declaration per line"}},
		{"duplicate start", "// d~start(+a)\n// d~start(+a)\n// d~end(+a)\n", "2", []string{"`+a`", "line 1"}},
		{"duplicate end", "// d~start(+a)\n// d~end(+a)\n// d~end(+a)\n", "3", []string{"`+a`", "line 2"}},
		{"start no end", "x\n// d~start(+a)\n", "2", []string{"`+a`", "no end"}},
		{"end no start", "x\n// d~end(+a)\n", "2", []string{"`+a`", "no start"}},
		{"end before start", "// d~end(+a)\n// d~start(+a)\n", "1", []string{"`+a`", "before"}},
		{"nested ignore", "// d~ignoreStart()\n// d~ignoreStart()\n// d~ignoreEnd()\n", "2", []string{"ignoreStart", "line 1"}},
		{"ignore end alone", "// d~ignoreEnd()\n", "1", []string{"ignoreEnd", "no open"}},
		{"ignore unclosed", "x\n// d~ignoreStart()\n", "2", []string{"ignoreStart", "end of the file"}},
		{"error on continuation", "// d~start(\n// d~ +a,\n// d~ :Bad.s\n// d~ )\n", "3", []string{"`:Bad.s`"}},
		{"crlf line numbers", "x\r\n// d~start(+a, :core)\r\n", "2", []string{"`:core.<spec>`"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			mustFail(t, c.src, c.line, c.parts...)
		})
	}
}
