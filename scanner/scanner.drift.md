# scanner

## spec_discovery

FileScanner selects one entry spec file: `main.drift.md`. When it does not exist, the scan fails with the message "main.drift.md not found in &lt;dir&gt;". The import loader parses each file by the Markdown conventions (see scanner.markdown_module_file). Markdown specs become Spec records from level-two sections. Spec links become spec-spec edges (see scanner.markdown_ref_link), and the canonical content (links replaced by their label text) is hashed with SHA1. Spec records carry a module-qualified ID, Hash, Filepath, and LineNumber, alongside the discovered spec-spec Edges. See principles.language_agnostic.

## marker_discovery

FileScanner walks the project directory for text files (see text_file_detection), finds lines matching the D! id=shortcode range-start and D! id=shortcode range-end pattern, pairs them by ID within the same file, SHA1-hashes the lines between range-start and range-end (exclusive of both marker lines) with other marker declarations blanked, and returns Marker records with ID, Hash, Filepath, LineNumber, and EndLineNumber. See principles.language_agnostic.

## hash_sha1

All hashing uses SHA1 hex-encoded via crypto/sha1 and fmt percent-x formatting. The hash is deterministic across runs for identical content.

## duplicate_spec

Duplicate spec IDs within the same module cause an error with the duplicate ID quoted. See principles.specs_are_truth.

## duplicate_marker

Duplicate marker shortcodes across files cause an error with the duplicate shortcode quoted. See principles.specs_are_truth.

## missing_id

A spec element without an id attribute causes an error. See principles.specs_are_truth.

## text_file_detection

The scanner scans ALL text files for markers — there is no language allowlist. Any file that is not a recognized binary format (checked by extension blocklist) and does not contain null bytes in its first 8KB (checked by content sampling) is treated as a text file and scanned for the D! marker pattern. This makes drift language-agnostic: any file with a comment line containing D! id=... is a valid marker host, regardless of extension. Binary files (images, archives, executables, etc.) are skipped by extension blocklist first (fast path, avoids reading the file) and by null-byte detection as a fallback (catches unknown binary formats). The .drift/ directory and drift ignore patterns also exclude files from scanning. Spec files (*.drift.xml and *.drift.md) are parsed for specs, not markers. Editor and tool backup copies are also skipped: a name that starts with `.#` or ends with `~`, `.bak`, `.orig`, `.swp`, `.swo`, or `.rej` is a transient copy, not a marker host, so a copy of a marked file cannot create a duplicate marker. See principles.language_agnostic for the design commitment.

## specs_wrapper_rejection

If spec elements are nested inside a specs wrapper element under main or module, the scanner returns an error explaining that specs must be direct children of the root element, not inside a specs wrapper. See principles.specs_are_truth.

## spec_id_format

The id attribute in a spec element must not contain a dot. The scanner constructs the fully-qualified spec ID as moduleName + "." + localId. This ensures every qualified spec ID has exactly one dot, separating module from local ID.

## marker_id_format

Marker shortcodes must match the pattern [A-Za-z][A-Za-z0-9_]* (alphanumeric, starting with a letter, no dots or punctuation). This is enforced by the marker regex itself, not post-match validation — lines containing D! id= with an invalid shortcode (e.g. containing a dot) simply do not match and are silently ignored. This avoids false positives on documentation that mentions the marker syntax. Dots are reserved for spec ID qualification, enabling unambiguous disambiguation in CLI commands. See principles.language_agnostic.

## range_markers

Every marker must declare a range-start or range-end suffix as part of the marker line. This is enforced by the marker regex (the suffix is required for a match, not optional) — lines matching D! id=foo without a suffix do not match and are silently ignored. Each range-start with ID X must have a matching range-end with ID X in the same file appearing after the start. Each range-end with ID X must have a matching range-start with ID X in the same file appearing before the end. The scanner reports all unpaired markers at once, not fail-on-first.

## marker_blanking

Before hashing a marker's range, every line within the range that matches the marker pattern has its D! declaration stripped (from D! to end of line), leaving only the comment prefix. This makes markers invisible to each other's hashes, enabling nested and overlapping ranges without interference.

## ref_parsing

processSpecContent extracts &lt;ref spec="…"&gt; edges from a spec's innerxml using a strict regex grammar: the spec attribute must use double quotes and appear as the first attribute, in either self-closing form (&lt;ref spec="X" /&gt;) or paired form (&lt;ref spec="X"&gt;label&lt;/ref&gt;). It returns the canonical content (each ref replaced by its label text, or removed entirely for self-closing refs) plus the list of referenced spec IDs in source order. Duplicate (from, to) pairs within the same spec are deduped at the scanner level so validation never sees them. Malformed &lt;ref&gt; tags — those that open with &lt;ref but fail the strict grammar (e.g. &lt;ref sprc="X"&gt; with a typo in the attribute name, or &lt;ref&gt; without a spec attribute) — cause a scan error. Tags with completely different names (e.g. &lt;red spec="X"&gt;) are parsed as unknown XML elements and do NOT trigger the malformed-ref check. Refs to nonexistent spec IDs do NOT error here — they surface as TodoBrokenEdge drift items. See [glossary.ref](../glossary.drift.md#ref) for the formal definition of a ref and principles.specs_are_truth.

## spec_content_read

Overview: ReadSpecContent reads a .drift.xml file and returns the trimmed inner text of the &lt;spec&gt; element whose id attribute matches the local part (post-dot suffix) of a fully-qualified spec ID. Used by drift status -vv, drift show, drift list --verbose, and writeBaseline to read or seed baseline content snapshots.

Defined terms:
  specID    — fully-qualified spec ID (e.g. "core.validate"); the local part is the substring after the first dot
  localID   — the local part of specID (e.g. "validate")

Requirements:
  R1. ReadSpecContent(filepath, specID) MUST return an error if specID does not contain a dot.
  R2. ReadSpecContent MUST parse the file according to its extension: XML for *.drift.xml, Markdown sections for *.drift.md (see scanner.markdown_content_read).
  R3. ReadSpecContent MUST return the trimmed inner content of the matched spec element. Trimming removes leading and trailing whitespace.
  R4. If no matching spec element exists in the file, ReadSpecContent MUST return an error naming the specID and filepath.
  R5. ReadSpecContent MUST NOT strip &lt;ref&gt; tags from the returned content. Refs are stripped only for canonical hashing (see scanner.spec_discovery); display content preserves them verbatim.

See also: scanner.spec_discovery, build.show_result, pinstore.baselines.

## marker_content_read

Overview: ReadMarkerContent reads a code file and returns the lines between a marker's start declaration and end declaration, by the 2.0 hash rule (see lines.hash_rule). Used by drift status -vv, drift show, drift list --verbose, and writeBaseline.

Defined terms:
  startLine — the line number (1-indexed) of the first line of the region: the line after the ")" of the start declaration
  endLine   — the line number (1-indexed) of the end declaration
  half-open range — [startLine, endLine-1]; excludes both declarations

Requirements:
  R1. ReadMarkerContent(filepath, startLine, endLine) MUST return the lines in the half-open range [startLine, endLine-1], 1-indexed.
  R2. On every Drift line within the range (a line of any declaration, nested or ignore), the text from the sigil to the end of the line MUST be dropped and the text before the sigil preserved. The result MUST equal the hashed region text of the scanner. A declaration error in the file MUST be returned as an error.
  R3. If the range extends past the end of the file, ReadMarkerContent MUST return only the available lines without error.
  R4. The returned content MUST end with a trailing newline when at least one line is returned; an empty result MUST be the empty string (no trailing newline).
  R5. The start and end declarations of the marker itself are excluded by the half-open range definition.

See also: scanner.marker_discovery, scanner.range_markers, scanner.marker_blanking, build.show_result.

## scanner_interface

ScanResult{Specs, Markers, Edges, FilesWalked} is the in-memory shape returned by a scan. The Scanner interface exposes Scan() (returning a ScanResult) and Dir() (returning the project root passed at construction). FileScanner is the production implementation: NewFileScanner(dir) constructs one rooted at dir; Dir() returns the stored directory unchanged. The scanner package is the sole producer of ScanResult values; the orchestrator consumes them and never constructs specs, markers, or edges directly. See scanner.scan_orchestration for the per-scan entry point and scanner.files_walked for the FilesWalked field.

## files_walked

Every marker-walk file is recorded. ScanResult.FilesWalked lists, as slash-normalized paths relative to the project root and sorted lexicographically, every text file the marker walk visits — the same set marker discovery scans: text files (per text_file_detection) that are not ignored by drift.ignore, not inside the .drift/ directory, and not spec files (*.drift.xml or *.drift.md). Files without markers are included (they are part of the coverage denominator). Backups that text_file_detection skips are not walked. The walk also skips every directory named .drift at any depth, independent of user ignore patterns — drift's own state directory is never a marker host. FilesWalked is deterministic across runs for an identical tree. Consumers use it as the denominator for coverage statistics (see orchestrator.coverage_report). See scanner.marker_discovery, scanner.text_file_detection, scanner.ignore_file.

## scan_orchestration

FileScanner.Scan() is the top-level entry point for a single scan. It runs three phases in order, returning the first error encountered: (1) loadDriftIgnore(s.dir) reads drift.ignore (missing file is acceptable and yields an empty matcher); (2) s.scanSpecs() selects the entry spec file and walks imports from it (see scanner.spec_discovery), returning specs and spec-spec edges; (3) s.scanMarkers(ignore) walks the directory tree for text files (subject to drift.ignore and text_file_detection) and returns markers plus the walked-file list. On success it returns a ScanResult containing all four slices (Specs, Markers, Edges, FilesWalked). The drift.ignore patterns affect only marker discovery, never spec discovery — spec files are always reached via the import chain rooted at the entry spec file. The result also carries the unimported-spec-file list per [scanner.unimported_spec_files](#unimported_spec_files). See scanner.spec_discovery, scanner.marker_discovery, scanner.ignore_file.

## spec_xml_types

specFileXML, importElem, and specElem are the encoding/xml decoders for .drift.xml files. specFileXML accepts either a &lt;main&gt; root (the implicit "main" module) or a &lt;module name="X"&gt; root (a named module); the discriminator is the XMLName.Local field. Imports is the list of &lt;import path="…"&gt; children. Specs is the list of &lt;spec&gt; children (parsed via the ,innerxml mode so ref tags are preserved for processSpecContent). Wrapped is a sentinel list that captures &lt;spec&gt; elements wrongly nested under a &lt;specs&gt; wrapper — populating it triggers the specs_wrapper_rejection error. specElem.Attr captures all attributes via ,any,attr so the id attribute is found by name (not by struct tag), letting other attributes be present without breaking the parser. See scanner.spec_discovery, scanner.specs_wrapper_rejection, scanner.spec_id_format.

## unimported_spec_files

ScanResult.UnimportedSpecFiles lists the spec files (`*.drift.md`) that exist on disk (inside the scan root, subject to drift.ignore and the .drift/ exclusion) but were NOT loaded through the import chain rooted at the entry spec file. Paths are slash-normalized, relative to the project root, sorted lexicographically. The unimported files' specs are not scanned — their content is invisible to every drift command. Detection is informational only: it never fails the scan and never changes exit codes. `drift status` lists each file on its own line, and `drift check` fails on it (see cli.status_and_check). See scanner.spec_discovery, scanner.import_loader.

## import_loader

importLoader follows the import chain starting at the selected entry file, parsing each file by extension: XML files with encoding/xml, Markdown files with the Markdown parser (see scanner.markdown_module_file). It accumulates specs and edges, and recursively loads imports (XML &lt;import path="…"&gt; and Markdown Imports sections). Markdown refs are deferred until every module name is known, then resolved to module-qualified IDs; a ref to a file outside the graph keeps its unqualified target and becomes a broken edge. It enforces four invariants per load call: (1) CYCLE DETECTION — a file appearing on the active visitStack (the chain currently being descended) returns an error naming the cycle as "a → b → a"; (2) VISITED-SET DEDUP — a file already fully loaded (but not on the active stack) is silently skipped on re-encounter, so a diamond import graph is harmless; (3) MODULE-NAME UNIQUENESS — two files declaring the same module name attribute return an error naming both files; (4) ROOT ELEMENT — the root XML element MUST be &lt;main&gt; or &lt;module&gt;; anything else is an error. Each load call pushes the absolute path onto visitStack on entry and pops it on exit (defer), so the stack mirrors the recursion depth. Spec and edge accumulation crosses import boundaries: imported specs and edges are appended to the caller's slices. See scanner.spec_discovery, scanner.specs_wrapper_rejection.

## marker_pairing

parseMarkerFile reads a single text file and returns its markers in two passes. PASS 1 (declaration collection): scan every line in order; respect ignore-span directives (skip lines inside an active span; validate pairing/nesting per scanner.ignore_span); collect each D! id=shortcode range-start|range-end line into a rawMarkerDecl record carrying id, suffix, line (1-indexed), and index (0-indexed). PASS 2 (pairing validation, all-at-once): build starts and ends maps keyed by id; reject duplicate range-start or range-end for the same id; for each id in starts, require a matching entry in ends with end.line &gt; start.line; for each id in ends, require a matching entry in starts. ALL pairing errors for the file are collected and reported in one error (joined by newlines) — the scanner never fails on the first unpaired marker. After validation, hashing happens per scanner.marker_blanking. See scanner.range_markers, scanner.ignore_span, scanner.marker_blanking.

## ignore_file

loadDriftIgnore reads drift.ignore at the project root (a missing file yields an empty matcher — no patterns, no error). Each non-empty, non-comment line (lines starting with # are comments) is parsed into an ignorePattern: a trailing slash marks the pattern dirOnly (matches directories only); a slash anywhere else marks hasSlash (matches against the full relative path instead of just the basename). driftIgnore.matches(relPath, isDir) evaluates relPath (slash-normalized) against each pattern in source order and returns true on the first match. Patterns use filepath.Match semantics (.gitignore-style globs). A dirOnly pattern skipped for a non-dir entry; a hasSlash pattern that doesn't match exactly may still match a directory by prefix (relpath startsWith pattern+"/"). Markers under a matched path are skipped entirely; specs are never affected (spec files are reached via the import chain, not the directory walk). See scanner.scan_orchestration, scanner.marker_discovery.

## ignore_span

Overview: An ignore-span directive suppresses marker detection for a
contiguous span of lines within a single file. This lets documentation
about drift markers include example marker syntax (e.g. in code fences,
tutorials, or reference docs) without the scanner treating the examples
as real markers.

Defined terms:
  ignore-span directive — a pair of lines matching
    `D! instruction=ignore-span-start` and `D! instruction=ignore-span-end`
    that bracket a region in which the markerPattern is not applied

Requirements:
  R1. The scanner MUST recognize the directives
      `D! instruction=ignore-span-start` and
      `D! instruction=ignore-span-end` as a span boundary pair. The
      directive pattern is `D!\s+instruction=(ignore-span-start|ignore-span-end)`.
  R2. Lines between an ignore-span-start and its matching ignore-span-end
      (exclusive of both directive lines) MUST NOT be scanned for markers.
      Any `D! id=... range-start` or `D! id=... range-end` lines in the
      span are silently skipped — they do not produce markers and do not
      count toward the duplicate-marker or unpaired-marker checks.
  R3. Ignore-spans MUST NOT nest. A second ignore-span-start before the
      matching ignore-span-end is an error: "ignore-span-start inside an
      active ignore-span". The scanner reports the line number of the
      offending directive.
  R4. An ignore-span-end without a matching ignore-span-start is an error:
      "ignore-span-end without a matching ignore-span-start".
  R5. An ignore-span-start without a matching ignore-span-end is an error:
      "ignore-span-start without a matching ignore-span-end".
  R6. Ignore-span directives MUST NOT themselves be treated as markers.
      They are not paired by ID, not hashed, and not linked to specs.
  R7. Ignore-spans are file-local. A span opened in one file does not
      affect any other file. The scanner processes each file independently.
  R8. Ignore-span directives MUST be recognized in any text file that the
      scanner scans for markers (subject to the same text_file_detection
      rules). They are NOT recognized in .drift.xml spec files (those are
      parsed for specs, not markers).
  R9. The directive pattern and the marker pattern are mutually exclusive:
      `D!\s+id=` matches markers; `D!\s+instruction=` matches directives.
      A single line cannot match both.

See also: scanner.marker_discovery, scanner.range_markers, principles.language_agnostic.
