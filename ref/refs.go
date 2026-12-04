package ref

import (
	"fmt"
	"path/filepath"
	"strings"
)

// d~start(+crefs, :cli.references)

// Kind is the kind of a reference argument.
type Kind int

const (
	Module Kind = iota
	Spec
	Marker
	FileLine
	FileRange
)

// Ref is one parsed reference argument (see cli.references).
type Ref struct {
	Kind   Kind
	Module string // Module, Spec: the module name
	Spec   string // Spec: the module-qualified spec ID
	Marker string
	Path   string // FileLine, FileRange
	Line   int    // FileLine, FileRange: the first line
	End    int    // FileRange: the last line
}

// ParseRef reads one user argument as a reference (see cli.references). A
// bare word is an error with a hint that names the module and the marker
// forms.
func ParseRef(arg string) (Ref, error) {
	switch {
	case strings.HasPrefix(arg, "+"):
		id := arg[1:]
		if id == "" || strings.ContainsAny(id, ". \t") {
			return Ref{}, fmt.Errorf("%q is not a marker reference. Use +marker, for example +cval.", arg)
		}
		return Ref{Kind: Marker, Marker: id}, nil
	case strings.HasPrefix(arg, ":"):
		id := arg[1:]
		if id == "" {
			return Ref{}, fmt.Errorf("%q is not a reference. Use :module, :module.spec, or +marker.", arg)
		}
		switch strings.Count(id, ".") {
		case 0:
			return Ref{Kind: Module, Module: id}, nil
		case 1:
			return Ref{Kind: Spec, Module: id[:strings.Index(id, ".")], Spec: id}, nil
		}
		return Ref{}, fmt.Errorf("%q is not a spec reference. A spec reference has one dot: :module.spec.", arg)
	}
	// A file location or range: split at the last colon.
	i := strings.LastIndex(arg, ":")
	if i < 0 {
		return bareWordHint(arg)
	}
	path, tail := arg[:i], arg[i+1:]
	path = normalizePath(path)
	if path == "" {
		return bareWordHint(arg)
	}
	if j := strings.Index(tail, "-"); j >= 0 {
		start, end := tail[:j], tail[j+1:]
		a, errA := atoi(start)
		b, errB := atoi(end)
		if errA != nil || errB != nil || a < 1 || b < a {
			return Ref{}, fmt.Errorf("%q is not a file range. Use path:start-end, for example core/core.go:40-72.", arg)
		}
		return Ref{Kind: FileRange, Path: path, Line: a, End: b}, nil
	}
	n, err := atoi(tail)
	if err != nil || n < 1 {
		if a, b, ok := strings.Cut(arg, ":"); ok && isBareID(a) && isBareID(b) {
			return bareWordHint(arg)
		}
		return Ref{}, fmt.Errorf("%q is not a file location. Use path:line, for example core/core.go:42.", arg)
	}
	return Ref{Kind: FileLine, Path: path, Line: n}, nil
}

// isBareID reports whether s is a plain ID: letters, digits, _ and -.
func isBareID(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// bareWordHint is the error for an argument with no sigil. A word with one
// colon gets the hint for the spec form (auth:login → :auth.login).
func bareWordHint(arg string) (Ref, error) {
	if a, b, ok := strings.Cut(arg, ":"); ok && a != "" && b != "" && !strings.Contains(b, ":") && !strings.ContainsAny(a, `/\`) {
		return Ref{}, fmt.Errorf("%q is not a reference. Use :%s.%s for the spec.", arg, a, b)
	}
	return Ref{}, fmt.Errorf("%q is not a reference. Use :%s for the module or +%s for the marker.", arg, arg, arg)
}

// normalizePath accepts / and \ as separators and returns a slash path.
func normalizePath(p string) string {
	return filepath.ToSlash(filepath.Clean(strings.ReplaceAll(p, "\\", "/")))
}

func atoi(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("not a number")
		}
		n = n*10 + int(r-'0')
	}
	return n, nil
}

// d~end(+crefs)

// d~start(+crefs_hash, :cli.references)

// ParseHash reads a closure hash: exactly 8 hexadecimal characters. Any
// other argument gets a hint that names the hash form. See cli.references.
func ParseHash(arg string) (string, error) {
	if len(arg) == 8 {
		ok := true
		for _, r := range arg {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
				ok = false
				break
			}
		}
		if ok {
			return strings.ToLower(arg), nil
		}
	}
	return "", fmt.Errorf("%q is not a closure hash. A closure hash is 8 hexadecimal characters, for example a1b2c3d4. Run `drift status` to list the open closures.", arg)
}

// d~end(+crefs_hash)
