# comment

The comment styles for marker declarations, and the builder for the two declaration blocks. Markdown spec for the `drift/internal/comment` package. See DESIGN.md section 4.5.

## styles

`comment.For(path)` returns the comment style for a file: the text before a declaration and the text after it. The style comes from the file extension, or from the exact file name for `Makefile` and `Dockerfile`. The longest extension match wins, so `.blade.php` uses the Blade style, not the PHP style. A line style has an empty `End`; a block style has a non-empty `End`. The table is the one in DESIGN.md section 4.5. The second return value is false for an unknown file type; `drift mark` then refuses and tells the agent to write the lines by hand. The scanner finds the sigil anywhere in a line, so every style already works when an agent writes it by hand; `For` only chooses the style.

## build

`comment.Declarations(style, marker, specs)` returns the text of the `start` and `end` declarations. A start with one or two specs is one line. Three or more specs use the multi-line form, one parameter per line, and every line carries the sigil. A line style repeats the comment prefix on every line. A block style opens one comment before the first line and closes it after the `)`. The `end` declaration is always one line.
