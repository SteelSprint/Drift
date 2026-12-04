package commands

import (
	"errors"
	"os"
	"path/filepath"

	"drift/cli/output"
	"drift/migrate"
)

// D! id=cdoctor range-start

const doctorUsage = "Usage:\n  drift doctor version-migrate            Migrate a Drift 1.x project to the 2.0 format (exit 0)\n  drift doctor version-migrate --dry-run  Print the report and write nothing (exit 3)\n\n`drift doctor` holds commands about Drift itself and its files. Its only subcommand is version-migrate.\nA migration error exits 2 and writes nothing."

// DoctorCommand implements `drift doctor version-migrate`. See
// migrate.command.
type DoctorCommand struct{}

func (c DoctorCommand) Run(ctx Context) (output.Result, int) {
	if len(ctx.Args) < 2 || ctx.Args[1] != "version-migrate" {
		return output.ErrorResult{Command: "doctor", Message: "drift doctor needs a subcommand.\n\n" + doctorUsage, Exit: 1}, 1
	}
	dryRun := false
	for _, a := range ctx.Args[2:] {
		if a == "--dry-run" {
			dryRun = true
		}
	}
	report, err := migrate.Run(ctx.Dir, ctx.Sess, migrate.Options{DryRun: dryRun})
	if err != nil {
		return output.ErrorResult{Command: "doctor", Message: err.Error(), Exit: 2}, 2
	}
	if dryRun {
		return output.TextResult{Text: report.Text()}, 3
	}
	// The 2.0 lock file is drift-session.lock. Release the 1.x lock, then
	// delete its file (see migrate.drift_folder).
	ctx.Sess.Close()
	if err := os.Remove(filepath.Join(ctx.Dir, ".drift", "state.lock")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return output.ErrorResult{Command: "doctor", Message: "the migration is done, but .drift/state.lock could not be deleted: " + err.Error(), Exit: 2}, 2
	}
	return output.TextResult{Text: report.Text()}, 0
}

// D! id=cdoctor range-end

func (c DoctorCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Name:  "doctor",
		Short: "Commands about Drift itself (version-migrate)",
		Usage: doctorUsage,
		Flags: []string{"--dry-run"},
	}
}
