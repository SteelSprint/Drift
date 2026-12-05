package commands

import (
	"sort"
	"strings"

	"drift/cli/output"
)

// d~start(+ccompletion, :cli.completion_command)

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
			Message: "usage: drift completion <shell>, where <shell> is " + strings.Join(completionShells(), ", ") + ".",
			Exit:    2,
		}, 2
	}
	return output.TextResult{Text: script}, 0
}

// d~end(+ccompletion)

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
		Flags: nil,
		Args: InputSpec{Args: Tuple{
			Slots: []Slot{{Kind: KindShell, Optional: true}},
		}},
	}
}
