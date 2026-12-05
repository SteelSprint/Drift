# principles

## friction

Drift intentionally provides no bulk accept. Every drifted edge must be individually reviewed and explicitly resolved. This friction is the core mechanism, not a limitation. A bulk accept would let an LLM blindly mark everything as reviewed without reviewing. The intended workflow (status, inspect, accept one edge at a time) forces attention at each edge. Removing this friction would make drift useless as a spec-code sync tool. See cli.no_bulk_accept for the CLI structural enforcement (one closure per invocation, no --all flag) and cli.accept_friction_block for the runtime rate-limit layer (blocks the 4th accept within any 30-second window unless `--dangerously-override-friction` is passed).

## specs_are_truth

Specs define behavior; code implements specs. When code doesn't match a spec, the code is wrong, not the spec. Validation catches divergence — it is a safety net, not an annoyance. Never weaken a spec or relax validation to accommodate a bug; fix the code. See core.validate for the validation contract.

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
