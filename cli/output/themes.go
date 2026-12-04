package output

// d~start(+opalette, :output.color_palette)

// DefaultTheme is the one fixed palette of Drift 2.0. It uses only the 8
// standard ANSI foreground colors, and never color alone: each colored item
// also carries a word or a symbol (see output.fixed_palette).
//
//   - removed, broken, failed -> red
//   - added, clean, passed -> green
//   - changed -> magenta
//   - references and the next command -> bold
//   - everything else -> the default foreground
var DefaultTheme = Theme{
	Name:          "default",
	MarkerID:      Style{Bold: true},
	SpecID:        Style{Bold: true},
	Filepath:      Style{},
	LineNumber:    Style{},
	Hash:          Style{},
	StatusOK:      Style{Color: "32"},
	StatusWarn:    Style{Color: "35"},
	StatusError:   Style{Color: "31"},
	SectionHeader: Style{},
	Command:       Style{Bold: true},
	Hint:          Style{Bold: true},
	DiffAdd:       Style{Color: "32"},
	DiffRemove:    Style{Color: "31"},
	DiffHunk:      Style{},
	CodeComment:   Style{},
	CodeString:    Style{},
	CodeKeyword:   Style{},
	CodeNumber:    Style{},
}

// d~end(+opalette)
