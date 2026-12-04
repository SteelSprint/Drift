# lines

Drift 2.0 declarations in code files. `ParseDeclarations` reads them. The 1.x scanner does not call it yet. The design is in `DESIGN.md` section 4.10.

## sigil

`d~` is the Drift sigil. The character before `d` must not be a letter, a digit, or `_`. So `ID~start` and `AND~end` are not declarations, and `//d~start(...)` is one. The match is case-sensitive: `D~` is not the sigil. On a line, the text from the sigil to the end of the line belongs to Drift. The text before the sigil belongs to the host file, for example a comment opener or code.

## shape

A declaration is `d~<command>(<parameters>)`. The parentheses are always required, also when there are no parameters. Spaces and tabs are allowed between the sigil, the command, `(`, the parameters, the commas, and `)`, and they have no meaning. A sigil with no command is an error. A command with no `(` is an error, and the message shows the form with parentheses.

## commands

The commands are `start`, `end`, `ignoreStart`, and `ignoreEnd`. The match is case-sensitive. An unknown command is an error. If one command is a case-insensitive match, or is within two edits of the unknown word, the message says "Did you mean" with that command. Otherwise the message lists the four commands.

## multiline

A declaration is open from `(` to the first `)`. When a line ends inside an open declaration, the next line must contain the sigil, and the text after it continues the parameters. A line without the sigil inside an open declaration is an error, also a blank line, and so is the end of the file. The error names the line and tells the reader to continue the declaration with `d~`. Line breaks inside a declaration count as whitespace, so a parameter cannot span two lines.

## parameters

Parameters are separated by commas. Whitespace around a parameter is removed. Empty parentheses mean no parameters. Every other empty parameter is an error, which includes a trailing comma before `)`, a leading comma, and `,,`. A parameter with whitespace inside is an error, because a comma is missing, and the message says to separate parameters with commas. A parameter that starts with `+` is a marker. A parameter that starts with `:` is a spec link in the form `:module.spec`. A link with no dot is an error, and the message says that a link must name a spec, as in `:core.<spec>`. A link with more than one dot is an error. Any other parameter is an error. The order of the parameters does not matter.

## counts

`start` takes exactly one marker and zero or more spec links. `end` takes exactly one marker and no spec links. `ignoreStart` and `ignoreEnd` take no parameters. The same spec twice in one `start` declaration is an error, and the message names the spec.

## after_close

The text after the `)` that closes a declaration is ignored, so a comment closer such as `-->` or `*/` can follow it. A second sigil after `)` on the same line is an error: one declaration per line.

## id_rule

Marker, module, and spec IDs match `^[a-z0-9][a-z0-9_-]*$`. An ID that breaks the rule is an error. If its lowercase form follows the rule, the message says that IDs are lowercase and shows the lowercase form.

## pairing

Each marker has one `start` and one `end` declaration in the same file, and the `end` comes after the `start`. A second `start` or a second `end` for one marker is an error that names the first line. A `start` without an `end`, an `end` without a `start`, and an `end` before its `start` are errors. Regions of different markers may nest or overlap.

## ignore_spans

`ignoreStart()` and `ignoreEnd()` enclose a span of lines that are not Drift lines. Inside the span, Drift reads only the command word after each sigil. `ignoreEnd` is read as a declaration and closes the span. `ignoreStart` is an error. Every other sigil in the span is not read. An `ignoreStart()` inside a span, an `ignoreEnd()` with no open span, and a span that is still open at the end of the file are errors.

## locations

For each marker, the parser reports the line of the sigil that opens the `start` declaration, the first line of the region, and the line of the sigil that opens the `end` declaration. All line numbers are 1-based. The region starts on the line after the line that holds the `)` of the `start` declaration, so the whole declaration is outside the region, and its links do not change the marker's hash. The region ends on the line before the `end` declaration.

## hash_rule

A marker's content is its region lines, each followed by a newline, and its hash is the SHA-1 of that content. The parser returns both. A region with no lines hashes the empty string. On every Drift line inside a region, the text from the sigil to the end of the line is removed, and the text before the sigil stays. Every line stays a line. The Drift lines are the lines of every parsed declaration, also the ignore declarations. Lines inside an ignore span are not Drift lines, so they are hashed as they are. For a one-line nested declaration, this is the same as the 1.x rule, which keeps the text before `D!`. So a line added to a nested declaration changes the outer hash, and a change to the links on an existing line does not.

## line_endings

Lines are split on `\n`, and a final empty line after the last `\n` is dropped. A `\r` before `\n` is removed before a line is parsed. In the hashed content, a line that is not a Drift line keeps its `\r`, as in 1.x.

## errors

Every parse error starts with the file path and the 1-based line of the problem, also when the problem is on a continuation line. Every parse error wraps `ErrDeclaration`, so callers can test for it with `errors.Is`.
