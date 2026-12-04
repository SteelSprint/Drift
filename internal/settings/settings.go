package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// d~start(+isettings, :settings.load, :settings.coverage_policy)

// FileName is the project settings file at the project root.
const FileName = "drift.jsonc"

// PathTarget is one per-path coverage override.
type PathTarget struct {
	Pattern string `json:"pattern"`
	Target  int    `json:"target"`
}

// Coverage is the coverage policy for `drift check`.
type Coverage struct {
	Target int          `json:"target"`
	Paths  []PathTarget `json:"paths"`
}

// Options are the command options.
type Options struct {
	NoColor bool `json:"noColor"`
}

// Config is the parsed drift.jsonc. A missing file yields a Config with
// defaults and no coverage policy.
type Config struct {
	Schema   string    `json:"$schema"`
	Version  int       `json:"version"`
	Options  Options   `json:"options"`
	Coverage *Coverage `json:"coverage"`
}

// Load reads drift.jsonc from dir. A missing file is not an error: it returns
// a Config with defaults. A malformed file, or an unknown key (except
// $schema), is an error. See settings.load.
func Load(dir string) (Config, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if os.IsNotExist(err) {
		return Config{}, nil
	}
	if err != nil {
		return Config{}, err
	}
	return Parse(data)
}

// Parse reads the bytes of a drift.jsonc file. See settings.load.
func Parse(data []byte) (Config, error) {
	cleaned, err := stripJSONC(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %s", FileName, err)
	}
	dec := json.NewDecoder(bytes.NewReader(cleaned))
	dec.DisallowUnknownFields()
	var c Config
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("%s: %s", FileName, err)
	}
	if c.Coverage != nil {
		if c.Coverage.Target < 0 || c.Coverage.Target > 100 {
			return Config{}, fmt.Errorf("%s: coverage.target must be 0-100, got %d", FileName, c.Coverage.Target)
		}
		for _, p := range c.Coverage.Paths {
			if p.Pattern == "" {
				return Config{}, fmt.Errorf("%s: coverage.paths needs a pattern", FileName)
			}
			if p.Target < 0 || p.Target > 100 {
				return Config{}, fmt.Errorf("%s: coverage.paths target must be 0-100, got %d", FileName, p.Target)
			}
		}
	}
	return c, nil
}

// TargetFor returns the coverage target for a path: the longest matching
// pattern target, else the global target, else 0 (no target). See
// settings.coverage_policy.
func (c Config) TargetFor(path string) int {
	if c.Coverage == nil {
		return 0
	}
	best := c.Coverage.Target
	bestLen := -1
	for _, p := range c.Coverage.Paths {
		if strings.HasPrefix(path, p.Pattern) && len(p.Pattern) > bestLen {
			best = p.Target
			bestLen = len(p.Pattern)
		}
	}
	return best
}

// d~end(+isettings)

// d~start(+istrip, :settings.jsonc_reader)

// stripJSONC removes // and /* */ comments and trailing commas outside
// strings. The result is valid JSON. See settings.jsonc_reader.
func stripJSONC(data []byte) ([]byte, error) {
	out := make([]byte, 0, len(data))
	for i := 0; i < len(data); {
		c := data[i]
		switch {
		case c == '"':
			// Copy the string, honoring backslash escapes.
			out = append(out, c)
			i++
			for i < len(data) {
				out = append(out, data[i])
				if data[i] == '\\' && i+1 < len(data) {
					i++
					out = append(out, data[i])
				} else if data[i] == '"' {
					i++
					break
				}
				i++
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '/':
			for i < len(data) && data[i] != '\n' {
				i++
			}
		case c == '/' && i+1 < len(data) && data[i+1] == '*':
			i += 2
			for i+1 < len(data) && !(data[i] == '*' && data[i+1] == '/') {
				i++
			}
			if i+1 >= len(data) {
				return nil, fmt.Errorf("unterminated block comment")
			}
			i += 2
		case c == ',':
			// Look ahead past whitespace and comments for a closing bracket.
			j := i + 1
			for j < len(data) {
				if data[j] == ' ' || data[j] == '\t' || data[j] == '\n' || data[j] == '\r' {
					j++
					continue
				}
				if data[j] == '/' && j+1 < len(data) && data[j+1] == '/' {
					for j < len(data) && data[j] != '\n' {
						j++
					}
					continue
				}
				if data[j] == '/' && j+1 < len(data) && data[j+1] == '*' {
					j += 2
					for j+1 < len(data) && !(data[j] == '*' && data[j+1] == '/') {
						j++
					}
					j += 2
					continue
				}
				break
			}
			if j < len(data) && (data[j] == '}' || data[j] == ']') {
				i++ // drop the trailing comma
				continue
			}
			out = append(out, c)
			i++
		default:
			out = append(out, c)
			i++
		}
	}
	return out, nil
}

// d~end(+istrip)

// d~start(+itemplate, :settings.template)

// Template is the starter drift.jsonc that `drift init` writes.
func Template() string {
	return `{
  // The JSON schema for this file. Editors use it for completion and validation.
  "$schema": "https://raw.githubusercontent.com/SteelSprint/Drift/v2.0.0/schema/drift.schema.json",

  // The version of this file's format. Drift uses it for migrations.
  "version": 1,

  "options": {
    // Turn colored output off. The NO_COLOR environment variable overrides this.
    "noColor": false
  }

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
}

// d~end(+itemplate)
