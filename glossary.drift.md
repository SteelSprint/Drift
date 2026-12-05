# glossary

## spec

Spec: a unit of intended behavior. A spec is an XML element of the form &lt;spec id="module.localid"&gt;description&lt;/spec&gt; residing in a *.drift.xml module file. The spec ID has exactly one dot separating the module name from the local ID (e.g. "fileio.session"). Spec content is hashed canonically with &lt;ref&gt; tags stripped (see scanner.spec_discovery). Specs are the truth side of the spec/code duality — they describe what the code should do. See principles.specs_are_truth.

## marker

Marker: a code region tagged with drift range markers. A marker is a pair of code lines "// D! id=&lt;shortcode&gt; range-start" and "// D! id=&lt;shortcode&gt; range-end" wrapping the implementing region. The shortcode contains no dot. The scanner hashes the lines between the markers (see scanner.marker_discovery, scanner.range_markers). Markers are the implementation side of the spec/code duality. Markers cannot be cited (see model.provenance A2).

## session

Session: an opaque value of type *fileio.Session returned by fileio.Begin (state commands; requires an initialized project) or fileio.BeginCreate (the init path; creates .drift/). A Session is the exclusive owner of the advisory lock on .drift/state.lock for the duration of a CLI invocation (see fileio.session). All reads and writes to .drift/ files MUST route through a Session.

## baseline

Baseline: the last-reviewed state of the drift citation graph, persisted in .drift/state.xml. Concretely: the set of specs (with hashes), markers (with hashes), and edges at the time of the most recent drift accept. Baseline content snapshots are stored separately in .drift/baselines.bin. A baseline hash that matches the current scan hash means "this node has not changed since last review."

## scan

Scan: the current state of specs, markers, and edges discovered by scanning the workspace files (*.drift.md for specs/links; *.go and other text files for markers). A scan is computed fresh on every drift status invocation. The comparison of baseline against scan produces drift events. See scanner.spec_discovery, scanner.marker_discovery.

## edge

Edge: a directed relationship &lt;From, To&gt; between two nodes (specs or markers). The From endpoint stores the edge (is the citer); the To endpoint is the target (is the cited). Two establishment kinds: marker→spec (written as a link in the start declaration of the marker) and spec→spec (auto-parsed from &lt;ref&gt; tags in spec text). Both share the same Edge type; the storage and drift semantics are identical (see model.provenance "THE UNIFIED EDGE").

## ref

Ref: an XML element &lt;ref spec="module.localid"&gt;label&lt;/ref&gt; appearing inside a spec element's content. The scanner parses refs into spec→spec edges. The label text is preserved in the canonical hash; the &lt;ref&gt; tag itself is stripped before hashing so renaming the referenced spec ID does not invalidate the referrer's hash. See scanner.ref_parsing.

## closure

Closure: a per-seed drift set computed by core.DeriveClosures. Each closure contains exactly one seed, the transitive citer chain reachable from that seed via incoming edges, and any edges among those nodes. Closures are strictly disjoint across seeds. Closure identity is the first 8 hex characters of SHA1(sorted node IDs + sorted undirected edge keys). Closures are ephemeral — they exist only for the current drift todo run. See core.provenance_closure.

## seed

Seed: the node where a drift event originates. For NODE_CHANGED / NODE_ADDED / NODE_REMOVED on node N, the seed is N itself (the changed node). For EDGE_ADDED or EDGE_REMOVED on edge (F, T), the seed is F (the From endpoint). The seed is the starting point for closure BFS: the closure walks the citer chain (incoming edges) from the seed to fixpoint. Reset operates per-seed; non-seed citers in the same closure are not modified by accept (see model.provenance RESOLUTION).

## citer

Citer: the From endpoint of an edge — the node that stores the edge. If spec A contains &lt;ref spec="B"/&gt;, A is the citer and B is the cited. Drift propagates in the citer direction: when the cited changes, the citer is suspect (see model.provenance A3). A non-seed citer that cites multiple drifted specs appears in each spec's closure independently.

## llm_talk

LLM talk: prose that is grammatical and confident but says nothing, because it uses the shape of writing in place of its content. It has four tells. First, an activity noun stands where a thing is meant, so "coauthor pass" and "alignment check" name a process and not a result. Second, a time reference carries no information, as in "this round" or "at this point". Third, a phrase sounds precise and resolves to nothing, so the reader learns its meaning only by reading past it. Fourth, the sentence refers to the writing or the author rather than the subject, as in "as discussed above". A reader meets LLM talk with the reaction that a sentence is vague and ambiguous, and cannot say what it means. Draining it is a writing rule with a test: a reader must be able to predict what a label introduces, and a sentence must carry a claim. See principles.labels_describe_content and principles.spec_writing.
