package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"drift/internal/settings"
)

// markerSyntax is the user-facing form of a start declaration. The sigil is
// never one literal in this file, so a scan finds no declaration here.
var markerSyntax = "d" + "~start(+<marker>, :<module.spec>)"

// d~start(+cinit, :cli.init_template)
func writeInitFile(dir, template string) (bool, error) {
	xmlPath := filepath.Join(dir, "main.drift.xml")
	mainPath := filepath.Join(dir, "main.drift.md")
	wroteMain := false
	if _, err := os.Stat(mainPath); os.IsNotExist(err) {
		if _, xmlErr := os.Stat(xmlPath); os.IsNotExist(xmlErr) {
			if err := os.WriteFile(mainPath, []byte(template), 0644); err != nil {
				return false, err
			}
			wroteMain = true
		}
	}

	// Write a starter drift.jsonc if none exists. It is optional: a missing
	// file means every option has its default.
	cfgPath := filepath.Join(dir, settings.FileName)
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := os.WriteFile(cfgPath, []byte(settings.Template()), 0644); err != nil {
			return wroteMain, fmt.Errorf("failed to write %s: %w", settings.FileName, err)
		}
	}
	// Always create .drift/.gitignore so user-settings.xml and runtime
	// artifacts are never committed, even when main.drift.md already exists.
	gitignorePath := filepath.Join(dir, ".drift", ".gitignore")
	if _, err := os.Stat(gitignorePath); os.IsNotExist(err) {
		content := "# User-specific settings — not committed\nuser-settings.xml\n# Runtime lock file — not committed\ndrift-session.lock\n# Rate-limit telemetry — not committed\nfriction.json\n"
		if err := os.WriteFile(gitignorePath, []byte(content), 0644); err != nil {
			return wroteMain, fmt.Errorf("failed to write .drift/.gitignore: %w", err)
		}
	}
	return wroteMain, nil
}

// d~end(+cinit)
