package scanner

import (
	"bytes"
	"crypto/sha1"
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"drift/core"
)

// d~start(+scode, :principles.language_agnostic, :scanner.text_file_detection)

// binaryExtensions is a blocklist of file extensions that are virtually always
// binary. The scanner skips these without reading them (fast path). Anything
// else is checked by content sampling (null-byte heuristic) before scanning.
var binaryExtensions = map[string]bool{
	// images
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".bmp": true,
	".tiff": true, ".tif": true, ".ico": true, ".webp": true, ".svgz": true,
	".heic": true, ".heif": true, ".raw": true, ".psd": true, ".ai": true,
	// audio
	".mp3": true, ".wav": true, ".flac": true, ".aac": true, ".ogg": true,
	".oga": true, ".wma": true, ".m4a": true, ".aiff": true, ".aif": true,
	".opus": true, ".au": true,
	// video
	".mp4": true, ".mkv": true, ".avi": true, ".mov": true, ".wmv": true,
	".flv": true, ".webm": true, ".m4v": true, ".mpg": true, ".mpeg": true,
	".vob": true, ".3gp": true, ".3g2": true,
	// archives
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true,
	".tbz": true, ".xz": true, ".txz": true, ".7z": true, ".rar": true,
	".zst": true, ".lz": true, ".lzma": true, ".cab": true, ".iso": true,
	".dmg": true, ".jar": true, ".war": true, ".ear": true, ".apk": true,
	".aab": true, ".ipa": true, ".deb": true, ".rpm": true, ".msi": true,
	// executables / binaries
	".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bin": true,
	".o": true, ".a": true, ".lib": true, ".class": true, ".pyc": true,
	".pyo": true, ".wasm": true, ".node": true, ".ko": true,
	// databases
	".db": true, ".sqlite": true, ".sqlite3": true, ".mdb": true, ".accdb": true,
	".dbf": true,
	// documents (binary)
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
	".ppt": true, ".pptx": true, ".odt": true, ".ods": true, ".odp": true,
	".epub": true, ".mobi": true, ".azw": true, ".azw3": true,
	// fonts
	".ttf": true, ".otf": true, ".woff": true, ".woff2": true, ".eot": true,
	// models / 3d / media
	".blend": true, ".fbx": true, ".obj": true, ".stl": true, ".gltf": true,
	".glb": true, ".dae": true, ".3ds": true, ".dwg": true, ".dxf": true,
	// other binary
	".dat": true, ".pak": true, ".vcd": true, ".img": true, ".rom": true,
	".sav": true, ".cache": true, ".lockb": true,
}

// isTextFile reports whether path should be scanned for markers. It uses a
// two-stage check: (1) extension blocklist — fast path, skips known binary
// formats without reading the file; (2) content sampling — reads the first
// 8KB and rejects files containing null bytes (the classic heuristic for
// binary detection, used by grep/git). This makes drift language-agnostic:
// any text file of any extension is a valid marker host.
func isTextFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	if binaryExtensions[ext] {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 8192)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return false
	}
	return !bytes.Contains(buf[:n], []byte{0})
}

// d~end(+scode)

// d~start(+mregex, :scanner.marker_id_format, :scanner.range_markers)
// markerPattern matches D! id=<shortcode> followed by a REQUIRED range-start
// or range-end suffix. The shortcode must be a valid identifier: alphanumeric
// plus underscores (no dots, no punctuation). This prevents documentation
// that demonstrates the marker syntax (e.g. `D! id=...` or `D! id=<shortcode>`)
// from being mistaken for a real marker. The suffix is also mandatory so a
// bare `D! id=foo` without a range is not matched.
var markerPattern = regexp.MustCompile(`D!\s+id=([A-Za-z][A-Za-z0-9_]*)\s+(range-start|range-end)`)

// d~end(+mregex)

// d~start(+signor, :scanner.ignore_span)
// ignoreSpanPattern matches the ignore-span directives that suppress marker
// detection for documentation regions containing example marker syntax.
// A pair (ignore-span-start ... ignore-span-end) brackets lines that the
// scanner skips when looking for markers. See scanner.ignore_span.
var ignoreSpanPattern = regexp.MustCompile(`D!\s+instruction=(ignore-span-start|ignore-span-end)`)

// d~end(+signor)

// d~start(+sint, :scan2.one_x, :scan2.spec_files, :scanner.scanner_interface)
type ScanResult struct {
	Specs       []core.Spec
	Markers     []core.Marker
	Edges       []core.Edge
	FilesWalked []string
	// UnimportedSpecFiles lists *.drift.xml files found on disk that were
	// NOT reachable from main.drift.xml via <import>. Their specs are not
	// scanned. Sorted, slash-separated paths relative to the scan root.
	// See scanner.unimported_spec_files.
	UnimportedSpecFiles []string
}

type Scanner interface {
	Scan() (ScanResult, error)
	Dir() string
}

type FileScanner struct {
	dir string
	v2  bool // 2.0 format: Markdown specs and declarations (see scan2.spec_files)
}

// WithOneX switches the scanner to the 1.x format and returns it. Only the
// migration uses it, to read a 1.x project (see scan2.one_x).
func (s *FileScanner) WithOneX() *FileScanner {
	s.v2 = false
	return s
}

// errXMLIn2 is the 2.0 error for any XML spec file (see scan2.spec_files).
func errXMLIn2(path string) error {
	return fmt.Errorf("%s: XML spec files are not supported in 2.0. Run `drift doctor version-migrate`.", path)
}

// NewFileScanner returns a scanner for the 2.0 format.
func NewFileScanner(dir string) *FileScanner {
	return &FileScanner{dir: dir, v2: true}
}

func (s *FileScanner) Dir() string {
	return s.dir
}

// d~end(+sint)

// d~start(+sscn2, :scan2.links, :scanner.scan_orchestration)
func (s *FileScanner) Scan() (ScanResult, error) {
	ignore, err := loadDriftIgnore(s.dir)
	if err != nil {
		return ScanResult{}, err
	}
	specs, edges, loadedSpecFiles, err := s.scanSpecs()
	if err != nil {
		return ScanResult{}, err
	}
	markers, walked, diskSpecFiles, links, err := s.scanMarkers(ignore)
	if err != nil {
		return ScanResult{}, err
	}
	edges = append(edges, links...)
	// Detect spec files that exist on disk but were never loaded through
	// the import chain — their content is silently untracked otherwise.
	// See scanner.unimported_spec_files.
	loaded := make(map[string]bool, len(loadedSpecFiles))
	for _, f := range loadedSpecFiles {
		loaded[f] = true
	}
	var unimported []string
	for _, f := range diskSpecFiles {
		if !loaded[f] {
			unimported = append(unimported, f)
		}
	}
	sort.Strings(unimported)
	return ScanResult{Specs: specs, Markers: markers, Edges: edges, FilesWalked: walked, UnimportedSpecFiles: unimported}, nil
}

// d~end(+sscn2)

// d~start(+sxmld, :scanner.spec_xml_types)
type specFileXML struct {
	XMLName xml.Name
	Name    string       `xml:"name,attr"`
	Imports []importElem `xml:"import"`
	Specs   []specElem   `xml:"spec"`
	Wrapped []specElem   `xml:"specs>spec"`
}

type importElem struct {
	XMLName xml.Name `xml:"import"`
	Path    string   `xml:"path,attr"`
}

type specElem struct {
	XMLName xml.Name
	Attr    []xml.Attr `xml:",any,attr"`
	Content string     `xml:",innerxml"`
}

// d~end(+sxmld)

// d~start(+sspec, :scan2.spec_files, :scanner.spec_discovery)
func (s *FileScanner) scanSpecs() ([]core.Spec, []core.Edge, []string, error) {
	mainXML := filepath.Join(s.dir, "main.drift.xml")
	mainMD := filepath.Join(s.dir, "main.drift.md")
	xmlOK := fileExists(mainXML)
	mdOK := fileExists(mainMD)
	if s.v2 && xmlOK {
		return nil, nil, nil, errXMLIn2("main.drift.xml")
	}
	switch {
	case xmlOK && mdOK:
		return nil, nil, nil, fmt.Errorf("both main.drift.xml and main.drift.md exist in %s; keep one entry spec file", s.dir)
	case !xmlOK && !mdOK:
		return nil, nil, nil, fmt.Errorf("main.drift.md not found in %s", s.dir)
	}
	mainPath := mainXML
	if mdOK {
		mainPath = mainMD
	}

	loader := &importLoader{
		seenIDs:     make(map[string]bool),
		seenFiles:   make(map[string]bool),
		seenNames:   make(map[string]string),
		entryPath:   mainPath,
		fileModules: make(map[string]string),
		visitStack:  nil,
		v2:          s.v2,
	}
	abRoot, err := filepath.Abs(s.dir)
	if err != nil {
		return nil, nil, nil, err
	}
	loader.rootDir = abRoot
	specs, edges, err := loader.load(mainPath)
	if err != nil {
		return nil, nil, nil, err
	}
	edges = append(edges, loader.resolveMarkdownRefs()...)
	loadedFiles := make([]string, 0, len(loader.seenFiles))
	for abs := range loader.seenFiles {
		loadedFiles = append(loadedFiles, filepath.ToSlash(relPath(abRoot, abs)))
	}
	sort.Strings(loadedFiles)
	return specs, edges, loadedFiles, nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// d~end(+sspec)

// d~start(+smdload, :markdown.entry_file, :markdown.imports_section, :scan2.spec_files)
type importLoader struct {
	seenIDs     map[string]bool
	seenFiles   map[string]bool
	seenNames   map[string]string
	entryPath   string
	fileModules map[string]string // absolute path → module name
	mdRefs      []mdPendingRef
	visitStack  []string
	rootDir     string
	v2          bool // reject XML spec files (see scan2.spec_files)
}

// mdPendingRef is a Markdown ref waiting for every module name to be known.
type mdPendingRef struct {
	From       string
	FromModule string
	Ref        mdRef
}

// loadMarkdown parses one Markdown spec file, registers its specs, and
// follows its Imports section. Ref edges are deferred because a ref may name
// a module loaded later in the walk.
func (l *importLoader) loadMarkdown(absPath string) ([]core.Spec, []core.Edge, error) {
	mod, err := parseMarkdownFile(absPath)
	if err != nil {
		return nil, nil, err
	}
	if absPath == l.entryPath && mod.Module != "main" {
		return nil, nil, fmt.Errorf("%s: entry spec file must start with \"# main\"", absPath)
	}
	if existing, ok := l.seenNames[mod.Module]; ok {
		return nil, nil, fmt.Errorf("duplicate module name %q (defined in %s and %s)", mod.Module, filepath.Base(existing), filepath.Base(absPath))
	}
	l.seenNames[mod.Module] = absPath
	l.fileModules[absPath] = mod.Module

	var specs []core.Spec
	for _, spec := range mod.Specs {
		qid := mod.Module + "." + spec.ID
		if l.seenIDs[qid] {
			return nil, nil, fmt.Errorf("duplicate spec id %q", qid)
		}
		l.seenIDs[qid] = true
		specs = append(specs, core.Spec{
			ID:       qid,
			Module:   mod.Module,
			Hash:     sha1Hex(spec.Canon),
			Filepath: relPath(l.rootDir, absPath),
		})
		for _, ref := range spec.Refs {
			l.mdRefs = append(l.mdRefs, mdPendingRef{From: qid, FromModule: mod.Module, Ref: ref})
		}
	}

	var edges []core.Edge
	for _, imp := range mod.Imports {
		if _, err := os.Stat(imp); os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("import path not found: %s", relPath(l.rootDir, imp))
		}
		importedSpecs, importedEdges, err := l.load(imp)
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, importedSpecs...)
		edges = append(edges, importedEdges...)
	}
	return specs, edges, nil
}

// resolveMarkdownRefs turns deferred Markdown refs into spec-spec edges. A
// ref to a file outside the import graph becomes an unqualified target, which
// drift reports as a broken edge instead of hiding it.
func (l *importLoader) resolveMarkdownRefs() []core.Edge {
	var edges []core.Edge
	seen := make(map[string]bool)
	for _, pending := range l.mdRefs {
		var to string
		switch {
		case pending.Ref.Path == "":
			to = pending.FromModule + "." + pending.Ref.ID
		case l.fileModules[pending.Ref.Path] != "":
			to = l.fileModules[pending.Ref.Path] + "." + pending.Ref.ID
		default:
			to = pending.Ref.ID
		}
		key := pending.From + "\x00" + to
		if seen[key] {
			continue
		}
		seen[key] = true
		edges = append(edges, core.Edge{From: pending.From, To: to})
	}
	return edges
}

// d~end(+smdload)

// d~start(+simpl, :scan2.spec_files, :scanner.import_loader)
func (l *importLoader) load(absPath string) ([]core.Spec, []core.Edge, error) {
	absPath, err := filepath.Abs(absPath)
	if err != nil {
		return nil, nil, err
	}

	for _, visited := range l.visitStack {
		if visited == absPath {
			var parts []string
			for _, p := range l.visitStack {
				parts = append(parts, filepath.Base(p))
			}
			parts = append(parts, filepath.Base(absPath))
			return nil, nil, fmt.Errorf("cycle detected: %s", strings.Join(parts, " → "))
		}
	}

	if l.seenFiles[absPath] {
		return nil, nil, nil
	}

	l.visitStack = append(l.visitStack, absPath)
	defer func() {
		l.visitStack = l.visitStack[:len(l.visitStack)-1]
	}()

	l.seenFiles[absPath] = true

	if l.v2 && !hasSuffixFold(absPath, ".drift.md") {
		return nil, nil, errXMLIn2(relPath(l.rootDir, absPath))
	}
	if hasSuffixFold(absPath, ".drift.md") {
		return l.loadMarkdown(absPath)
	}

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, nil, err
	}

	var file specFileXML
	if err := xml.Unmarshal(data, &file); err != nil {
		return nil, nil, fmt.Errorf("%s: %w", absPath, err)
	}

	isMain := file.XMLName.Local == "main"
	isModule := file.XMLName.Local == "module"

	if !isMain && !isModule {
		return nil, nil, fmt.Errorf("%s: expected <main> or <module> root element, got <%s>", absPath, file.XMLName.Local)
	}

	// d~start(+swrap, :scanner.specs_wrapper_rejection)
	if len(file.Wrapped) > 0 {
		return nil, nil, fmt.Errorf("%s: found <spec> elements nested inside a <specs> wrapper — specs must be direct children of <%s>, not inside <specs>", absPath, file.XMLName.Local)
	}
	// d~end(+swrap)

	var moduleName string
	if isMain {
		moduleName = "main"
	} else {
		moduleName = file.Name
		if moduleName == "" {
			return nil, nil, fmt.Errorf("%s: module element missing name attribute", absPath)
		}
	}

	if existingPath, ok := l.seenNames[moduleName]; ok {
		return nil, nil, fmt.Errorf("duplicate module name %q (defined in %s and %s)", moduleName, filepath.Base(existingPath), filepath.Base(absPath))
	}
	l.seenNames[moduleName] = absPath
	l.seenFiles[absPath] = true
	l.fileModules[absPath] = moduleName

	dir := filepath.Dir(absPath)

	var specs []core.Spec
	var edges []core.Edge
	for _, elem := range file.Specs {
		var id string
		for _, attr := range elem.Attr {
			if attr.Name.Local == "id" {
				id = attr.Value
				break
			}
		}
		// d~start(+smiss, :scanner.missing_id)
		if id == "" {
			return nil, nil, fmt.Errorf("%s: spec element missing id attribute", absPath)
		}
		// d~end(+smiss)
		// d~start(+sidfmt, :scanner.spec_id_format)
		if strings.Contains(id, ".") {
			return nil, nil, fmt.Errorf("%s: spec id %q must not contain a dot (dots are reserved for module qualification)", absPath, id)
		}
		// d~end(+sidfmt)
		qualifiedID := moduleName + "." + id
		// d~start(+sdups, :scanner.duplicate_spec)
		if l.seenIDs[qualifiedID] {
			return nil, nil, fmt.Errorf("duplicate spec id %q", qualifiedID)
		}
		// d~end(+sdups)
		l.seenIDs[qualifiedID] = true
		canonical, refTargets, err := processSpecContent(elem.Content)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: spec %q: %w", absPath, qualifiedID, err)
		}
		hash := sha1Hex(canonical)
		specs = append(specs, core.Spec{
			ID:         qualifiedID,
			Module:     moduleName,
			Hash:       hash,
			Filepath:   relPath(l.rootDir, absPath),
			LineNumber: 0,
		})
		// Emit spec-spec edges in source order. Duplicate (from, to) pairs
		// within the same spec are deduped here so validation never sees
		// them.
		seenTargets := make(map[string]bool)
		for _, target := range refTargets {
			if seenTargets[target] {
				continue
			}
			seenTargets[target] = true
			edges = append(edges, core.Edge{
				From: qualifiedID,
				To:   target,
			})
		}
	}

	for _, imp := range file.Imports {
		importPath := filepath.Join(dir, imp.Path)
		if _, err := os.Stat(importPath); os.IsNotExist(err) {
			return nil, nil, fmt.Errorf("import path not found: %s", imp.Path)
		}
		importedSpecs, importedEdges, err := l.load(importPath)
		if err != nil {
			return nil, nil, err
		}
		specs = append(specs, importedSpecs...)
		edges = append(edges, importedEdges...)
	}

	return specs, edges, nil
}

// d~end(+simpl)

// d~start(+smark, :scan2.links, :scan2.markers, :scan2.spec_files, :scanner.files_walked, :scanner.marker_discovery)

// isEditorBackup reports whether a file name is an editor or tool backup copy.
// These are transient copies, not marker hosts; a copy of a marked file would
// otherwise be a duplicate marker. See scanner.text_file_detection.
func isEditorBackup(name string) bool {
	if strings.HasPrefix(name, ".#") {
		return true
	}
	for _, suffix := range []string{"~", ".bak", ".orig", ".swp", ".swo", ".rej"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

func (s *FileScanner) scanMarkers(ignore *driftIgnore) ([]core.Marker, []string, []string, []core.Edge, error) {
	var markers []core.Marker
	var links []core.Edge
	seenIDs := make(map[string]bool)
	var walked []string
	var specFiles []string

	err := filepath.WalkDir(s.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relPath, _ := filepath.Rel(s.dir, path)
		if ignore.matches(relPath, d.IsDir()) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// .drift/ holds drift's own state — never a marker host
			// (see text_file_detection: the .drift/ directory is excluded
			// from scanning, independent of user ignore patterns).
			if d.Name() == ".drift" {
				return fs.SkipDir
			}
			return nil
		}
		// The settings file is not a marker host (see scan2.markers).
		if filepath.ToSlash(relPath) == "drift.jsonc" {
			return nil
		}
		// Editor backups are copies, not marker hosts (see
		// scanner.text_file_detection).
		if isEditorBackup(d.Name()) {
			return nil
		}
		if !isTextFile(path) {
			return nil
		}
		// spec files (*.drift.xml, *.drift.md) are parsed for specs, not markers —
		// their spec text may legitimately show marker or link syntax.
		// They are still recorded so Scan can detect unimported spec files.
		if s.v2 && hasSuffixFold(relPath, ".drift.xml") {
			return errXMLIn2(filepath.ToSlash(relPath))
		}
		if hasSuffixFold(relPath, ".drift.xml") || hasSuffixFold(relPath, ".drift.md") {
			specFiles = append(specFiles, filepath.ToSlash(relPath))
			return nil
		}
		walked = append(walked, filepath.ToSlash(relPath))
		var fileMarkers []core.Marker
		var err2 error
		if s.v2 {
			var fileLinks []core.Edge
			fileMarkers, fileLinks, err2 = parseDeclarationFile(path, filepath.ToSlash(relPath))
			links = append(links, fileLinks...)
		} else {
			fileMarkers, err2 = parseMarkerFile(path, relPath)
		}
		if err2 != nil {
			if s.v2 {
				return err2
			}
			return fmt.Errorf("%s: %w", path, err2)
		}
		for _, marker := range fileMarkers {
			// d~start(+sdupm, :scanner.duplicate_marker)
			if seenIDs[marker.ID] {
				return fmt.Errorf("duplicate marker shortcode %q", marker.ID)
			}
			seenIDs[marker.ID] = true
			// d~end(+sdupm)
			markers = append(markers, marker)
		}
		return nil
	})
	if err != nil {
		return nil, nil, nil, nil, err
	}
	sort.Strings(walked)
	sort.Strings(specFiles)
	return markers, walked, specFiles, links, nil
}

// parseDeclarationFile reads the 2.0 declarations of one file (see
// scan2.markers and scan2.links). Errors name the file by its scan-relative
// path.
func parseDeclarationFile(path, storePath string) ([]core.Marker, []core.Edge, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	decls, err := ParseDeclarations(storePath, data)
	if err != nil {
		return nil, nil, err
	}
	var markers []core.Marker
	var links []core.Edge
	for _, d := range decls {
		markers = append(markers, core.Marker{
			ID:            d.ID,
			Hash:          d.Hash,
			Filepath:      storePath,
			LineNumber:    d.RegionStartLine - 1,
			EndLineNumber: d.EndLine,
		})
		for _, spec := range d.Specs {
			links = append(links, core.Edge{From: d.ID, To: spec})
		}
	}
	return markers, links, nil
}

// d~end(+smark)

type rawMarkerDecl struct {
	id     string
	suffix string // "range-start" or "range-end"
	line   int    // 1-indexed
	index  int    // 0-indexed line position in file
}

// d~start(+smpair, :scanner.marker_pairing)
func parseMarkerFile(path, storePath string) ([]core.Marker, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	lines := strings.Split(string(data), "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	// Pass 1: Find all marker declarations, respecting ignore-span directives.
	// Lines within an ignore-span are skipped for marker detection. The
	// directives themselves are validated for proper pairing and nesting.
	var decls []rawMarkerDecl
	ignoreSpanActive := false
	ignoreSpanStartLine := 0
	for i, line := range lines {
		// Check for ignore-span directives first (mutually exclusive with markers).
		if m := ignoreSpanPattern.FindStringSubmatch(line); m != nil {
			directive := m[1]
			lineNumber := i + 1
			switch directive {
			case "ignore-span-start":
				if ignoreSpanActive {
					return nil, fmt.Errorf("%s:%d: ignore-span-start inside an active ignore-span (opened at line %d)", path, lineNumber, ignoreSpanStartLine)
				}
				ignoreSpanActive = true
				ignoreSpanStartLine = lineNumber
			case "ignore-span-end":
				if !ignoreSpanActive {
					return nil, fmt.Errorf("%s:%d: ignore-span-end without a matching ignore-span-start", path, lineNumber)
				}
				ignoreSpanActive = false
			}
			continue
		}
		// Skip marker detection while inside an ignore-span.
		if ignoreSpanActive {
			continue
		}
		match := markerPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		shortcode := match[1]
		suffix := match[2]
		lineNumber := i + 1

		decls = append(decls, rawMarkerDecl{
			id:     shortcode,
			suffix: suffix,
			line:   lineNumber,
			index:  i,
		})
	}
	if ignoreSpanActive {
		return nil, fmt.Errorf("%s:%d: ignore-span-start without a matching ignore-span-end", path, ignoreSpanStartLine)
	}

	// Validate pairs (all-at-once)
	starts := make(map[string]rawMarkerDecl)
	ends := make(map[string]rawMarkerDecl)
	for _, d := range decls {
		if d.suffix == "range-start" {
			if existing, ok := starts[d.id]; ok {
				return nil, fmt.Errorf("%s:%d: duplicate range-start for marker %q (first at line %d)", path, d.line, d.id, existing.line)
			}
			starts[d.id] = d
		} else {
			if existing, ok := ends[d.id]; ok {
				return nil, fmt.Errorf("%s:%d: duplicate range-end for marker %q (first at line %d)", path, d.line, d.id, existing.line)
			}
			ends[d.id] = d
		}
	}

	var unpaired []string
	for id, s := range starts {
		e, ok := ends[id]
		if !ok {
			unpaired = append(unpaired, fmt.Sprintf("%s:%d: marker %q has range-start but no matching range-end in the same file", path, s.line, id))
			continue
		}
		if e.line <= s.line {
			unpaired = append(unpaired, fmt.Sprintf("%s:%d: marker %q has range-end at line %d before range-start at line %d", path, e.line, id, e.line, s.line))
		}
	}
	for id, e := range ends {
		if _, ok := starts[id]; !ok {
			unpaired = append(unpaired, fmt.Sprintf("%s:%d: marker %q has range-end but no matching range-start in the same file", path, e.line, id))
		}
	}
	if len(unpaired) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(unpaired, "\n"))
	}

	// d~start(+smname, :scanner.marker_blanking)
	// Pass 2: Compute hashes with blanking
	// Build a set of all marker declaration line indices for blanking
	markerLines := make(map[int]bool)
	for _, d := range decls {
		markerLines[d.index] = true
	}

	var markers []core.Marker
	for id, s := range starts {
		e := ends[id]

		var contentLines []string
		for j := s.index + 1; j < e.index; j++ {
			line := lines[j]
			if markerLines[j] {
				line = blankMarkerDecl(line)
			}
			contentLines = append(contentLines, line)
		}
		content := strings.Join(contentLines, "\n")
		if len(contentLines) > 0 {
			content += "\n"
		}
		hash := sha1Hex(content)

		markers = append(markers, core.Marker{
			ID:            id,
			Hash:          hash,
			Filepath:      storePath,
			LineNumber:    s.line,
			EndLineNumber: e.line,
		})
	}
	return markers, nil
}

// d~end(+smpair)

// blankMarkerDecl strips the D! declaration from a line, leaving only the comment prefix.
// e.g. a marker declaration line "id=foo range-start" becomes just the comment prefix
func blankMarkerDecl(line string) string {
	idx := strings.Index(line, "D!")
	if idx < 0 {
		return line
	}
	return line[:idx]
}

// d~end(+smname)

// d~start(+shash, :scanner.hash_sha1)
func sha1Hex(content string) string {
	h := sha1.Sum([]byte(content))
	return fmt.Sprintf("%x", h)
}

// d~end(+shash)

// d~start(+signorf, :scanner.ignore_file)
type driftIgnore struct {
	patterns []ignorePattern
}

type ignorePattern struct {
	raw      string
	dirOnly  bool
	hasSlash bool
}

func loadDriftIgnore(dir string) (*driftIgnore, error) {
	path := filepath.Join(dir, "drift.ignore")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &driftIgnore{}, nil
		}
		return nil, err
	}

	ig := &driftIgnore{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p := ignorePattern{raw: line}
		if strings.HasSuffix(line, "/") {
			p.dirOnly = true
			p.raw = strings.TrimSuffix(line, "/")
		}
		if strings.Contains(p.raw, "/") {
			p.hasSlash = true
		}
		ig.patterns = append(ig.patterns, p)
	}
	return ig, nil
}

func (ig *driftIgnore) matches(relPath string, isDir bool) bool {
	relPath = filepath.ToSlash(relPath)
	base := filepath.Base(relPath)
	for _, p := range ig.patterns {
		if p.dirOnly && !isDir {
			continue
		}
		var match bool
		if p.hasSlash {
			match, _ = filepath.Match(p.raw, relPath)
			if !match && !p.dirOnly && isDir && strings.HasPrefix(relPath, p.raw+"/") {
				return true
			}
		} else {
			match, _ = filepath.Match(p.raw, base)
		}
		if match {
			return true
		}
	}
	return false
}

// d~end(+signorf)

func relPath(rootDir, absPath string) string {
	rel, err := filepath.Rel(rootDir, absPath)
	if err != nil {
		return absPath
	}
	return filepath.ToSlash(rel)
}
