# thesis

## conceptual_core

THESIS — This document describes the problem of drift, and the design that makes it tractable.

THE MEANING OF DRIFT. Drift is what happens when a spec and the code that implements it disagree with each other. A spec says what the code should do. The code does what it does. But when the spec describes behavior the code no longer has, or the code does something the spec never claimed: that is drift.

The problem with drift is that it multiplies. For example, consider a codebase that is in pristine state. The spec and the code match each other precisely. Then someone edits a spec. Every piece of code that implements that spec is now possibly drifted. Every other spec that depends on the edited spec, either implicitly or explicitly, is also possibly in conflict with it. The person fixes some of the code and updates some of the other specs. But, no matter how thorough the person is, the fixes themselves introduce changes which could trigger more drift on everything they touch. We realize that drift grows faster than it shrinks. Without a systematic way to track it, drift eventually takes over the codebase. The spec and the code no longer agree, there are internal errors and omissions in the specs themselves, and the project is in a state of semantic chaos.

THE PROBLEM. How do we keep specs and code in sync across a real codebase?

Two simple answers fail.

Let's say we write code using something like Cucumber/Gherkin. Writing specs in a deterministic subset of English lets code check alignment mechanically. But deterministic code cannot understand real English. A spec should have the full expressiveness of language: English, other human languages, mathematical notation when useful. Forcing specs into a structured subset destroys what makes specs valuable.

On the other hand, let's say we we write code in Markdown files and use an LLM to check for internal contradictions. Running an LLM over the whole project to check alignment is unreliable, expensive, and slow. It inevitably misses corners — a spec buried in a subdirectory, a marker in a file the LLM skipped, a transitive dependency the LLM didn't trace. What you basically have is a combinatorial explosion, where every atom of meaning in every file must be compared to every atom of meaning in every other file. LLMs alone are not cost-effective or time-effective when the surface area to be covered is so large, and because they are non-deterministic, they are likely to miss some internal contradictions anyway.

So: Deterministic code alone fails at understanding, expressiveness, and semantics. LLMs alone fail at comprehension, cost, and scalability. The drift problem is unsolvable by either alone.

THE SOLUTION. Combine them. Use each for what it is good at.

Deterministic code cannot read English or judge semantics, but it can provide structure and track content changes. We track every spec and every piece of code by hashing its content and saving that hash as a baseline; when the hash of the current content no longer matches its baseline, we have a proxy signal that a specific piece has changed and needs to be checked by a human or LLM. The deterministic code also tracks which specs cite which others (through refs) and which markers link to which specs, so when a node's hash changes, the code walks the citation graph in the citer direction and groups every transitively-reachable node into a closure.

Now, each closure is a precise map of every node that might have drifted because of the seed change, but it cannot say whether drift actually exists, or where it exists. LLMs resolve drift within the closure. They walk the closure the code produced, read the spec and the code at each flagged site, and decide whether the two still agree. They don't have to rove the entire codebase; they only have to look where the deterministic map pointed them.

LINKING SPECS AND CODE. Specs are written in English, in a file format that allows for deep linking across spec documents. This file format gives machine-readable structure (so deterministic code can parse specs and track references) without taking away the expressiveness of language. A spec can say anything, in any words, in any language.

Specs cite other specs through refs. A ref is a declared citation: "this spec depends on that one." Refs cannot form cycles — if A cites B and B cites A, neither is well-founded. Refs form the citation web that deterministic code walks to map drift propagation.

Meanwhile, code also needs to be organized so that it can be linked to specs. For this purpose, we wrap passages of code inside markers which are defined inside comments. Markers have start and end positions, which define which range they will track. This is convenient because as the code gets modified, markers move along with the code that they are tracking. Markers link back to the specs that they implement.

Specs and code have a natural many-to-many relationship, and this is reflected in the citation graph between specs and markers. A spec can be referred to by many other specs and implemented by code that is managed by many markers.

The citation graph is a directed acyclic graph. Specs can be cited by both specs (via refs) and markers (via links). Markers cannot be cited — no spec or marker can declare an edge pointing to a marker. This asymmetry is what naturally prevents cycles in the citation graph, and it gives drift propagation a well-defined direction, which makes the system easier to manage and understand for humans and LLMs.

PROVENANCE PROPAGATION. Drift propagates along the citer chain. When a node X changes, the system walks every node that transitively cites X and groups them into a closure. The closure is the unit of review: it contains the changed seed, every citer reachable from it, plus (for marker seeds) the specs the marker links to, so reviewers can verify the marker still implements them. Closures are addressed by an 8-character hash derived from their membership, stable across drift-state changes.

Propagation is directed, not symmetric. A change at X flags nodes that cite X; it does not flag nodes that X cites, because those nodes' content is independent of X. Markers cannot be cited, so drift through a marker stops there — the single retained asymmetry between specs and markers. When a marker drifts, its closure includes the marker, the specs it links to, and every citer of those specs.

Two seeds produce two closures, even when they share non-seed citers. Each closure is independently reviewable and independently resolvable. The system tells the LLM to inspect each closure: read the seed's drift event, walk the citer chain, verify alignment at each step. Once verified, the developer resets the closure by hash, syncing baseline to scan for the seed's events. Drift clears.

WHY THIS WORKS. Two properties make the design tractable.

First, it makes the LLM more deterministic. Given the same closure and the same changed node, the LLM is asked to inspect the same citer chain every time. Its conclusions may vary, but its scope does not.

Second, it moves the locus of control for spec structure into the developer's hands. The developer decides what cites what, which markers wrap which code regions, which specs depend on which. Drift discoverability becomes a problem solved by human ingenuity — by careful spec design, by thoughtful citation graphs — rather than by unreliable, expensive, slow LLM mechanisms.

The design plays on the strengths of both. Deterministic code handles scale, precision, and reliability. LLMs handle language, semantics, and judgment. Drift is the seam where they meet.
