# apply

## config

`drift apply` reads `drift.json` at the project root. The file has three arrays of strings: `patcher`, `build`, and `test`. Each array is a command and its arguments; a shell is not used. All three are required.

The commands run with the project root as their working directory. `patcher` receives the apply plan as JSON on stdin. `build` and `test` receive no stdin.

## loop

`drift apply` requires every marker to be linked. It runs `drift todo` first.

When no closures exist, apply does nothing and exits 0. It does not run the patcher, build, or test.

Otherwise it builds a plan, runs the patcher, then `build`, then `test`, in that order. It resolves the closures that existed before the patch only after the build and test both exit 0. If any step fails, apply exits non-zero and resolves nothing.

After resolving, apply runs `drift todo` again. Remaining closures are an error: the patch did not settle the graph.

The build and test gate is the review for apply. Apply resolves closures without the manual `drift reset` review; a red build or test is the stop.

## patcher_protocol

The patcher reads JSON from stdin:

```json
{
  "closures": [
    {
      "hash": "a1b2c3d4",
      "seeds": ["module.spec"],
      "nodes": [
        {"id": "module.spec", "kind": "spec", "file": "src/main.drift.md", "startLine": 0, "endLine": 0, "content": "..."},
        {"id": "marker_id", "kind": "marker", "file": "src/main.go", "startLine": 3, "endLine": 5, "content": "..."}
      ]
    }
  ]
}
```

For a spec node, `content` is the raw spec text. For a marker node, `startLine` is the 1-based range-start line, `endLine` is the 1-based range-end line, and `content` is the region text. The patcher must write only the regions it owns and must not change marker lines or spec files. It exits 0 on success.

See also: apply.config, apply.loop, apply.patcher_protocol.
