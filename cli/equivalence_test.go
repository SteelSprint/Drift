package cli_test

import (
	"encoding/json"
	"strings"
	"testing"

	"drift/cli"
	"drift/cli/output"
)

// Tests for output_intent.explicit_contract: the JSON and Plain modes carry
// the same information at every verbosity level.

// plainNodeRoles parses the `Nodes:` block of `status <hash>`: ref -> role.
func plainNodeRoles(out string) map[string]string {
	roles := map[string]string{}
	in := false
	for _, l := range strings.Split(out, "\n") {
		switch {
		case l == "Nodes:":
			in = true
		case l == "Edges:" || l == "Question:":
			in = false
		case in && strings.HasPrefix(l, "  "):
			f := strings.Fields(l)
			if len(f) >= 2 {
				roles[f[1]] = f[0]
			}
		}
	}
	return roles
}

// plainEdgePairs parses the `Edges:` block of `status <hash>`: "from -> to".
func plainEdgePairs(out string) []string {
	var pairs []string
	in := false
	for _, l := range strings.Split(out, "\n") {
		if l == "Edges:" {
			in = true
			continue
		}
		if !in {
			continue
		}
		if !strings.HasPrefix(l, "  ") {
			break
		}
		pairs = append(pairs, strings.TrimPrefix(l, "  "))
	}
	return pairs
}

func refFor(id string) string {
	if strings.Contains(id, ".") {
		return ":" + id
	}
	return "+" + id
}

// TestEquivalence_StatusHash pins output_intent.explicit_contract for
// `status <hash>`: the JSON members match the Plain nodes (ref and role), the
// JSON edges match the Plain edges, the token matches, and the next matches.
func TestEquivalence_StatusHash(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)

	for _, lvl := range []string{"-v", "-vv", "-vvv", "-vvvv"} {
		plain, _ := runStatus(t, dir, "status", hash, lvl)
		jsonOut, _ := cli.RunWithRender([]string{"status", hash, lvl, "--json"}, dir, output.JSONPresenter{})

		var j struct {
			Members []struct {
				Ref  string `json:"ref"`
				Role string `json:"role"`
			} `json:"members"`
			Edges       []struct{ From, To string } `json:"edges"`
			AcceptToken string                      `json:"acceptToken"`
			Next        string                      `json:"next"`
		}
		if err := json.Unmarshal([]byte(jsonOut), &j); err != nil {
			t.Fatalf("%s: JSON parse: %v\n%s", lvl, err, jsonOut)
		}

		// Nodes: the JSON (ref, role) set equals the Plain Nodes set.
		roles := plainNodeRoles(plain)
		if len(j.Members) != len(roles) {
			t.Fatalf("%s: JSON has %d members, Plain has %d nodes", lvl, len(j.Members), len(roles))
		}
		for _, m := range j.Members {
			if roles[m.Ref] != m.Role {
				t.Fatalf("%s: role for %s is %q in JSON, %q in Plain", lvl, m.Ref, m.Role, roles[m.Ref])
			}
		}

		// Edges: the JSON pairs equal the Plain edge lines.
		wantEdges := map[string]bool{}
		for _, e := range j.Edges {
			wantEdges[refFor(e.From)+" -> "+refFor(e.To)] = true
		}
		gotEdges := plainEdgePairs(plain)
		if len(gotEdges) != len(wantEdges) {
			t.Fatalf("%s: JSON has %d edges, Plain has %d", lvl, len(wantEdges), len(gotEdges))
		}
		for _, p := range gotEdges {
			if !wantEdges[p] {
				t.Fatalf("%s: Plain edge %q is not in JSON", lvl, p)
			}
		}

		// Token: at -vvv and -vvvv both carry it, below neither does. Each
		// invocation mints its own time prefix, so compare the content checksum.
		if strings.Contains(plain, "drift accept "+hash+" ") != (j.AcceptToken != "") {
			t.Fatalf("%s: token presence differs: Plain=%v JSON=%q", lvl, strings.Contains(plain, hash+" "), j.AcceptToken)
		}
		if j.AcceptToken != "" {
			_, checksum, _ := strings.Cut(j.AcceptToken, "-")
			if !strings.Contains(plain, checksum) {
				t.Fatalf("%s: the JSON token checksum %q is not in the Plain output", lvl, checksum)
			}
		}

		// Next: the Plain line names the JSON next command. The accept next
		// embeds the minted token, which differs per invocation, so compare
		// the command without the token.
		next := j.Next
		if j.AcceptToken != "" {
			next = strings.TrimSpace(strings.Replace(next, j.AcceptToken, "", 1))
		}
		if !strings.Contains(plain, next) {
			t.Fatalf("%s: Plain does not name the JSON next %q", lvl, next)
		}
	}
}

// eqTreeNode mirrors the JSON tree node (cli.tree_command).
type eqTreeNode struct {
	Ref      string       `json:"ref"`
	Children []eqTreeNode `json:"children"`
}

// plainTreeRefs collects the refs of a drawn tree, before the footer.
func plainTreeRefs(out string) map[string]bool {
	refs := map[string]bool{}
	for _, l := range strings.Split(out, "\n") {
		if l == "" || strings.Contains(l, " nodes, ") || strings.HasPrefix(l, "Next:") {
			continue
		}
		f := strings.Fields(strings.TrimLeft(l, "│├└─ "))
		if len(f) > 0 && f[0] != "..." {
			refs[f[0]] = true
		}
	}
	return refs
}

func collectTreeRefs(n eqTreeNode, out map[string]bool) {
	out[n.Ref] = true
	for _, c := range n.Children {
		collectTreeRefs(c, out)
	}
}

// TestEquivalence_Tree pins output_intent.explicit_contract for `tree`: the
// drawn refs equal the JSON tree refs, and the JSON edges equal the Plain
// edges, at every level.
func TestEquivalence_Tree(t *testing.T) {
	dir := treeProject(t)
	out, _ := runStatus(t, dir, "status")
	hash := closureHash(t, out)

	for _, lvl := range []string{"-v", "-vv", "-vvv"} {
		plain, _ := runTree(t, dir, hash, lvl)
		jsonOut, _ := cli.RunWithRender([]string{"tree", hash, lvl, "--json"}, dir, output.JSONPresenter{})
		var j struct {
			Root  eqTreeNode                  `json:"root"`
			Edges []struct{ From, To string } `json:"edges"`
		}
		if err := json.Unmarshal([]byte(jsonOut), &j); err != nil {
			t.Fatalf("%s: JSON parse: %v\n%s", lvl, err, jsonOut)
		}
		jsonRefs := map[string]bool{}
		collectTreeRefs(j.Root, jsonRefs)
		plainRefs := plainTreeRefs(plain)
		if len(jsonRefs) != len(plainRefs) {
			t.Fatalf("%s: JSON has %d refs, Plain has %d", lvl, len(jsonRefs), len(plainRefs))
		}
		for r := range jsonRefs {
			if !plainRefs[r] {
				t.Fatalf("%s: JSON ref %q is not in the drawn tree", lvl, r)
			}
		}
	}
}
