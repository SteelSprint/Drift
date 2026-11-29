package commands

import (
	"fmt"
	"os"
	"path/filepath"
)

var markerSyntax = "D" + "! id=<markerid>"

// D! id=cinit range-start
func writeInitFile(dir, template string) (wroteMain, wroteApply bool, err error) {
	mainPath := filepath.Join(dir, "main.drift.xml")
	mdPath := filepath.Join(dir, "main.drift.md")
	if _, err := os.Stat(mainPath); os.IsNotExist(err) {
		if _, mdErr := os.Stat(mdPath); os.IsNotExist(mdErr) {
			if err := os.WriteFile(mainPath, []byte(template), 0644); err != nil {
				return false, false, err
			}
			wroteMain = true
		}
	}

	// Scaffold the apply config. The commands are empty because init cannot
	// know the project's patcher, build, or test commands. `drift apply`
	// names the missing field.
	applyPath := filepath.Join(dir, "drift.json")
	if _, err := os.Stat(applyPath); os.IsNotExist(err) {
		content := "{\n  \"patcher\": [],\n  \"build\": [],\n  \"test\": []\n}\n"
		if err := os.WriteFile(applyPath, []byte(content), 0644); err != nil {
			return wroteMain, false, fmt.Errorf("failed to write drift.json: %w", err)
		}
		wroteApply = true
	}

	// Always create .drift/.gitignore so user-settings.xml and runtime
	// artifacts are never committed, even when main.drift.xml already exists.
	gitignorePath := filepath.Join(dir, ".drift", ".gitignore")
	if _, err := os.Stat(gitignorePath); os.IsNotExist(err) {
		content := "# User-specific settings — not committed\nuser-settings.xml\n# Runtime lock file — not committed\nstate.lock\n# Rate-limit telemetry — not committed\nfriction.json\n"
		if err := os.WriteFile(gitignorePath, []byte(content), 0644); err != nil {
			return wroteMain, wroteApply, fmt.Errorf("failed to write .drift/.gitignore: %w", err)
		}
	}
	return wroteMain, wroteApply, nil
}

// D! id=cinit range-end
