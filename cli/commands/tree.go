package commands

import (
	"strconv"

	"drift/cli/output"
	"drift/ref"
)

// d~start(+ctree, :cli.tree_command, :cli.command_meta)

// TreeCommand implements `drift tree <hash | :module | :module.spec | +marker>`.
type TreeCommand struct{}

func (c TreeCommand) Run(ctx Context) (output.Result, int) {
	state, err := ctx.Orch.Todo(ctx.Sess)
	if err != nil {
		return output.ErrorResult{Command: "tree", Message: err.Error(), Exit: 2}, 2
	}
	if ctx.Input.Len() == 0 {
		return output.ErrorResult{Command: "tree", Message: "tree needs a closure hash or a reference. Run `drift status` to list the open closures.", Exit: 2}, 2
	}
	arg := ctx.Input.Raw(0)
	var hash string
	var r ref.Ref
	isHash := ctx.Input.Kind(0) == KindHash
	if isHash {
		hash, err = ref.ParseHash(ctx.Input.Hash(0))
		if err != nil {
			return output.ErrorResult{Command: "tree", Message: err.Error(), Exit: 2}, 2
		}
	} else {
		r = ctx.Input.Ref(0)
	}
	depth := -1 // unlimited
	if v := ctx.FlagValue("--depth"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return output.ErrorResult{Command: "tree", Message: "invalid --depth " + v + ": use a non-negative integer.", Exit: 2}, 2
		}
		depth = n
	}
	root, edges, err := output.BuildTree(state, hash, r, ctx.Verbosity, depth)
	if err != nil {
		return output.ErrorResult{Command: "tree", Message: err.Error(), Exit: 2}, 2
	}
	return output.TreeResult{Root: root, Edges: edges, Arg: arg, IsHash: isHash, Verbosity: ctx.Verbosity}, 0
}


func (c TreeCommand) Meta() Meta {
	return Meta{
		Lock:  LockRequire,
		Class: ClassReader,
		Name:  "tree",
		Short: "Draw the citation tree of a closure or a node",
		Usage: "Usage:\n  drift tree <hash>              The closure, rooted at its seed\n  drift tree :module             A module and its specs\n  drift tree :module.spec        A spec, then the nodes that cite it\n  drift tree +marker             A marker, the specs it links, then their citers\n\nFlags: -v, -vv, -vvv set the detail: -vv adds the open closure hashes,\n-vvv the file and line. The default is -v.\n  --depth N caps the tree at N levels below the root; 0 prints the root alone.\nAn unknown hash or reference is an error (exit 2).",
		Flags:      []string{"-v", "-vv", "-vvv", "--depth"},
		ValueFlags: []string{"--depth"},
		Args: InputSpec{Args: Tuple{Slots: []Slot{{
			OneOf:    []ArgumentKind{KindHash, KindModule, KindSpec, KindMarker},
			Optional: true,
		}}}},
	}
}
// d~end(+ctree)
