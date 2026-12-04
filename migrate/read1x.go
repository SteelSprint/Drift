package migrate

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// This file is the migration's own reader for the 1.x format: XML spec
// files, the import graph, and 1.x marker lines. It stays when the 2.0
// scanner drops the 1.x format. See migrate.spec_conversion.

// d~start(+mgread, :migrate.marker_rewrite, :migrate.spec_conversion)

// specFile is one spec file of the 1.x import graph.
type specFile struct {
	rel     string   // slash path relative to the project root
	isXML   bool     // false for a Markdown spec file
	module  string   // 1.x module name
	imports []string // slash paths relative to the project root
	specs   []xmlSpec
	raw     string
}

type xmlSpec struct {
	id    string // 1.x local ID
	inner string // raw inner XML
}

type xmlSpecFile struct {
	XMLName xml.Name
	Name    string `xml:"name,attr"`
	Imports []struct {
		Path string `xml:"path,attr"`
	} `xml:"import"`
	Specs []struct {
		ID    string `xml:"id,attr"`
		Inner string `xml:",innerxml"`
	} `xml:"spec"`
}

// readGraph reads every spec file reachable from main.drift.xml, in walk
// order. The 1.x scan has already validated the graph.
func readGraph(dir string) ([]*specFile, error) {
	var order []*specFile
	seen := map[string]bool{}
	var visit func(rel string) error
	visit = func(rel string) error {
		if seen[rel] {
			return nil
		}
		seen[rel] = true
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			return err
		}
		f := &specFile{rel: rel, raw: string(data), isXML: hasSuffixFold(rel, ".drift.xml")}
		var imports []string
		if f.isXML {
			var x xmlSpecFile
			if err := xml.Unmarshal(data, &x); err != nil {
				return fmt.Errorf("%s: %w", rel, err)
			}
			f.module = x.Name
			if x.XMLName.Local == "main" {
				f.module = "main"
			}
			for _, imp := range x.Imports {
				imports = append(imports, imp.Path)
			}
			for _, s := range x.Specs {
				f.specs = append(f.specs, xmlSpec{id: s.ID, inner: s.Inner})
			}
		} else {
			f.module = markdownModule(f.raw)
			imports = markdownImports(f.raw)
		}
		order = append(order, f)
		for _, imp := range imports {
			target := joinRel(rel, imp)
			f.imports = append(f.imports, target)
			if err := visit(target); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit("main.drift.xml"); err != nil {
		return nil, err
	}
	return order, nil
}

var mdH1 = regexp.MustCompile(`(?m)^#[ \t]+(\S+)`)

func markdownModule(raw string) string {
	if m := mdH1.FindStringSubmatch(raw); m != nil {
		return m[1]
	}
	return ""
}

var mdLinkDest = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?`)

// markdownImports returns the link destinations of the Imports section.
func markdownImports(raw string) []string {
	var out []string
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "## ") {
			in = strings.TrimSpace(line[3:]) == "Imports"
			continue
		}
		if in {
			for _, m := range mdLinkDest.FindAllStringSubmatch(line, -1) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// joinRel resolves an import path written in file from to a slash path
// relative to the project root.
func joinRel(from, path string) string {
	return filepath.ToSlash(filepath.Clean(filepath.Join(filepath.Dir(filepath.FromSlash(from)), filepath.FromSlash(path))))
}

func hasSuffixFold(s, suffix string) bool {
	return len(s) >= len(suffix) && strings.EqualFold(s[len(s)-len(suffix):], suffix)
}

// oneXMarker and oneXIgnore match the 1.x marker lines exactly as the 1.x
// scanner does.
var (
	oneXMarker = regexp.MustCompile(`D!\s+id=([A-Za-z][A-Za-z0-9_]*)\s+(range-start|range-end)`)
	oneXIgnore = regexp.MustCompile(`D!\s+instruction=(ignore-span-start|ignore-span-end)`)
)

// refPattern matches a 1.x ref, as the 1.x scanner does.
var refPattern = regexp.MustCompile(`<ref\s+spec="([^"]+)"\s*(?:/>|>([^<]*)</ref\s*>)`)

// d~end(+mgread)
