# ci

## test_matrix

The `test` workflow (`.github/workflows/test.yml`) runs on every push and every pull request. It runs on Linux, Windows, and macOS. A failure on one platform does not stop the other platforms. Each platform runs `go vet ./...` and the full test suite with `-count=1`. Linux and macOS run the tests with the race detector. Windows runs the tests without the race detector.

## release_on_tag

The `release` workflow (`.github/workflows/release.yml`) runs when a tag that matches `v*.*.*` is pushed. It builds all release targets with `scripts/release.sh`, and it gives the tag name as the version. Then it publishes a GitHub Release for the tag with the archives and `checksums.txt`, and with generated notes. If a release for the tag already exists, the workflow deletes that release and the tag first.

## release_snapshot

The `release` workflow can also be started by hand. A manual run builds with `scripts/release.sh snapshot`. It does not publish a GitHub Release. It uploads the archives and `checksums.txt` as the `drift-snapshot` artifact, and keeps them for 7 days.

## local_tooling

The repository's own build and install tooling, outside the CI workflows.

The `Makefile` has `build-bin` (compile `./drift`; it stages the prior binary
and promotes it to `bak/drift-<UTC>` only on success) and `gate` (run
`./drift check` as the spec-drift gate). `build` runs both. A `drift check`
exit 1 fails the build.

`scripts/install.sh` (POSIX) and `scripts/install.ps1` (PowerShell) install a
release binary to `~/.local/bin/drift` (or `$DESTDIR/drift`). They resolve a
version (`DRIFT_VERSION`, else the latest release), download the archive for
the host, verify it against `checksums.txt`, and print a PATH hint when the
install location is not on `$PATH`.

`scripts/release.sh` builds the release archives for the CI workflows; see
[release_on_tag](#release_on_tag).

## manual_build

The `build` workflow (`.github/workflows/build.yml`) runs only when it is started by hand. It can run on any branch. It runs the same build as [ci.release_on_tag](#release_on_tag): `scripts/release.sh`, with the version `snapshot`. It never publishes. It does not create a GitHub Release, and it does not upload artifacts. Its token can only read the repository contents.
