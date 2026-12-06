package commands

import (
	"strings"
	"testing"

	"drift/ref"
)

// Unit tests for the argument model in args.go (cli.argument_validation).
// These pin the parser's boundaries; the CLI tests cover the user-facing
// behavior.

func TestTuple_RequiredAndOptional(t *testing.T) {
	required := InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash}}}}
	if _, err := required.Parse(nil); err == nil {
		t.Error("a required slot must reject no argument")
	}
	p, err := required.Parse([]string{"a1b2c3d4"})
	if err != nil {
		t.Fatalf("required hash: %v", err)
	}
	if p.Len() != 1 || p.Kind(0) != KindHash {
		t.Errorf("got len=%d kind=%v", p.Len(), p.Kind(0))
	}

	optional := InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash, Optional: true}}}}
	if p, err := optional.Parse(nil); err != nil || p.Len() != 0 {
		t.Errorf("an optional slot must accept none: len=%d err=%v", p.Len(), err)
	}
	if _, err := optional.Parse([]string{"a1b2c3d4", "b2c3d4e5"}); err == nil {
		t.Error("a single optional slot must reject two arguments")
	}
}

func TestTuple_Variadic(t *testing.T) {
	// mark: a fixed range, a fixed marker, then any number of specs.
	spec := InputSpec{Args: Tuple{Slots: []Slot{
		{Kind: KindFileRange},
		{Kind: KindMarker},
		{Kind: KindSpec, Variadic: true, Optional: true},
	}}}
	p, err := spec.Parse([]string{"x.go:1-2", "+m"})
	if err != nil {
		t.Fatalf("no specs: %v", err)
	}
	if p.Len() != 2 {
		t.Errorf("no specs: len=%d", p.Len())
	}
	p, err = spec.Parse([]string{"x.go:1-2", "+m", ":a.b", ":c.d"})
	if err != nil {
		t.Fatalf("two specs: %v", err)
	}
	if p.Len() != 4 || p.Kind(3) != KindSpec {
		t.Errorf("two specs: len=%d kind(3)=%v", p.Len(), p.Kind(3))
	}
	if _, err := spec.Parse([]string{"x.go:1-2"}); err == nil {
		t.Error("one token cannot fill two fixed slots")
	}
}

func TestTuple_VariadicMin(t *testing.T) {
	spec := InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash, Variadic: true}}}}
	if _, err := spec.Parse(nil); err == nil {
		t.Error("a variadic slot with Min 1 must reject none")
	}
	if p, err := spec.Parse([]string{"a1b2c3d4"}); err != nil || p.Len() != 1 {
		t.Errorf("one hash: len=%d err=%v", p.Len(), err)
	}
}

func TestTuple_EmptyRejectsArgs(t *testing.T) {
	spec := InputSpec{Args: Tuple{}}
	if p, err := spec.Parse(nil); err != nil || p.Len() != 0 {
		t.Errorf("empty tuple must accept none: err=%v", err)
	}
	if _, err := spec.Parse([]string{"x"}); err == nil {
		t.Error("the empty tuple must reject an argument")
	}
}

func TestTuple_UnionResolvesEachKind(t *testing.T) {
	spec := InputSpec{Args: Tuple{Slots: []Slot{{
		OneOf:    []ArgumentKind{KindModule, KindSpec, KindMarker, KindFileLine, KindFileRange},
		Optional: true,
	}}}}
	cases := map[string]ArgumentKind{
		":m":       KindModule,
		":m.a":     KindSpec,
		"+m":       KindMarker,
		"f.go:1":   KindFileLine,
		"f.go:1-2": KindFileRange,
	}
	for raw, want := range cases {
		p, err := spec.Parse([]string{raw})
		if err != nil {
			t.Errorf("%q: %v", raw, err)
			continue
		}
		if p.Kind(0) != want {
			t.Errorf("%q: kind=%v want %v", raw, p.Kind(0), want)
		}
	}
	if _, err := spec.Parse([]string{"notaref"}); err == nil {
		t.Error("a bare word is not in the union")
	}
}

func TestTuple_SameRefKind(t *testing.T) {
	spec := InputSpec{Args: Tuple{
		Slots: []Slot{
			{OneOf: []ArgumentKind{KindModule, KindSpec, KindMarker}},
			{OneOf: []ArgumentKind{KindModule, KindSpec, KindMarker}},
		},
		SameRefKind: [][2]int{{0, 1}},
	}}
	if _, err := spec.Parse([]string{":a", ":b"}); err != nil {
		t.Errorf("two modules must match: %v", err)
	}
	if _, err := spec.Parse([]string{"+a", "+b"}); err != nil {
		t.Errorf("two markers must match: %v", err)
	}
	if _, err := spec.Parse([]string{":a", "+b"}); err == nil {
		t.Error("a module and a marker must not match")
	}
}

func TestTuple_SectionValues(t *testing.T) {
	spec := InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindSection, Values: []string{"a", "b"}}}}}
	if _, err := spec.Parse([]string{"a"}); err != nil {
		t.Errorf("a listed section must pass: %v", err)
	}
	if _, err := spec.Parse([]string{"c"}); err == nil {
		t.Error("an unlisted section must fail")
	}
}

func TestTuple_InvalidKindFailsClosed(t *testing.T) {
	spec := InputSpec{Args: Tuple{Slots: []Slot{{}}}}
	if _, err := spec.Parse([]string{"x"}); err == nil {
		t.Error("a slot with no kind must fail")
	}
}

func TestSubcommands(t *testing.T) {
	subs := InputSpec{Args: Subcommands{
		{Name: "version-migrate", Args: InputSpec{Args: Tuple{}}},
		{Name: "hash", Args: InputSpec{Args: Tuple{Slots: []Slot{{Kind: KindHash}}}}},
	}}
	p, err := subs.Parse([]string{"version-migrate"})
	if err != nil || p.Subcommand() != "version-migrate" {
		t.Errorf("version-migrate: sub=%q err=%v", p.Subcommand(), err)
	}
	if _, err := subs.Parse([]string{"hash", "a1b2c3d4"}); err != nil {
		t.Errorf("hash: %v", err)
	}
	if _, err := subs.Parse(nil); err == nil || !strings.Contains(err.Error(), "required") {
		t.Errorf("no subcommand must fail with the name list: %v", err)
	}
	if _, err := subs.Parse([]string{"nope"}); err == nil || !strings.Contains(err.Error(), "unknown") {
		t.Errorf("unknown subcommand must fail: %v", err)
	}
}

// TestTuple_WrongKindRejected pins that a slot rejects an argument of the
// wrong kind (a hash slot must not take a spec reference).
func TestTuple_WrongKindRejected(t *testing.T) {
	for _, spec := range []InputSpec{
		{Args: Tuple{Slots: []Slot{{Kind: KindHash}}}},
		{Args: Tuple{Slots: []Slot{{Kind: KindSpec}}}},
		{Args: Tuple{Slots: []Slot{{Kind: KindModule}}}},
	} {
		if _, err := spec.Parse([]string{"not-valid-for-any-of-them"}); err == nil {
			t.Errorf("a bare word must not fill kind %v", spec.Args.(Tuple).Slots[0].Kind)
		}
	}
}

// TestSubcommands_ExtraArgRejected pins that a subcommand with a fixed shape
// rejects an extra argument.
func TestSubcommands_ExtraArgRejected(t *testing.T) {
	subs := InputSpec{Args: Subcommands{
		{Name: "version-migrate", Args: InputSpec{Args: Tuple{}}},
	}}
	if _, err := subs.Parse([]string{"version-migrate", "extra"}); err == nil {
		t.Error("version-migrate must reject an extra argument")
	}
}

func TestParsed_GettersAreBoundsSafe(t *testing.T) {
	p := &Parsed{}
	if p.Len() != 0 {
		t.Fatalf("zero value len=%d", p.Len())
	}
	if p.Hash(0) != "" || p.String(0) != "" || p.Raw(0) != "" {
		t.Error("string getters must return zero on an empty parse")
	}
	if p.Kind(0) != KindInvalid {
		t.Errorf("kind on empty parse = %v", p.Kind(0))
	}
	if r := p.Ref(0); r != (ref.Ref{}) {
		t.Errorf("ref on empty parse = %+v", r)
	}
}
