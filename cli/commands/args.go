package commands

import (
	"fmt"
	"strings"

	"drift/ref"
)

// d~start(+cargparse, :cli.argument_validation, :principles.ai_writer_safety)

// ArgumentKind is the precise kind of one positional argument. The zero value,
// KindInvalid, is not a real kind, so a declaration that forgets to set a kind
// fails loudly instead of accepting anything.
type ArgumentKind int

const (
	KindInvalid ArgumentKind = iota
	KindHash
	KindModule
	KindSpec
	KindMarker
	KindFileLine
	KindFileRange
	KindSection
	KindToken
	KindShell
)

// Slot is one position in a Tuple. Exactly one of Kind and OneOf names the
// accepted kinds: Kind for a single kind, OneOf for a union.
type Slot struct {
	Name     string
	Kind     ArgumentKind
	OneOf    []ArgumentKind
	Values   []string // the allowed literals, when a kind is KindSection
	Optional bool     // false means required, so a forgotten flag fails closed
	Variadic bool     // the last slot only
}

// Tuple is an ordered argument list. At most the last slot is variadic, and it
// takes the tokens the fixed slots do not.
type Tuple struct {
	Slots []Slot
	// SameRefKind holds slot-index pairs that must parse to the same reference
	// kind. It states a relation between two slots that neither slot can state
	// alone.
	SameRefKind [][2]int
}

// Subcommand is one named branch of a dispatching command.
type Subcommand struct {
	Name string
	Args InputSpec
}

// Subcommands dispatches on the first token.
type Subcommands []Subcommand

// Shape seals the set of argument shapes to Tuple and Subcommands.
type Shape interface{ shape() }

func (Tuple) shape()       {}
func (Subcommands) shape() {}

// InputSpec is a command's positional-argument contract. The zero value is
// undeclared, and the dispatcher enforces only a declared shape.
type InputSpec struct {
	Args Shape
}

// Declared reports whether the command declares a positional shape.
func (s InputSpec) Declared() bool { return s.Args != nil }

// Parsed is the validated positional input of one command.
type Parsed struct {
	values []any
	kinds  []ArgumentKind
	raw    []string
	sub    string
}

// Len returns the number of parsed positional arguments.
func (p *Parsed) Len() int { return len(p.values) }

// Subcommand returns the matched subcommand name, or "" for a plain tuple.
func (p *Parsed) Subcommand() string { return p.sub }

// Kind returns the resolved kind of the argument at i, or KindInvalid.
func (p *Parsed) Kind(i int) ArgumentKind {
	if i < 0 || i >= len(p.kinds) {
		return KindInvalid
	}
	return p.kinds[i]
}

// Raw returns the original token at i, for a message that echoes the input.
func (p *Parsed) Raw(i int) string {
	if i < 0 || i >= len(p.raw) {
		return ""
	}
	return p.raw[i]
}

// Hash returns the argument at i as a hash. The declaration guarantees the
// kind; an out-of-range index yields the zero value rather than a panic.
func (p *Parsed) Hash(i int) string {
	if i < 0 || i >= len(p.values) {
		return ""
	}
	s, _ := p.values[i].(string)
	return s
}

// String returns the argument at i as a string (a section name).
func (p *Parsed) String(i int) string {
	if i < 0 || i >= len(p.values) {
		return ""
	}
	s, _ := p.values[i].(string)
	return s
}

// Ref returns the argument at i as a reference.
func (p *Parsed) Ref(i int) ref.Ref {
	if i < 0 || i >= len(p.values) {
		return ref.Ref{}
	}
	r, _ := p.values[i].(ref.Ref)
	return r
}

// Parse checks and parses raw positional args against the spec.
func (s InputSpec) Parse(raw []string) (*Parsed, error) {
	switch shape := s.Args.(type) {
	case Tuple:
		return parseTuple(shape, raw)
	case Subcommands:
		return parseSubcommands(shape, raw)
	default:
		return nil, fmt.Errorf("internal: no argument shape declared")
	}
}

func parseTuple(t Tuple, raw []string) (*Parsed, error) {
	p := &Parsed{}
	n := len(t.Slots)
	if n == 0 {
		if len(raw) != 0 {
			return nil, fmt.Errorf("no arguments expected, got %d", len(raw))
		}
		return p, nil
	}
	last := t.Slots[n-1]
	if last.Variadic {
		fixed := t.Slots[:n-1]
		varMin := 1
		if last.Optional {
			varMin = 0
		}
		if len(raw) < len(fixed)+varMin {
			return nil, fmt.Errorf("expected at least %d arguments, got %d", len(fixed)+varMin, len(raw))
		}
		for i, s := range fixed {
			if s.Optional {
				return nil, fmt.Errorf("internal: a fixed slot before a variadic slot cannot be optional")
			}
			if err := p.add(s, raw[i]); err != nil {
				return nil, err
			}
		}
		for _, tok := range raw[len(fixed):] {
			if err := p.add(last, tok); err != nil {
				return nil, err
			}
		}
	} else {
		required := 0
		for _, s := range t.Slots {
			if !s.Optional {
				required++
			}
		}
		if len(raw) < required || len(raw) > n {
			return nil, fmt.Errorf("expected %d to %d arguments, got %d", required, n, len(raw))
		}
		for i := range raw {
			if err := p.add(t.Slots[i], raw[i]); err != nil {
				return nil, err
			}
		}
	}
	if err := checkSameRefKind(t, p); err != nil {
		return nil, err
	}
	return p, nil
}

func parseSubcommands(subs Subcommands, raw []string) (*Parsed, error) {
	names := make([]string, len(subs))
	for i, sc := range subs {
		names[i] = sc.Name
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("a subcommand is required: %s", strings.Join(names, ", "))
	}
	for _, sc := range subs {
		if raw[0] == sc.Name {
			p, err := sc.Args.Parse(raw[1:])
			if err != nil {
				return nil, err
			}
			p.sub = sc.Name
			return p, nil
		}
	}
	return nil, fmt.Errorf("unknown subcommand: %s (want %s)", raw[0], strings.Join(names, ", "))
}

func (p *Parsed) add(s Slot, raw string) error {
	v, k, err := parseToken(s, raw)
	if err != nil {
		return err
	}
	p.values = append(p.values, v)
	p.kinds = append(p.kinds, k)
	p.raw = append(p.raw, raw)
	return nil
}

func parseToken(s Slot, raw string) (any, ArgumentKind, error) {
	kinds := s.OneOf
	if len(kinds) == 0 {
		kinds = []ArgumentKind{s.Kind}
	}
	if len(kinds) == 1 {
		v, err := parseKind(s, kinds[0], raw)
		if err != nil {
			return nil, KindInvalid, err
		}
		return v, kinds[0], nil
	}
	// A union of reference kinds parses once and checks the result, so the
	// specific error from ref.ParseRef survives instead of being swallowed.
	if allRefKinds(kinds) {
		r, err := ref.ParseRef(raw)
		if err != nil {
			return nil, KindInvalid, err
		}
		for _, k := range kinds {
			if refKindMatches(k, r.Kind) {
				return r, k, nil
			}
		}
		return nil, KindInvalid, fmt.Errorf("%q is not a %s", raw, kindList(kinds))
	}
	// A union of reference kinds and Hash parses a hash token as a hash and
	// every other token as a reference. The two parsers do not overlap: a hash
	// is exactly eight hex characters, and a reference starts with : or +.
	if allRefOrHash(kinds) {
		if h, err := ref.ParseHash(raw); err == nil {
			return h, KindHash, nil
		}
		r, err := ref.ParseRef(raw)
		if err != nil {
			return nil, KindInvalid, err
		}
		for _, k := range kinds {
			if refKindMatches(k, r.Kind) {
				return r, k, nil
			}
		}
		return nil, KindInvalid, fmt.Errorf("%q is not a %s", raw, kindList(kinds))
	}
	return nil, KindInvalid, fmt.Errorf("internal: a union must hold only reference kinds or a hash: %s", kindList(kinds))
}

func parseKind(s Slot, k ArgumentKind, raw string) (any, error) {
	switch {
	case k == KindHash:
		return ref.ParseHash(raw)
	case isRefKind(k):
		r, err := ref.ParseRef(raw)
		if err != nil {
			return nil, err
		}
		if !refKindMatches(k, r.Kind) {
			return nil, fmt.Errorf("%q is not a %s", raw, kindName(k))
		}
		return r, nil
	case k == KindSection:
		for _, v := range s.Values {
			if raw == v {
				return raw, nil
			}
		}
		return nil, fmt.Errorf("unknown section: %s", raw)
	case k == KindToken:
		if !isToken(raw) {
			return nil, fmt.Errorf("%q is not a review token. Run `drift status <hash> -vvv` to print one.", raw)
		}
		return raw, nil
	case k == KindShell:
		// The command validates the shell, so it can list the supported ones
		// in its error. The kind only accepts a bare word (cli.completion_command).
		return raw, nil
	default:
		return nil, fmt.Errorf("internal: invalid argument kind")
	}
}

func checkSameRefKind(t Tuple, p *Parsed) error {
	for _, pair := range t.SameRefKind {
		a, b := pair[0], pair[1]
		if a < 0 || a >= len(p.kinds) || b < 0 || b >= len(p.kinds) {
			return fmt.Errorf("internal: SameRefKind index out of range")
		}
		if p.kinds[a] != p.kinds[b] {
			return fmt.Errorf("the two arguments must be the same kind, got %s and %s", kindName(p.kinds[a]), kindName(p.kinds[b]))
		}
	}
	return nil
}

func isRefKind(k ArgumentKind) bool {
	switch k {
	case KindModule, KindSpec, KindMarker, KindFileLine, KindFileRange:
		return true
	}
	return false
}

func allRefKinds(kinds []ArgumentKind) bool {
	for _, k := range kinds {
		if !isRefKind(k) {
			return false
		}
	}
	return len(kinds) > 0
}

// allRefOrHash reports whether kinds is reference kinds plus at least one Hash,
// the shape `tree <hash | :ref>` uses.
func allRefOrHash(kinds []ArgumentKind) bool {
	hasHash := false
	for _, k := range kinds {
		if k == KindHash {
			hasHash = true
			continue
		}
		if !isRefKind(k) {
			return false
		}
	}
	return hasHash
}

func refKindMatches(k ArgumentKind, r ref.Kind) bool {
	switch k {
	case KindModule:
		return r == ref.Module
	case KindSpec:
		return r == ref.Spec
	case KindMarker:
		return r == ref.Marker
	case KindFileLine:
		return r == ref.FileLine
	case KindFileRange:
		return r == ref.FileRange
	}
	return false
}

func slotLabel(s Slot) string {
	if s.Name != "" {
		return s.Name
	}
	return "argument"
}

func kindList(kinds []ArgumentKind) string {
	names := make([]string, len(kinds))
	for i, k := range kinds {
		names[i] = kindName(k)
	}
	return strings.Join(names, " or ")
}

func kindName(k ArgumentKind) string {
	switch k {
	case KindHash:
		return "hash"
	case KindModule:
		return "module"
	case KindSpec:
		return "spec"
	case KindMarker:
		return "marker"
	case KindFileLine:
		return "file location"
	case KindFileRange:
		return "file range"
	case KindSection:
		return "section"
	case KindToken:
		return "token"
	case KindShell:
		return "shell"
	default:
		return "invalid"
	}
}

// isToken reports whether s is a minted review token: a 12-hex millisecond
// mint-time prefix, a '-', then the 12-hex content checksum (cli.accept_review_gate).
func isToken(s string) bool {
	prefix, checksum, found := strings.Cut(s, "-")
	if !found || len(prefix) != 12 || len(checksum) != 12 {
		return false
	}
	return isLowerHex(prefix) && isLowerHex(checksum)
}

// isLowerHex reports whether every byte of s is a lowercase hex digit.
func isLowerHex(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// d~end(+cargparse)
