package output

import (
	"os"
	"strings"

	"drift/internal/settings"
)

// d~start(+otty, :output.tty_detection)
// IsTerminal reports whether f is a terminal (character device). Uses stdlib
// only — no golang.org/x/term — so the output layer adds no dependency.
func IsTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// hasNoColor checks whether the NO_COLOR environment variable is present and
// non-empty, per the https://no-color.org convention.
func hasNoColor(env []string) bool {
	for _, e := range env {
		if strings.HasPrefix(e, "NO_COLOR=") {
			val := strings.TrimPrefix(e, "NO_COLOR=")
			if val != "" {
				return true
			}
		}
	}
	return false
}

// hasFlag reports whether flag appears in args.
func hasFlag(args []string, flag string) bool {
	for _, a := range args {
		if a == flag {
			return true
		}
	}
	return false
}

// SelectPresenter chooses the presenter. Color is off when any of these is
// true, checked in this order (DESIGN.md 7.1): NO_COLOR is set to a non-empty
// value; options.noColor is true in drift.jsonc; TERM is dumb; standard
// output is not a terminal. Otherwise it uses the fixed palette. --json always
// gives JSON with no color. See output.color_rules.
func SelectPresenter(args []string, stdout *os.File, env []string, dir string) Presenter {
	if hasFlag(args, "--json") {
		return JSONPresenter{}
	}
	if hasNoColor(env) {
		return PlainPresenter{}
	}
	if cfg, err := settings.Load(dir); err == nil && cfg.Options.NoColor {
		return PlainPresenter{}
	}
	for _, e := range env {
		if e == "TERM=dumb" {
			return PlainPresenter{}
		}
	}
	if !IsTerminal(stdout) {
		return PlainPresenter{}
	}
	return ColorPresenter{Theme: DefaultTheme}
}

// d~end(+otty)
