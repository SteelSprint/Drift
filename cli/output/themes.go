package output

// d~start(+othms, :output.built_in_themes, :output_impl.theme_definitions)

// AllThemes maps theme names to Theme values. lookupTheme looks up by name
// (case-sensitive). Unknown names return (Theme{}, false); callers fall back
// to DefaultTheme.
var AllThemes = map[string]Theme{
	"default":         DefaultTheme,
	"minimal":         MinimalTheme,
	"monochrome":      MonochromeTheme,
	"high-contrast":   HighContrastTheme,
	"dark":            DarkTheme,
	"light":           LightTheme,
	"protanopia":      ProtanopiaTheme,
	"solarized-dark":  SolarizedDarkTheme,
	"solarized-light": SolarizedLightTheme,
	"gruvbox":         GruvboxTheme,
	"nord":            NordTheme,
	"dracula":         DraculaTheme,
}

func lookupTheme(name string) (Theme, bool) {
	t, ok := AllThemes[name]
	return t, ok
}

// DefaultTheme is the vibrant bright-ANSI theme. Bright colors (91-97) for
// maximum saturation. Marker/spec IDs in blue/magenta bold for distinct
// visual identity. Metadata (filepaths, hashes, line numbers) dimmed.
var DefaultTheme = Theme{
	Name:          "default",
	MarkerID:      Style{Color: "94", Bold: true},
	SpecID:        Style{Color: "95", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "92"},
	StatusWarn:    Style{Color: "93"},
	StatusError:   Style{Color: "91"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "92"},
	Hint:          Style{Color: "96"},
	DiffAdd:       Style{Color: "92"},
	DiffRemove:    Style{Color: "91"},
	DiffHunk:      Style{Color: "96", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "92"},
	CodeKeyword:   Style{Color: "96"},
	CodeNumber:    Style{Color: "93"},
}

// MinimalTheme uses only basic status colors (green/yellow/red from the
// 31-37 range). Everything else — IDs, filepaths, hashes — is unstyled.
var MinimalTheme = Theme{
	Name:          "minimal",
	StatusOK:      Style{Color: "32"},
	StatusWarn:    Style{Color: "33"},
	StatusError:   Style{Color: "31"},
	SectionHeader: Style{Bold: true},
	DiffAdd:       Style{Color: "32"},
	DiffRemove:    Style{Color: "31"},
	DiffHunk:      Style{Color: "36"},
	CodeComment:   Style{Dim: true},
}

// MonochromeTheme uses zero color — only bold and dim for hierarchy.
var MonochromeTheme = Theme{
	Name:          "monochrome",
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	SectionHeader: Style{Bold: true},
	DiffHunk:      Style{Bold: true},
	CodeComment:   Style{Dim: true},
}

// HighContrastTheme is like Default but with no dimming — metadata gets
// bright cyan instead of dim, for maximum visibility.
var HighContrastTheme = Theme{
	Name:          "high-contrast",
	MarkerID:      Style{Color: "94", Bold: true},
	SpecID:        Style{Color: "95", Bold: true},
	Filepath:      Style{Color: "96"},
	LineNumber:    Style{Color: "96"},
	Hash:          Style{Color: "96"},
	StatusOK:      Style{Color: "92"},
	StatusWarn:    Style{Color: "93"},
	StatusError:   Style{Color: "91"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "92"},
	Hint:          Style{Color: "96"},
	DiffAdd:       Style{Color: "92"},
	DiffRemove:    Style{Color: "91"},
	DiffHunk:      Style{Color: "96", Bold: true},
	CodeComment:   Style{Color: "96"},
	CodeString:    Style{Color: "92"},
	CodeKeyword:   Style{Color: "96"},
	CodeNumber:    Style{Color: "93"},
}

// DarkTheme is tuned for dark terminal backgrounds — bright colors that
// pop against dark surfaces.
var DarkTheme = Theme{
	Name:          "dark",
	MarkerID:      Style{Color: "94", Bold: true},
	SpecID:        Style{Color: "95", Bold: true},
	Filepath:      Style{Color: "96"},
	LineNumber:    Style{Color: "96"},
	Hash:          Style{Color: "96"},
	StatusOK:      Style{Color: "92"},
	StatusWarn:    Style{Color: "93"},
	StatusError:   Style{Color: "91"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "92"},
	Hint:          Style{Color: "96"},
	DiffAdd:       Style{Color: "92"},
	DiffRemove:    Style{Color: "91"},
	DiffHunk:      Style{Color: "96", Bold: true},
	CodeComment:   Style{Color: "96"},
	CodeString:    Style{Color: "92"},
	CodeKeyword:   Style{Color: "96"},
	CodeNumber:    Style{Color: "93"},
}

// LightTheme is tuned for light terminal backgrounds — basic colors (31-37)
// that read well on white/light surfaces, no dimming (dim is invisible on
// light backgrounds).
var LightTheme = Theme{
	Name:          "light",
	MarkerID:      Style{Color: "34", Bold: true},
	SpecID:        Style{Color: "35", Bold: true},
	Filepath:      Style{Color: "36"},
	LineNumber:    Style{Color: "36"},
	Hash:          Style{Color: "36"},
	StatusOK:      Style{Color: "32"},
	StatusWarn:    Style{Color: "33"},
	StatusError:   Style{Color: "31"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "32"},
	Hint:          Style{Color: "36"},
	DiffAdd:       Style{Color: "32"},
	DiffRemove:    Style{Color: "31"},
	DiffHunk:      Style{Color: "36", Bold: true},
	CodeComment:   Style{Color: "36"},
	CodeString:    Style{Color: "32"},
	CodeKeyword:   Style{Color: "34"},
	CodeNumber:    Style{Color: "33"},
}

// ProtanopiaTheme avoids red/green entirely — uses blue/yellow/cyan which
// protanopes (red-green color blind) distinguish reliably.
var ProtanopiaTheme = Theme{
	Name:          "protanopia",
	MarkerID:      Style{Color: "94", Bold: true},
	SpecID:        Style{Color: "95", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "94"},
	StatusWarn:    Style{Color: "93"},
	StatusError:   Style{Color: "93"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "94"},
	Hint:          Style{Color: "96"},
	DiffAdd:       Style{Color: "96"},
	DiffRemove:    Style{Color: "93"},
	DiffHunk:      Style{Color: "96", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "96"},
	CodeKeyword:   Style{Color: "94"},
	CodeNumber:    Style{Color: "93"},
}

// SolarizedDarkTheme uses the Solarized Dark palette by Ethan Schoonover (MIT).
var SolarizedDarkTheme = Theme{
	Name:          "solarized-dark",
	MarkerID:      Style{Color: "38;5;33", Bold: true},
	SpecID:        Style{Color: "38;5;162", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "38;5;100"},
	StatusWarn:    Style{Color: "38;5;136"},
	StatusError:   Style{Color: "38;5;124"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "38;5;100"},
	Hint:          Style{Color: "38;5;37"},
	DiffAdd:       Style{Color: "38;5;100"},
	DiffRemove:    Style{Color: "38;5;124"},
	DiffHunk:      Style{Color: "38;5;37", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "38;5;100"},
	CodeKeyword:   Style{Color: "38;5;33"},
	CodeNumber:    Style{Color: "38;5;136"},
}

// SolarizedLightTheme uses the Solarized Light palette by Ethan Schoonover (MIT).
var SolarizedLightTheme = Theme{
	Name:          "solarized-light",
	MarkerID:      Style{Color: "38;5;26", Bold: true},
	SpecID:        Style{Color: "38;5;96", Bold: true},
	Filepath:      Style{Color: "38;5;244"},
	LineNumber:    Style{Color: "38;5;244"},
	Hash:          Style{Color: "38;5;244"},
	StatusOK:      Style{Color: "38;5;64"},
	StatusWarn:    Style{Color: "38;5;100"},
	StatusError:   Style{Color: "38;5;88"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "38;5;64"},
	Hint:          Style{Color: "38;5;30"},
	DiffAdd:       Style{Color: "38;5;64"},
	DiffRemove:    Style{Color: "38;5;88"},
	DiffHunk:      Style{Color: "38;5;30", Bold: true},
	CodeComment:   Style{Color: "38;5;244"},
	CodeString:    Style{Color: "38;5;64"},
	CodeKeyword:   Style{Color: "38;5;26"},
	CodeNumber:    Style{Color: "38;5;100"},
}

// GruvboxTheme uses the Gruvbox Dark palette by Pavel Pertsev (MIT).
var GruvboxTheme = Theme{
	Name:          "gruvbox",
	MarkerID:      Style{Color: "38;5;109", Bold: true},
	SpecID:        Style{Color: "38;5;175", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "38;5;142"},
	StatusWarn:    Style{Color: "38;5;214"},
	StatusError:   Style{Color: "38;5;203"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "38;5;142"},
	Hint:          Style{Color: "38;5;108"},
	DiffAdd:       Style{Color: "38;5;142"},
	DiffRemove:    Style{Color: "38;5;203"},
	DiffHunk:      Style{Color: "38;5;108", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "38;5;142"},
	CodeKeyword:   Style{Color: "38;5;108"},
	CodeNumber:    Style{Color: "38;5;208"},
}

// NordTheme uses the Nord palette by Sven Greb / arcticicestudio (MIT).
var NordTheme = Theme{
	Name:          "nord",
	MarkerID:      Style{Color: "38;5;110", Bold: true},
	SpecID:        Style{Color: "38;5;139", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "38;5;108"},
	StatusWarn:    Style{Color: "38;5;179"},
	StatusError:   Style{Color: "38;5;174"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "38;5;108"},
	Hint:          Style{Color: "38;5;38"},
	DiffAdd:       Style{Color: "38;5;108"},
	DiffRemove:    Style{Color: "38;5;174"},
	DiffHunk:      Style{Color: "38;5;38", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "38;5;108"},
	CodeKeyword:   Style{Color: "38;5;110"},
	CodeNumber:    Style{Color: "38;5;179"},
}

// DraculaTheme uses the Dracula palette by Zeno Rocha (MIT).
var DraculaTheme = Theme{
	Name:          "dracula",
	MarkerID:      Style{Color: "38;5;117", Bold: true},
	SpecID:        Style{Color: "38;5;212", Bold: true},
	Filepath:      Style{Dim: true},
	LineNumber:    Style{Dim: true},
	Hash:          Style{Dim: true},
	StatusOK:      Style{Color: "38;5;84"},
	StatusWarn:    Style{Color: "38;5;215"},
	StatusError:   Style{Color: "38;5;203"},
	SectionHeader: Style{Bold: true},
	Command:       Style{Color: "38;5;84"},
	Hint:          Style{Color: "38;5;141"},
	DiffAdd:       Style{Color: "38;5;84"},
	DiffRemove:    Style{Color: "38;5;203"},
	DiffHunk:      Style{Color: "38;5;141", Bold: true},
	CodeComment:   Style{Dim: true},
	CodeString:    Style{Color: "38;5;84"},
	CodeKeyword:   Style{Color: "38;5;141"},
	CodeNumber:    Style{Color: "38;5;215"},
}

// d~end(+othms)
