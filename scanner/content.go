package scanner

import (
	"encoding/xml"
	"fmt"
	"os"
	"strings"
)

// d~start(+scon, :scanner.spec_content_read)

// ReadSpecContent reads the .drift.xml file at filepath, locates the <spec>
// element whose id attribute matches the local part of specID (the suffix
// after the first dot), and returns its trimmed inner content.
//
// specID is the module-qualified spec ID (e.g. "core.validate"); the module
// prefix is stripped before matching against the local id attribute.
func ReadSpecContent(filepath, specID string) (string, error) {
	if hasSuffixFold(filepath, ".drift.md") {
		return readMarkdownSpecContent(filepath, specID)
	}
	parts := strings.SplitN(specID, ".", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid spec ID %q", specID)
	}
	localID := parts[1]

	data, err := os.ReadFile(filepath)
	if err != nil {
		return "", err
	}

	type specElem struct {
		ID      string `xml:"id,attr"`
		Content string `xml:",innerxml"`
	}
	type specFile struct {
		XMLName xml.Name
		Specs   []specElem `xml:"spec"`
	}

	var file specFile
	if err := xml.Unmarshal(data, &file); err != nil {
		return "", err
	}

	for _, s := range file.Specs {
		if s.ID == localID {
			return strings.TrimSpace(s.Content), nil
		}
	}
	return "", fmt.Errorf("spec %q not found in %s", specID, filepath)
}

// d~end(+scon)

// d~start(+mcon, :scanner.marker_content_read)

// ReadMarkerContent reads the file at filepath and returns the hashed text of
// the lines in the half-open range [startLine, endLine) (1-indexed), by the
// 2.0 hash rule: on a Drift line, the text from the sigil to the end of the
// line is dropped (see lines.hash_rule). Each line ends with a newline. Lines
// past the end of the file are left out. A declaration error in the file is
// returned.
//
// startLine is the first line of the region; endLine is the line OF the end
// declaration (so the half-open range excludes it).
func ReadMarkerContent(filepath string, startLine, endLine int) (string, error) {
	data, err := os.ReadFile(filepath)
	if err != nil {
		return "", err
	}
	p, _, err := parseLines(filepath, data)
	if err != nil {
		return "", err
	}
	from, to := startLine-1, endLine-1
	if from < 0 {
		from = 0
	}
	if to > len(p.lines) {
		to = len(p.lines)
	}
	if from >= to {
		return "", nil
	}
	return p.regionContent(from, to), nil
}

// d~end(+mcon)
