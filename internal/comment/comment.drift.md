# comment

The comment styles for marker declarations, and the builder for the two declaration blocks. Markdown spec for the `drift/internal/comment` package.

## styles

`comment.For(path)` returns the comment style for a file: the text before a declaration and the text after it. The style comes from the file extension, or from the exact file name for `Makefile` and `Dockerfile`. The longest extension match wins, so `.blade.php` uses the Blade style, not the PHP style. A line style has an empty `End`; a block style has a non-empty `End`. The table:

| Comment | Languages | Extensions |
|---|---|---|
| `// d~…` | Go, C, C++, C#, Java, Kotlin, Scala, Swift, Dart, Rust, PHP | `.go`, `.c`, `.h`, `.cpp`, `.cc`, `.hpp`, `.cs`, `.java`, `.kt`, `.kts`, `.scala`, `.swift`, `.dart`, `.rs`, `.php` |
| `// d~…` | JavaScript, TypeScript, React | `.js`, `.mjs`, `.cjs`, `.jsx`, `.ts`, `.mts`, `.cts`, `.tsx` |
| `// d~…` | Sass, Less | `.scss`, `.sass`, `.less` |
| `/* d~… */` | CSS | `.css` |
| `# d~…` | Python, Ruby, shell, PowerShell, R, Perl | `.py`, `.pyi`, `.rb`, `.sh`, `.bash`, `.zsh`, `.ps1`, `.psm1`, `.r`, `.pl` |
| `# d~…` | Config and build files | `.yaml`, `.yml`, `.toml`, `.tf`, `.ini`, `Makefile`, `Dockerfile` |
| `-- d~…` | SQL, Lua, Haskell | `.sql`, `.lua`, `.hs` |
| `<!-- d~… -->` | Markdown, HTML, XML, .NET project files | `.md`, `.html`, `.htm`, `.xml`, `.svg`, `.xaml`, `.csproj`, `.fsproj`, `.vbproj`, `.props`, `.targets`, `.config`, `.resx` |
| `<!-- d~… -->` | Vue, Svelte, Astro | `.vue`, `.svelte`, `.astro` |
| `@* d~… *@` | Razor (.NET) | `.cshtml`, `.razor` |
| `{/* d~… */}` | MDX | `.mdx` |
| `{{/* d~… */}}` | Go templates | `.tmpl`, `.gotmpl` |
| `{{!-- d~… --}}` | Handlebars, Mustache | `.hbs`, `.handlebars`, `.mustache` |
| `{# d~… #}` | Jinja, Twig, Nunjucks | `.jinja`, `.jinja2`, `.j2`, `.twig`, `.njk` |
| `<%# d~… %>` | ERB, EJS | `.erb`, `.ejs` |
| `{{-- d~… --}}` | Blade (Laravel) | `.blade.php` |
| `//- d~…` | Pug | `.pug` |
| `{% comment %} d~… {% endcomment %}` | Liquid | `.liquid` |

The scanner finds the sigil anywhere in a line, so every style above already works when an agent writes it by hand; `For` only chooses the style. In a JSX or TSX file, `//` comments only work outside the markup; inside markup, the agent writes `{/* d~… */}` by hand. The second return value is false for an unknown file type; `drift mark` then refuses and tells the agent to write the lines by hand.

## build

`comment.Declarations(style, marker, specs)` returns the text of the `start` and `end` declarations. A start with one or two specs is one line. Three or more specs use the multi-line form, one parameter per line, and every line carries the sigil. A line style repeats the comment prefix on every line. A block style opens one comment before the first line and closes it after the `)`. The `end` declaration is always one line.
