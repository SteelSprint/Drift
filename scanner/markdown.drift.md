# markdown

## module_file

A Markdown spec file is a normal Markdown document. Its first level-one heading names the module, for example `# auth`. The module name must be a lowercase slug: a-z, 0-9, underscore, or hyphen. A file without a level-one heading is an error. A UTF-8 BOM at the start of the file is ignored. A level-one or level-two heading inside a fenced code block is prose, not a heading. Spec file extensions match without regard to case, so a Windows checkout with an upper-case extension still parses.

A level-two heading starts a spec section. Its heading text is the spec's local ID and must also be a lowercase slug. Level-three and deeper headings are part of the spec text. Two spec sections with the same local ID in one file are an error.

See scanner.markdown_spec_section.

## spec_section

The text of a spec section is every line after its level-two heading up to the next level-two heading. The parser removes leading and trailing blank lines. Internal blank lines and deeper headings stay.

The parser normalises line endings to LF before it parses and hashes. A CRLF checkout therefore hashes the same as an LF checkout.

The scanner hashes the canonical text. `drift show`, `drift diff`, and baseline snapshots read the raw section text, with links kept verbatim.

See scanner.markdown_ref_link and scanner.spec_content_read.

## imports_section

A level-two heading named "Imports" declares imports, not a spec. Each Markdown link in that section points to a spec file. A relative path resolves from the importing file.

Both `*.drift.md` and `*.drift.xml` targets are accepted. One import graph can mix the two formats. Import cycles, duplicate module names, missing import paths, and absolute import paths are errors.

The importer follows the same rules as [scanner.import_loader](./scanner.drift.xml#import_loader).

## entry_file

A project has one entry spec file: `main.drift.md` or `main.drift.xml`.

A Markdown entry file must start with the heading `# main`. A Markdown module file that is not the entry takes its module name from its level-one heading.

If both entry files exist in the scan root, the scanner returns an error that names both files. It does not choose one.

## ref_link

A Markdown link is a spec reference when its target names a spec section. The forms are `#localid` for the same file, and `path.drift.md#localid` or `path.drift.xml#localid` for another file. The link label is the ref label.

Ordinary links, images, escaped brackets, links inside fenced code blocks, links inside inline code spans, and links inside HTML comments are prose. They do not create edges.

An angle-bracket destination is supported, including one with spaces. Any other link syntax the parser cannot read fails the scan with the line number. This covers reference-style links and definitions, link titles, nested brackets, and bare paths with spaces. A silent miss would drop a citation and still report clean, so the parser rejects it instead.

The canonical text replaces each ref link with its label. Renaming a target therefore does not change the citing spec's hash. A ref to a file outside the import graph becomes an unqualified target and surfaces as a broken edge.

## content_read

ReadSpecContent accepts a Markdown spec file path. It returns the raw trimmed text of the section whose local ID matches the requested spec ID. It does not remove or rewrite links. This matches the XML contract in scanner.spec_content_read.

See also: scanner.markdown_module_file, scanner.markdown_spec_section, scanner.markdown_imports_section, scanner.markdown_entry_file, scanner.markdown_ref_link.
