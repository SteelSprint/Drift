package commands

import (
	"fmt"

	"drift/ref"
)

// d~start(+cargparse, :cli.argument_validation, :principles.ai_writer_safety)

// ArgumentKind is the declarative type of one positional argument. The zero
// value, KindInvalid, is not a real kind, so a declaration that forgets to set
// the kind fails loudly instead of silently accepting anything.
type ArgumentKind int

const (
	KindInvalid ArgumentKind = iota // zero value; must be set
	KindHash
	KindReference
	KindSection
)

// Argument is one positional argument in an Ordered shape.
type Argument struct {
	Name     string
	Kind     ArgumentKind
	Optional bool
	Sections []string // the allowed values, when Kind is KindSection
}

// Ordered declares positional arguments that must appear in this order.
type Ordered []Argument

// NoArgs declares that no positional arguments are accepted.
type NoArgs struct{}

// positionalShape seals the shape set to Ordered and NoArgs. A Spec has
// exactly one shape, and the compiler enforces it.
type positionalShape interface{ positionalShape() }

func (Ordered) positionalShape() {}
func (NoArgs) positionalShape()  {}

// InputSpec is a command's positional-argument contract. The zero value is
// undeclared; the dispatcher skips validation for it (a command must declare
// a shape to be enforced).
type InputSpec struct {
	Args positionalShape
}

// Declared reports whether the command declares a positional shape.
func (s InputSpec) Declared() bool { return s.Args != nil }

// Parsed is the validated positional input of one command.
type Parsed struct {
	values []any
}

// Len returns the number of parsed positional arguments.
func (p *Parsed) Len() int { return len(p.values) }

// Hash returns the argument at i as a hash. The declaration guarantees the
// kind. An index outside the range, or a wrong kind, yields the zero value
// rather than a panic.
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
	p := &Parsed{}
	switch shape := s.Args.(type) {
	case NoArgs:
		if len(raw) != 0 {
			return nil, fmt.Errorf("no arguments expected, got %d", len(raw))
		}
		return p, nil
	case Ordered:
		return parseOrdered(shape, raw, p)
	default:
		return nil, fmt.Errorf("internal: no argument shape declared")
	}
}

func parseOrdered(shape Ordered, raw []string, p *Parsed) (*Parsed, error) {
	required := 0
	for _, a := range shape {
		if !a.Optional {
			required++
		}
	}
	if len(raw) < required || len(raw) > len(shape) {
		return nil, fmt.Errorf("expected %d to %d arguments, got %d", required, len(shape), len(raw))
	}
	for i, a := range shape {
		if i >= len(raw) {
			break
		}
		val, err := parseArgument(a, raw[i])
		if err != nil {
			return nil, err
		}
		p.values = append(p.values, val)
	}
	return p, nil
}

func parseArgument(a Argument, raw string) (any, error) {
	switch a.Kind {
	case KindHash:
		return ref.ParseHash(raw)
	case KindReference:
		return ref.ParseRef(raw)
	case KindSection:
		for _, s := range a.Sections {
			if raw == s {
				return raw, nil
			}
		}
		return nil, fmt.Errorf("unknown section: %s", raw)
	default:
		return nil, fmt.Errorf("%s: internal: invalid argument kind", a.Name)
	}
}

// d~end(+cargparse)
