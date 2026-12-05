package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// d~start(+cverify, :cli.contextual_checks)

// FileExists checks that rel names a file, resolved under dir unless it is
// absolute. The error names the file, so a caller can show it unchanged.
func FileExists(dir, rel string) error {
	info, err := os.Stat(resolveUnder(dir, rel))
	if err != nil || info.IsDir() {
		return fmt.Errorf("file not found: %s", rel)
	}
	return nil
}

// ReadRange reads the file at rel, checks that start..end lies inside it, and
// returns its lines. The range is 1-based and inclusive.
func ReadRange(dir, rel string, start, end int) ([]string, error) {
	data, err := os.ReadFile(resolveUnder(dir, rel))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", rel, err)
	}
	lines := strings.Split(string(data), "\n")
	if start < 1 || end > len(lines) || end < start {
		return nil, fmt.Errorf("line range %d-%d is outside %s", start, end, rel)
	}
	return lines, nil
}

// resolveUnder joins rel to dir, unless rel is already an absolute path.
func resolveUnder(dir, rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	return filepath.Join(dir, filepath.FromSlash(rel))
}

// d~end(+cverify)
