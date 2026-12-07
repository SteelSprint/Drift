# principles

## friction

Drift intentionally provides no bulk accept. Every drifted edge must be individually reviewed and explicitly resolved. This friction is the core mechanism, not a limitation. A bulk accept would let an LLM blindly mark everything as reviewed without reviewing. The intended workflow (status, inspect, accept one edge at a time) forces attention at each edge. Removing this friction would make drift useless as a spec-code sync tool. See cli.no_bulk_accept for the CLI structural enforcement (one closure per invocation, no --all flag) and cli.accept_friction_block for the runtime rate-limit layer (blocks a rapid burst of accepts unless `--dangerously-override-friction` is passed). The rate limit states its rule in its spec, not in its error message: a message that names the count and the window turns the guard into the goal, so the reader paces the guard and skips the review. See state_the_goal.

## state_the_goal

A guide states the goal the reader should pursue; it does not advertise the
guards that enforce the goal. A reader optimizes for the goal the guide names,
so a guide that names a rate limit or a delay turns the guard into the goal:
the reader satisfies the guard and skips the work. A guide that names the
review makes the review the goal, and the guard stays a backstop that fires
only when the work is skipped. The guard is honest in the spec and in the
refusal it emits, and it is silent in the guide. A bypass flag lives in a
command's help, where a maintainer looks, and never in the guide, where a
reader looks for the goal.

## specs_are_truth

Specs define behavior and the code implements them. When code does not match a
spec, the code is wrong, and the spec is right until a human deliberately
changes it. Validation is the safety net that catches the divergence, so no one
weakens a spec to quiet a failing test; the code is fixed instead. The authority
belongs to the spec, and the spec-and-code relationship cites this spec to
settle how far that authority reaches.

## language_agnostic

Drift works for any text file in any language. The scanner never assumes what you're writing — no extension allowlist, no language-specific logic. Any file that isn't binary (by extension blocklist or null-byte detection) is a valid marker host. This is a design commitment, not a feature: drift must never assume what you're writing. See scanner.text_file_detection for the mechanism.

## self_hosting

Drift dogfoods itself: it tracks its own specs and markers. drift check must pass before any commit — this is a hard gate, not a suggestion. The project is its own primary test case: if drift can't track itself correctly, it can't track anything. A bug that breaks drift check on drift's own codebase blocks all other work until fixed. Bug fixes follow [red-before-green](#red_before_green): reproduce with a failing test before fixing.

## red_before_green

Reproduce bugs with a failing test before fixing code. Write the test that triggers the bug, confirm it fails for the right reason, then fix the code and confirm the test passes. The failing test is proof you understand the bug before you touch the fix. Never fix a bug without first writing the test that reproduces it.

## no_read_side_effects

Reads never write. A command that does not mutate state MUST NOT mutate the filesystem: it MUST NOT create directories, create files, or take locks that leave artifacts behind. The presence of .drift/ is a true signal that a project is initialized — read-only invocations (bare `drift`, help, skill, unknown commands, uninitialized-project refusals) MUST leave no trace, on any terminal and in any working directory. When a state command runs in an uninitialized folder (a common wrong-folder mistake), drift fails loud with "run 'drift init' first" instead of silently littering the folder. State creation has exactly one door: `drift init` (plus Session.Write for files inside an existing .drift/). Theme resolution is the read that most tempted a violation — it runs on every invocation before dispatch and only decides colors; it reads with plain file reads, never a Session. Mechanism specs that cite this principle: cli.dispatch_lock_modes (dispatch lock modes), fileio.session (Begin/BeginCreate), output.custom_theme (plain theme reads). See also principles.friction.

## pinned_dependencies

Drift has exactly two external dependencies: golang.org/x/sys (cross-platform file locking in internal/fileio/) and github.com/yuin/goldmark/v2 (CommonMark parsing for Markdown specs). Every dependency is a supply-chain risk, so the set is kept as small as possible. Each dependency is pinned to an exact version in go.mod, and go.sum records its checksum. Adding a dependency, removing one, or changing a version requires owner approval.

## portable_binary

The release builds a static binary for cross-platform targets with CGO_ENABLED=0 and -trimpath. Install is a one-liner (curl|bash on Unix, irm|iex on Windows) with safety hardening: atomic install, strict checksum verification, no auto-run of unverified binaries, safe tar extraction, path validation. Adoption friction for users is minimized; the installer is held to a high safety bar.

## platform_neutral_specs

A spec states behavior once, for every supported platform. The supported platforms are Linux, macOS, and Windows; see ci.test_matrix for the test matrix and scripts/release.sh for the build targets. Do not write a spec in the words of one platform. A mechanism may differ by platform, but the invariant must be the same on each. When a rule names an operating-system mechanism, it names every major platform and shows that each one meets the same invariant. A platform that cannot meet an invariant is a defect, not a variation. Code that differs by platform lives behind a build tag, in the smallest possible file. A test that pins the behavior runs on every platform in the matrix. A test must not skip a platform to hide a difference; a missing or incapable shell is a failure, not a skip. Mechanism specs that follow this principle: fileio.locking, fileio.session, fileio.platform_syscalls. See also principles.portable_binary.

## intent

The intent is what the human wants the software to achieve. It is intangible:
it lives in the human's mind, so it cannot be observed directly, and no artifact
holds it whole. Every artifact is an approximation of it. The spec and the code
are two such approximations, and the spec records the intent as it stands.

Because the intent is intangible, it is also fallible. It depends on what the
human believes and desires now, and belief and desire change over time. When
they change, the intent changes with them, and the artifacts follow: review
captures the shift in the spec and in the code together, and the spec records
the intent as it then stands, as
[every spec does](./writing/writing.drift.md#specs_describe_current_state).

## contract

A *contract* is a precise expression of part of the [intent](#intent). It fixes
an invariant that something else can rely on and that a reader can check. When
the contract describes running behavior, it fixes the inputs a component
accepts, the outputs it produces, and the guarantees its callers depend on. When
the contract describes an artifact instead, it fixes the shape that artifact
must have, such as the sections a spec must carry or the link a marker must name.

A contract is not necessarily a code concept: it constrains whatever the intent
requires, whether that is the code, when the intent concerns running behavior,
or the specs themselves, when the intent concerns their shape. What makes a
statement a contract is not what it constrains, but that the statement is
precise enough to check and that other work can rely on it.

## relationship_between_spec_and_code

A spec and its code stand in tension, and the tension is useful. The spec
precisely expresses the [intent](#intent) and the [contract](#contract), and the
code is the concrete mechanism that makes the intent concrete. The contract is
the part of the intent the spec states in a form a reader can check; the intent
is the whole idea behind it.

The relationship runs in both directions. The spec tells the code what to do,
and the code is the concrete mechanism that realizes the intent. But the code
also carries intent-signal the spec never captured, so reading the code can
reveal what the spec left out. Code can inform the spec, but it never overrules
it: when a code change reveals an intent the spec missed, that is a prompt for
a human to revise the spec, and the revision is what makes the intent official.
Until then the spec states the intended behavior, and the code is what gets
corrected, because [specs are the authority](#specs_are_truth).

When [writing a spec](./writing/writing.drift.md#spec_writing), it is possible
to specify too much or too little.

- Overspecify, and the spec stops describing intent and starts describing
  fine-grained behaviour in a form that duplicates the code. The detail is not
  the fault in itself — a spec may describe behaviour in precise and rigorous
  English that a human can still read — the fault is the redundancy. Once the
  spec is a second copy of the code, the design lives in two places and the
  spec no longer says why.
- Underspecify, and the writer has to fill the gaps, and with an LLM writer
  that filling is subjective. The code can then fail to follow the human's
  intent, and once the conversation ends the intent is gone. Drift exists to
  hold the intent as memory across that gap, a consequence of
  [human oversight](#human_oversight_ai_implementer). Remove the signal, and
  each implementation is subjective and inconsistent with the others, so the
  codebase drifts apart.

A useful spec holds the tension: rigorous about the intent and the contract,
and deliberately silent about the mechanism it does not need to specify.

## link_notation

The notation makes the edge. A link counts only when it appears in the notation
that its edge kind allows, and each edge kind has exactly one home. A marker
links to a spec as a link parameter in its start declaration, and nowhere else
in the file. A spec links to another spec in its prose, and nowhere in the code.
A link written outside its notation carries no edge, so the scanner never sees
it, and the reader who expects it to count is misled.

The reason is that the notation and the graph are the same fact: an edge exists
because the link is in the form the parser reads. So each edge kind states its
one notation here, and every surface that carries a link points to this rule
rather than repeating it. Comments stay local and sparse, reserved for code that
is hard to read, because the marker already states which specs the code
implements and a second statement of that fact can only disagree with it.

## human_reader_ai_writer

Code and specs serve two readers at once. A human reads to grasp meaning
quickly, so names and structure must carry the semantics without explanation.
An AI writer needs defined and unambiguous concepts, so it cannot fill a gap
with a guess. Design for both at once: legible for the human, rigid for the AI.

## right_sized_abstraction

A design meets complexity, and complexity is the only thing that earns an
abstraction. An abstraction that arrives before its complexity costs the reader
now and pays nothing later, because it answers a question that nothing has asked
yet. So the design takes its shape from the code as it stands, and a need that
has not appeared is a need the design does not yet meet.

## ai_writer_safety

The writer is always an AI, and an AI mistake can be costly, so the design
defends itself in depth. The compiler, the fail-closed default, and the test are
the three mechanisms that catch a mistake without a human in the loop, and each
one catches what the others miss. A wrong change must fail loudly, because a
silent one is the mistake that reaches production. Where two designs are
possible, prefer the one where the unsafe path cannot be reached over the one
where the writer must remember to avoid it.

## workflow_neutral

Drift does not prescribe a workflow. A human-in-the-loop workflow and a fully
autonomous workflow are both valid uses of Drift. Drift reports closures,
diffs, and review tokens. It does not decide who reviews a closure, how often a
review happens, or whether a person is present. A message that tells a reader to
ask a person imposes a manual workflow on a user who chose an autonomous one,
and a message that assumes autonomy imposes it on a user who chose to stay in
the loop. Both are defects.

So the tool states the goal and the evidence, and the operator chooses the
workflow around the goal. The goal is one rule: a closure is reviewed before it
is accepted. A loop is one valid way to reach that goal, when each pass reads
its closure first. The review gate and the friction block pace the accept inside
that goal. They do not require a person, and they do not forbid a loop.

Mechanism specs that cite this principle: cli.accept_review_gate (the timing
refusal), cli.accept_friction_block (the rate-limit refusal), cli.skill (the
guide's loop wording). See also human_oversight_ai_implementer and state_the_goal.

## human_oversight_ai_implementer

A human states intent and guides direction. The AI encodes it. A human cannot
judge a principle alone; the human depends on the AI to explain the principle
and its impact. So the AI must explain before it encodes, and the human steers.
Specs are like code: readable for a human, and easy for an AI to write,
implement against, and modify.


