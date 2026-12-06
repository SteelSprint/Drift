package commands

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"drift/cli/output"
)

// d~start(+ccompletion, :cli.completion_command, :cli.command_meta)

// CompletionCommand implements `drift completion <shell>`: it prints the
// registration script for one shell. The script calls `drift complete` and
// writes the result into the shell's candidate variable.
type CompletionCommand struct{}

func (c CompletionCommand) Run(ctx Context) (output.Result, int) {
	shell := ""
	if ctx.Input.Len() > 0 {
		shell = ctx.Input.String(0)
	}
	script, ok := completionScripts[shell]
	if !ok {
		return output.ErrorResult{
			Command: "completion",
			Message: "usage: drift completion <shell> [--install], where <shell> is " + strings.Join(completionShells(), ", ") + ".",
			Exit:    2,
		}, 2
	}
	if ctx.HasFlag("--install") {
		return installCompletion(shell, script)
	}
	return output.TextResult{Text: script}, 0
}

// installCompletion writes the script to the user's own completion directory
// under $HOME and prints the advisory. It never writes a system path or a
// startup file. See cli.completion_command.
func installCompletion(shell, script string) (output.Result, int) {
	home, err := os.UserHomeDir()
	if err != nil {
		return output.ErrorResult{Command: "completion", Message: "cannot find $HOME: " + err.Error(), Exit: 2}, 2
	}
	path := filepath.Join(home, completionRelPaths[shell])
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return output.ErrorResult{Command: "completion", Message: "cannot create " + filepath.Dir(path) + ": " + err.Error(), Exit: 2}, 2
	}
	if err := os.WriteFile(path, []byte(script), 0o644); err != nil {
		return output.ErrorResult{Command: "completion", Message: "cannot write " + path + ": " + err.Error(), Exit: 2}, 2
	}
	msg := "Installed the " + shell + " completion to " + path + ".\n"
	switch shell {
	case "zsh":
		msg += "\nAdd this line to ~/.zshrc if it is not already there:\n  fpath=(~/.zfunc $fpath)\n"
	case "fish":
		msg += "\nFish loads ~/.config/fish/completions automatically.\n"
	case "powershell":
		msg += "\ndot-source it from your $PROFILE.\n"
	default: // bash
		msg += "\nOpen a new shell and try completion (drift <Tab>). If it does not work, add this line to ~/.bashrc:\n  source " + path + "\n"
	}
	return output.TextResult{Text: msg}, 0
}

// completionRelPaths is the $HOME-relative path of each shell's completion
// directory file (cli.completion_command).
var completionRelPaths = map[string]string{
	"bash":       ".local/share/bash-completion/completions/drift",
	"zsh":        ".zfunc/_drift",
	"fish":       ".config/fish/completions/drift.fish",
	"powershell": ".config/powershell/drift-completion.ps1",
}

// completionScripts maps a shell name to its registration script. Each script
// registers one function that calls `drift complete` with the words on the line
// and writes the result into the shell's candidate variable.
var completionScripts = map[string]string{
	"bash": `_drift_complete() {
  local words=("${COMP_WORDS[@]:0:$COMP_CWORD}")
  local IFS=$'\n'
  COMPREPLY=($(drift complete -- "${words[@]}" "${COMP_WORDS[COMP_CWORD]}"))
}
complete -F _drift_complete drift
`,
	"zsh": `_drift_complete() {
  local -a cands
  cands=(${(f)"$(drift complete -- ${words[1,CURRENT]})"})
  compadd -a cands
}
compdef _drift_complete drift
`,
	"fish": `function __drift_complete
    set -l words (commandline -opc)
    set -l cur (commandline -ct)
    drift complete -- $words $cur
end
complete -c drift -f -a '(__drift_complete)'
`,
	"powershell": `Register-ArgumentCompleter -Native -CommandName drift -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $words = $commandAst.CommandElements | ForEach-Object { $_.ToString() }
    $partial = if ($wordToComplete) { $wordToComplete } else { '' }
    drift complete -- @words $partial | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`,
}

// completionShells returns the supported shells, sorted.
func completionShells() []string {
	out := make([]string, 0, len(completionScripts))
	for s := range completionScripts {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

func (c CompletionCommand) Meta() Meta {
	return Meta{
		Lock:  LockNone,
		Class: ClassReader,
		Name:  "completion",
		Short: "Print the shell-completion registration script",
		Usage: "Usage: drift completion <bash|zsh|fish|powershell>\n\nPrint the registration script for one shell. Source it once to enable\nTab completion for drift. The script calls `drift complete` and inserts\nthe full token, so the tool's own arguments stay exact.",
		Flags: []string{"--install"},
		Args: InputSpec{Args: Tuple{
			Slots: []Slot{{Kind: KindShell, Optional: true}},
		}},
	}
}

// d~end(+ccompletion)
