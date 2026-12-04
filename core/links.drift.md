# links

Marker-to-spec links as scanned edges. This is step 2 of `PLAN.md`: core takes links from the scan, so the 2.0 scanner can supply them in step 4.

## link_edges

A link edge is a marker-to-spec edge: its From side is a marker (an ID with no dot), and its To side is a spec. `core.LinkEdges` returns the link edges of an edge list, in their order. Core takes link edges from `Scan.Edges`, as it takes ref edges. A link in the scan that the baseline lacks is `EDGE_ADDED`, and a link in the baseline that the scan lacks is `EDGE_REMOVED`, both seeded at the marker and accepted like any other event. A scanned link to a spec that is marked Deleted in the baseline is not `EDGE_BROKEN`: the spec's `NODE_REMOVED` event is reviewed first, and the closure of that event holds the marker. After the removal is accepted, the same link is broken. The todo and reset results carry the link edges of the scan in `EvaluatedState.LinkEdges`. The unlinked-marker check, the todo exit code, the list `[unlinked]` flags, and the JSON `unlinked` fields use `LinkEdges`, and `DeriveOrphans` seeds from the link edges of the scan. The baseline edges stay the accepted graph, used for closure membership, edge counts, the list edge block, and `show`.

## scanned_links

The orchestrator has two link modes. With `WithScannedLinks`, the scan is the only source of links, as in Drift 2.0. Without it, in 1.x mode and by default, the orchestrator adds every stored link (the link edges in the saved State) to the scan edges, as if the scanner had found them, without duplicates. So in 1.x mode scan and baseline agree on links, no link event appears, and 1.x behaviour does not change. `buildScan` and `Coverage` both get their edges this way. Step 4 makes scanned links the only mode.
