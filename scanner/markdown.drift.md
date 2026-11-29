# markdown

## module_file

A Markdown spec file is a CommonMark document. Its first top-level level-one heading names the module. Both ATX (`# auth`) and setext (`auth` underlined with `===`) headings work. The module name must be a lowercase slug: a-z, 0-9, underscore, or hyphen.

A file has exactly one level-one heading. A UTF-8 BOM at the start of the file is ignored. A leading YAML (`---`) or TOML (`+++`) frontmatter block is skipped. Heading-like lines inside code blocks, list items, blockquotes, or HTML blocks are not module headings.

See scanner.markdown_spec_section.

## spec_section

A top-level level-two heading starts a spec. Its visible heading text is the spec's local ID and must also be a lowercase slug. Level-three and deeper headings are part of the spec text. Two specs with the same local ID in one file are an error.

The text of a spec is the source between its heading and the next top-level level-two heading. The parser removes leading and trailing blank lines. The parser normalises line endings to LF before it parses and hashes. A CRLF checkout therefore hashes the same as an LF checkout.

Code blocks, lists, blockquotes, and HTML blocks inside the section stay part of the spec text.

## imports_section

A level-two heading named "Imports" declares imports, not a spec. Each Markdown link in that section points to a spec file. A relative path resolves from the importing file. Percent-encoded paths are decoded.

Both `*.drift.md` and `*.drift.xml` targets are accepted. One import graph can mix the two formats. Import cycles, duplicate module names, missing import paths, and absolute import paths are errors.

The importer follows the same rules as [scanner.import_loader](./scanner.drift.xml#import_loader).

## entry_file

A project has one entry spec file: `main.drift.md` or `main.drift.xml`.

A Markdown entry file must start with a level-one heading `main`. A Markdown module file that is not the entry takes its module name from its level-one heading.

If both entry files exist in the scan root, the scanner returns an error that names both files. It does not choose one.

## ref_link

A Markdown link is a spec reference when its target names a spec section. The forms are `#localid` for the same file, and `path.drift.md#localid` or `path.drift.xml#localid` for another file. The link label is the ref label. CommonMark link forms work: inline links, reference-style links, titles, nested brackets, and angle-bracket destinations. Percent-encoded paths are decoded.

A link to a spec file with no `#spec_id` target is an error. So is an unclosed HTML comment. A citation must not vanish silently.

Ordinary links, images, autolinks, raw HTML links, and links inside code spans, code blocks, or HTML blocks are prose. They do not create edges.

The canonical text replaces each ref link with its visible label and removes link reference definitions. Renaming a target therefore does not change the citing spec's hash. A ref to a file outside the import graph becomes an unqualified target and surfaces as a broken edge.

## commonmark_only

Markdown specs are parsed as CommonMark 0.31.2. GFM extensions are not enabled: tables, strikethrough, task lists, and link autolinking add no behavior that Drift uses. Drift reads the raw section text, and only Markdown links make refs, so those extensions cannot change a spec, an edge, or a hash.

GFM is a host-specific extension set. CommonMark is the common core that every Markdown tool follows. A spec file must read the same in every renderer.

Do not enable GFM without a spec change and a test that hashes and edges are unchanged.

## content_read

ReadSpecContent accepts a Markdown spec file path. It returns the raw trimmed text of the section whose local ID matches the requested spec ID. It does not remove or rewrite links. This matches the XML contract in scanner.spec_content_read.

See also: scanner.markdown_module_file, scanner.markdown_spec_section, scanner.markdown_imports_section, scanner.markdown_entry_file, scanner.markdown_ref_link, scanner.import_loader.
