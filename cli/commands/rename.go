package commands

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"drift/cli/output"
	"drift/core"
	"drift/ref"
	"drift/statestore"
)

const sigil = "d" + "~"

// d~start(+crename, :cli.rename_command)

// RenameCommand implements `drift rename <old> <new>` for a module, a spec, or
// a marker.
type RenameCommand struct{}

func (c RenameCommand) Run(ctx Context) (output.Result, int) {
	oldRef := ctx.Input.Ref(0)
	newRef := ctx.Input.Ref(1)
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "rename", Message: err.Error(), Exit: 2}, 2
	}
	var files []string
	switch {
	case oldRef.Kind == ref.Marker && newRef.Kind == ref.Marker:
		if newRef.Marker != oldRef.Marker && markerIDExists(state, newRef.Marker) {
			return renameCollision(ctx)
		}
		files, err = c.planMarker(ctx, state, oldRef.Marker, newRef.Marker)
	case oldRef.Kind == ref.Spec && newRef.Kind == ref.Spec:
		if oldRef.Module != newRef.Module {
			return output.ErrorResult{Command: "rename", Message: "rename a spec within one module, or rename the module with `drift rename :" + oldRef.Module + " :" + newRef.Module + "`.", Exit: 2}, 2
		}
		// Refuse a rename onto an existing ID before any file edit: it would
		// write two sections with the same heading, and every later command
		// would fail with "duplicate spec section". See cli.rename_command.
		if newRef.Spec != oldRef.Spec && specIDExists(state, newRef.Spec) {
			return renameCollision(ctx)
		}
		files, err = c.planSpec(ctx, state, oldRef.Spec, newRef.Spec)
	case oldRef.Kind == ref.Module && newRef.Kind == ref.Module:
		if newRef.Module != oldRef.Module && moduleNameTaken(state, newRef.Module) {
			return renameCollision(ctx)
		}
		files, err = c.planModule(ctx, state, oldRef.Module, newRef.Module)
	default:
		return output.ErrorResult{Command: "rename", Message: "rename needs two references of the same kind:\n  :module :module\n  :module.spec :module.spec\n  +marker +marker", Exit: 2}, 2
	}
	if err != nil {
		return output.ErrorResult{Command: "rename", Message: err.Error(), Exit: 2}, 2
	}
	if ctx.DryRun {
		return output.OkResult{Command: "rename", Message: "Preview — no changes written\nWould edit:\n  " + strings.Join(files, "\n  ")}, 3
	}
	// A rename edits the accepted record, so it saves the baseline, not the
	// evaluated union: an unaccepted addition must not be absorbed into
	// state.xml. The scan (state) above is used only to find the files to
	// edit. See cli.rename_command.
	store := statestore.NewFileStateStore(ctx.Dir)
	baseline, err := store.Load(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "rename", Message: err.Error(), Exit: 2}, 2
	}
	newState := renameState(baseline, oldRef, newRef)
	if err := store.Save(ctx.Sess, newState); err != nil {
		return output.ErrorResult{Command: "rename", Message: err.Error(), Exit: 2}, 2
	}
	return output.OkResult{Command: "rename", Message: "Renamed " + ctx.Input.Raw(0) + " to " + ctx.Input.Raw(1) + ".\nNext: drift status"}, 0
}

// renameCollision is the refusal for a rename whose target ID already exists.
func renameCollision(ctx Context) (output.Result, int) {
	return output.ErrorResult{Command: "rename", Message: "cannot rename " + ctx.Input.Raw(0) + " to " + ctx.Input.Raw(1) + ": " + ctx.Input.Raw(1) + " already exists.", Exit: 2}, 2
}

// specIDExists, markerIDExists, and moduleNameTaken report whether the target
// of a rename is already a node in the record.
func specIDExists(state core.EvaluatedState, id string) bool {
	for _, s := range state.Specs {
		if s.ID == id {
			return true
		}
	}
	return false
}

func markerIDExists(state core.EvaluatedState, id string) bool {
	for _, m := range state.Markers {
		if m.ID == id {
			return true
		}
	}
	return false
}

func moduleNameTaken(state core.EvaluatedState, module string) bool {
	for _, s := range state.Specs {
		if s.Module == module {
			return true
		}
	}
	return false
}

// planMarker replaces +old with +new in every declaration line of the marker's
// file. The marker lines are outside any spec, so no content hash changes.
func (c RenameCommand) planMarker(ctx Context, state core.EvaluatedState, old, new string) ([]string, error) {
	var files []string
	done := map[string]bool{}
	for _, m := range state.Markers {
		if m.Deleted || m.ID != old || done[m.Filepath] {
			continue
		}
		done[m.Filepath] = true
		full := filepath.Join(ctx.Dir, filepath.FromSlash(m.Filepath))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		out := replaceMarkerID(string(data), old, new)
		if out == string(data) {
			continue
		}
		if !ctx.DryRun {
			if err := writeFileKeepMode(full, out); err != nil {
				return nil, err
			}
		}
		files = append(files, m.Filepath)
	}
	if len(files) == 0 {
		return nil, errMarkerNotFound(old)
	}
	return files, nil
}

// planSpec renames the spec section heading, every Markdown link to it, and
// every marker link that names it. No spec hash changes: the heading is not
// part of the section text, and a link is canonicalized to its label.
func (c RenameCommand) planSpec(ctx Context, state core.EvaluatedState, old, new string) ([]string, error) {
	oldLocal := localPart(old)
	newLocal := localPart(new)
	found := false
	var files []string
	for _, sp := range state.Specs {
		if sp.Deleted {
			continue
		}
		full := filepath.Join(ctx.Dir, filepath.FromSlash(sp.Filepath))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		out := string(data)
		if sp.ID == old {
			out = replaceHeading(out, oldLocal, newLocal)
			found = true
		}
		out = strings.ReplaceAll(out, "#"+oldLocal+")", "#"+newLocal+")")
		if out != string(data) {
			if !ctx.DryRun {
				if err := writeFileKeepMode(full, out); err != nil {
					return nil, err
				}
			}
			files = append(files, sp.Filepath)
		}
	}
	if !found {
		return nil, errSpecNotFound(old)
	}
	// Marker links in code that name the spec.
	for _, m := range state.Markers {
		if m.Deleted {
			continue
		}
		full := filepath.Join(ctx.Dir, filepath.FromSlash(m.Filepath))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		out := replaceSpecRef(string(data), old, new)
		if out != string(data) {
			if !ctx.DryRun {
				if err := writeFileKeepMode(full, out); err != nil {
					return nil, err
				}
			}
			files = append(files, m.Filepath)
		}
	}
	return files, nil
}

// planModule renames the module heading and every marker link that names a
// spec of the module. The spec file name does not change.
func (c RenameCommand) planModule(ctx Context, state core.EvaluatedState, old, new string) ([]string, error) {
	found := false
	var files []string
	for _, sp := range state.Specs {
		if sp.Deleted || sp.Module != old {
			continue
		}
		found = true
		full := filepath.Join(ctx.Dir, filepath.FromSlash(sp.Filepath))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		out := replaceModuleHeading(string(data), old, new)
		if out != string(data) {
			if !ctx.DryRun {
				if err := writeFileKeepMode(full, out); err != nil {
					return nil, err
				}
			}
			files = append(files, sp.Filepath)
		}
	}
	if !found {
		return nil, errModuleNotFound(old)
	}
	for _, m := range state.Markers {
		if m.Deleted {
			continue
		}
		full := filepath.Join(ctx.Dir, filepath.FromSlash(m.Filepath))
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		out := replaceModuleRefs(string(data), old, new)
		if out != string(data) {
			if !ctx.DryRun {
				if err := writeFileKeepMode(full, out); err != nil {
					return nil, err
				}
			}
			files = append(files, m.Filepath)
		}
	}
	return files, nil
}

// renameState returns a copy of the state with the renamed IDs and the edges
// that name them updated.
func renameState(state statestore.State, oldRef, newRef ref.Ref) statestore.State {
	renameID := func(id string) string {
		switch oldRef.Kind {
		case ref.Marker:
			if id == oldRef.Marker {
				return newRef.Marker
			}
		case ref.Spec:
			if id == oldRef.Spec {
				return newRef.Spec
			}
		case ref.Module:
			if strings.HasPrefix(id, oldRef.Module+".") {
				return newRef.Module + id[len(oldRef.Module):]
			}
		}
		return id
	}
	out := statestore.State{}
	for _, s := range state.Specs {
		s.ID = renameID(s.ID)
		if oldRef.Kind == ref.Module && s.Module == oldRef.Module {
			s.Module = newRef.Module
		}
		out.Specs = append(out.Specs, s)
	}
	for _, m := range state.Markers {
		m.ID = renameID(m.ID)
		out.Markers = append(out.Markers, m)
	}
	for _, e := range state.Edges {
		e.From = renameID(e.From)
		e.To = renameID(e.To)
		out.Edges = append(out.Edges, e)
	}
	return out
}

func replaceMarkerID(text, old, new string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, sigil) {
			l = strings.ReplaceAll(l, "+"+old, "+"+new)
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + trailing(text)
}

func replaceSpecRef(text, old, new string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, sigil) {
			l = strings.ReplaceAll(l, ":"+old, ":"+new)
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + trailing(text)
}

func replaceModuleRefs(text, old, new string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.Contains(l, sigil) {
			l = strings.ReplaceAll(l, ":"+old+".", ":"+new+".")
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + trailing(text)
}

// replaceHeading replaces the section heading "## old" with "## new".
func replaceHeading(text, old, new string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "## "+old {
			l = strings.Replace(l, "## "+old, "## "+new, 1)
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + trailing(text)
}

// replaceModuleHeading replaces the level-one heading "# old" with "# new".
func replaceModuleHeading(text, old, new string) string {
	var b strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "# "+old {
			l = strings.Replace(l, "# "+old, "# "+new, 1)
		}
		b.WriteString(l + "\n")
	}
	return strings.TrimSuffix(b.String(), "\n") + trailing(text)
}

// trailing returns "\n" when text ends with a newline, else "".
func trailing(text string) string {
	if strings.HasSuffix(text, "\n") {
		return "\n"
	}
	return ""
}

func errMarkerNotFound(id string) error {
	return fmt.Errorf("marker +%s not found. Run `drift inspect` to list the markers.", id)
}

func errSpecNotFound(id string) error {
	return fmt.Errorf("spec :%s not found. Run `drift inspect` to list the specs.", id)
}

func errModuleNotFound(id string) error {
	return fmt.Errorf("module :%s not found. Run `drift inspect` to list the modules.", id)
}

func localPart(id string) string {
	if i := strings.Index(id, "."); i >= 0 {
		return id[i+1:]
	}
	return id
}

func (c RenameCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassWriter,
		Name:  "rename",
		Short: "Rename a module, a spec, or a marker",
		Usage: "Usage: drift rename <old> <new>\n\nThe kind comes from the reference:\n  :module :module          Rename a module\n  :module.spec :module.spec  Rename a spec (same module)\n  +marker +marker          Rename a marker\n\nA rename does not change any content hash.\n\nExamples:\n  drift rename :auth :identity\n  drift rename :auth.login :auth.sign_in\n  drift rename +cval +validate",
		Flags: nil,
		Args: InputSpec{Args: Tuple{
			Slots: []Slot{
				{OneOf: []ArgumentKind{KindModule, KindSpec, KindMarker}},
				{OneOf: []ArgumentKind{KindModule, KindSpec, KindMarker}},
			},
			SameRefKind: [][2]int{{0, 1}},
		}},
	}
}

// d~end(+crename)
