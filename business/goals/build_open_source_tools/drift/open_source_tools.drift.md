# open_source_tools_drift

## purpose

Drift is a Markdown synchronization tool for spec-driven development. It pairs a Markdown spec with the code that claims to implement it, hashes both sides, and fails the build while either side has moved since a person last accepted the pair. The signal is narrow on purpose: Drift cannot read the spec, so it reports a change rather than a divergence, and the decision about which side is wrong stays with the reader. That division keeps the mechanism deterministic, because a tool that judged agreement would have to read English and guess, while a tool that reports change is cheap and never wrong about what moved. The pair serves [the spec](../../../../principles.drift.md#specs_are_truth) as its authority, not the code.

The audience is a team that writes specs in Markdown and lets an agent implement them. The name states the workflow as spec-driven development and the mechanism as synchronization, because the two sides reach agreement through a review rather than through an edit that Drift makes. The tool is one of the [open source tools](../../goals.drift.md#build_open_source_tools) that goal calls for.

## spec_code_sync_model

STUB. The methodology drift implements and demonstrates: specifications live as plain XML; code regions are wrapped by D! id=... range-start/range-end comment markers; specs and markers are linked; drift detects when either side changes and forces per-edge review before resolution. See [drift's purpose](#purpose) and [friction-as-feature](../../../../principles.drift.md#friction).

## developer_persona

STUB. The interactive human developer using drift at a terminal: writes specs, places markers, runs `drift status`, reads `drift status <hash>` output, resolves edges one at a time with `drift accept`. Needs legible, scannable terminal output — color-coded status, clear diff presentation, low-friction review. See [drift's purpose](#purpose).

## ci_persona

STUB. CI/automation pipelines consuming drift as a quality gate: invoke `drift check` for its exit code (0=clean, 1=drift, 2=error), parse output, integrate with build systems. Needs reliable exit codes, stable output format, pipe-safe behavior (no ANSI escapes when redirected). See [drift's purpose](#purpose).

## llm_agent_persona

STUB. LLM coding agents consuming drift to self-verify against specs before claiming "done." Instead of trusting "tests passed," an agent runs `drift status` to confirm every spec is still satisfied by the code it modified. Needs structured, parseable output — JSON, not regex over human prose. This is the concrete instance of the explore_and_discover goal: a new development workflow that LLMs enable. See [drift's purpose](#purpose) and [exploring new workflows LLMs enable](../../goals.drift.md#explore_and_discover).

## dual_audience_constraint

STUB. Drift's output must serve both human audiences (developer_persona, ci_persona) and machine audiences (llm_agent_persona, ci_persona) from a single codebase, without forcing one to accommodate the other. Each command's output must be available in modes appropriate to each audience: color for interactive terminals, plain for pipes and redirected output, JSON for programmatic consumption. This constraint is the parent commitment that output_intent.* specs break down into specific modes. Synthesizes [developer_persona](#developer_persona), [ci_persona](#ci_persona), and [llm_agent_persona](#llm_agent_persona).
