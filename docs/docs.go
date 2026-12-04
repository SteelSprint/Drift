package docs

import "embed"

// d~start(+idocs, :docspkg.embed)

// Files holds the user documentation, embedded at build time so the installed
// binary always matches. The same files are the repository's docs/ folder, so
// GitHub shows the same text. See docs.command.
//
//go:embed *.md
var Files embed.FS

// d~end(+idocs)
