# links

Marker-to-spec links as scanned edges. The 2.0 scanner reads them from the `start` declarations in the code.

## link_edges

A link edge is a marker-to-spec edge: its From side is a marker (an ID with no dot), and its To side is a spec. `core.LinkEdges` returns the link edges of an edge list, in their order. Core takes link edges from `Scan.Edges`, as it takes ref edges. A link in the scan that the baseline lacks is `EDGE_ADDED`, and a link in the baseline that the scan lacks is `EDGE_REMOVED`, both seeded at the marker and accepted like any other event. A scanned link to a spec that is marked Deleted in the baseline is not `EDGE_BROKEN`: the spec's `NODE_REMOVED` event is reviewed first, and the closure of that event holds the marker. After the removal is accepted, the same link is broken. The status and reset results carry the link edges of the scan in `EvaluatedState.LinkEdges`. The unlinked-marker lines, the check reasons, the list `[unlinked]` flags, and the JSON `unlinked` fields use `LinkEdges`, and `DeriveOrphans` seeds from the link edges of the scan. The baseline edges stay the accepted graph, used for closure membership, edge counts, the list edge block, and `show`.

## scanned_links

The scan is the only source of marker-to-spec links. The orchestrator passes the edges of the scan to core as they are, and it never adds the stored links (the link edges in the saved State). `buildScan` and `Coverage` both get their edges this way. A link that is removed from a `start` declaration is `EDGE_REMOVED`, and a link that is added is `EDGE_ADDED`.
