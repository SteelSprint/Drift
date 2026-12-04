# build

## inspect_result

Overview: BuildInspectResult constructs an InspectResult for one parsed reference, and reads the content of a spec or a marker from disk. The presenter never performs I/O.

Requirements:
  R1. For a spec reference, BuildInspectResult MUST find the spec in state and read its text with `scanner.ReadSpecContent`. A spec that is not in state MUST return the error "spec :ID not found. Run `drift inspect` to list the specs."
  R2. For a marker reference, it MUST find the marker and read its region text with `scanner.ReadMarkerContent` (see scanner.marker_content_read). A marker that is not in state MUST return the error "marker +ID not found. Run `drift inspect` to list the markers."
  R3. For a module reference, it MUST return an error when no spec has that module: "module :ID not found. Run `drift inspect` to list the modules."
  R4. A content read that fails MUST leave Content empty and MUST NOT fail the command. This is best-effort, as in 1.x `list`.

## edge_predicates

Overview: EntityExists queries state for a node, and DiffEdgeExists queries it for a marker-spec pair.

Requirements:
  R1. EntityExists(state, id) MUST return true if and only if id matches a spec ID (when id contains a dot) or a marker ID (when id has no dot) in state.
  R2. DiffEdgeExists(state, markerID, specID) MUST return true if and only if both the named marker and the named spec exist in state.

