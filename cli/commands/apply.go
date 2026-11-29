package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"drift/cli/output"
	"drift/core"
	"drift/scanner"
)

// D! id=capply range-start

// ApplyCommand implements `drift apply`: patch the regions of drifted specs,
// then require a green build and test before the closures are resolved.
type ApplyCommand struct{}

type applyConfig struct {
	Patcher []string `json:"patcher"`
	Build   []string `json:"build"`
	Test    []string `json:"test"`
}

type applyNode struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"` // "spec" or "marker"
	File      string `json:"file"`
	StartLine int    `json:"startLine"`
	EndLine   int    `json:"endLine"`
	Content   string `json:"content"`
}

type applyClosure struct {
	Hash  string      `json:"hash"`
	Seeds []string    `json:"seeds"`
	Nodes []applyNode `json:"nodes"`
}

type applyPlan struct {
	Closures []applyClosure `json:"closures"`
}

func (c ApplyCommand) Run(ctx Context) (output.Result, int) {
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}
	if hasUnlinkedMarker(state) {
		return output.ErrorResult{
			Command: "apply",
			Message: "apply requires every marker to be linked. Run `drift todo` to see unlinked markers.",
			Exit:    1,
		}, 1
	}
	if len(state.Closures) == 0 {
		return output.OkResult{Command: "apply", Message: "Nothing to apply; no drift."}, 0
	}

	cfg, err := loadApplyConfig(ctx.Dir)
	if err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 2}, 2
	}
	plan, err := buildApplyPlan(ctx.Dir, state)
	if err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}
	payload, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}

	if err := runApplyCommand(ctx.Dir, "patcher", cfg.Patcher, payload); err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}
	if err := runApplyCommand(ctx.Dir, "build", cfg.Build, nil); err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}
	if err := runApplyCommand(ctx.Dir, "test", cfg.Test, nil); err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}

	resolved := 0
	for _, closure := range state.Closures {
		if _, err := ctx.Orch.ResetClosure(ctx.Sess, closure.Hash); err != nil {
			return output.ErrorResult{
				Command: "apply",
				Message: fmt.Sprintf("build and tests passed, but closure %s did not reset: %v", closure.Hash, err),
				Exit:    1,
			}, 1
		}
		resolved++
	}

	after, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "apply", Message: err.Error(), Exit: 1}, 1
	}
	if len(after.Closures) > 0 {
		return output.ErrorResult{
			Command: "apply",
			Message: fmt.Sprintf("apply resolved %d closure(s), but %d remain. Review them with `drift todo`.", resolved, len(after.Closures)),
			Exit:    1,
		}, 1
	}
	return output.OkResult{
		Command: "apply",
		Message: fmt.Sprintf("Applied %d closure(s). Build and tests green.", resolved),
	}, 0
}

func hasUnlinkedMarker(state core.EvaluatedState) bool {
	linked := make(map[string]bool, len(state.Edges))
	for _, edge := range state.Edges {
		linked[edge.From] = true
	}
	for _, marker := range state.Markers {
		if !marker.Deleted && !linked[marker.ID] {
			return true
		}
	}
	return false
}

func loadApplyConfig(dir string) (applyConfig, error) {
	path := filepath.Join(dir, "drift.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return applyConfig{}, fmt.Errorf("drift apply: read %s: %w", path, err)
	}
	var cfg applyConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return applyConfig{}, fmt.Errorf("drift apply: parse %s: %w", path, err)
	}
	if len(cfg.Patcher) == 0 {
		return applyConfig{}, fmt.Errorf("drift apply: %s: patcher must be a non-empty array", path)
	}
	if len(cfg.Build) == 0 {
		return applyConfig{}, fmt.Errorf("drift apply: %s: build must be a non-empty array", path)
	}
	if len(cfg.Test) == 0 {
		return applyConfig{}, fmt.Errorf("drift apply: %s: test must be a non-empty array", path)
	}
	return cfg, nil
}

func buildApplyPlan(dir string, state core.EvaluatedState) (applyPlan, error) {
	specs := make(map[string]core.Spec, len(state.Specs))
	for _, spec := range state.Specs {
		if !spec.Deleted {
			specs[spec.ID] = spec
		}
	}
	markers := make(map[string]core.Marker, len(state.Markers))
	for _, marker := range state.Markers {
		if !marker.Deleted {
			markers[marker.ID] = marker
		}
	}

	plan := applyPlan{}
	for _, closure := range state.Closures {
		item := applyClosure{Hash: closure.Hash, Seeds: closure.Seeds}
		for _, node := range closure.Nodes {
			if node.IsSpec {
				spec, ok := specs[node.ID]
				if !ok {
					continue
				}
				content, err := scanner.ReadSpecContent(filepath.Join(dir, spec.Filepath), spec.ID)
				if err != nil {
					return applyPlan{}, fmt.Errorf("apply: read spec %s: %w", spec.ID, err)
				}
				item.Nodes = append(item.Nodes, applyNode{
					ID:      spec.ID,
					Kind:    "spec",
					File:    spec.Filepath,
					Content: content,
				})
				continue
			}
			marker, ok := markers[node.ID]
			if !ok {
				continue
			}
			content, err := scanner.ReadMarkerContent(
				filepath.Join(dir, marker.Filepath),
				marker.LineNumber+1,
				marker.EndLineNumber,
			)
			if err != nil {
				return applyPlan{}, fmt.Errorf("apply: read marker %s: %w", marker.ID, err)
			}
			item.Nodes = append(item.Nodes, applyNode{
				ID:        marker.ID,
				Kind:      "marker",
				File:      marker.Filepath,
				StartLine: marker.LineNumber,
				EndLine:   marker.EndLineNumber,
				Content:   content,
			})
		}
		plan.Closures = append(plan.Closures, item)
	}
	return plan, nil
}

// runApplyCommand runs one configured command in the project root. The
// patcher receives the JSON plan on stdin; build and test receive nothing.
func runApplyCommand(dir, label string, argv []string, stdin []byte) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		message := strings.TrimSpace(out.String())
		if message == "" {
			return fmt.Errorf("%s failed: %w", label, err)
		}
		return fmt.Errorf("%s failed: %w\n%s", label, err, message)
	}
	return nil
}

func (c ApplyCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Name:  "apply",
		Short: "Patch drifted regions, then require a green build and test",
		Usage: "Usage: drift apply\n\n" +
			"Read drift.json (patcher, build, test). Run the patcher with the JSON plan\n" +
			"on stdin, run build and test, then resolve the closures that drifted.\n" +
			"A clean tree is a no-op. A red build or test resolves nothing.",
		Flags: nil,
	}
}

// D! id=capply range-end
