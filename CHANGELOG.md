## [v1.3.2](https://github.com/nao1215/markdown/compare/v1.3.1...v1.3.2) (2026-12-24)

This release fixes a vulnerability in the badge methods. The output changes only for badge text that holds a character the URL cannot hold. No exported symbol changes.

### Security

* `RedBadge`, `YellowBadge`, `GreenBadge`, `BlueBadge` and their `f` variants wrote their text into the badge URL as is. Text from a third party that held a `)` could end the URL and add links and images of its own. A space or a parenthesis, as in `coverage 96%`, made the badge render as plain text. Characters that cannot stand in the URL are now percent-encoded. Dashes, underscores and text that is already percent-encoded are written as before.

## [v1.3.1](https://github.com/nao1215/markdown/compare/v1.3.0...v1.3.1) (2026-12-22)

This release fixes output from `CodeBlocks` and `CustomTable` that rendered wrongly or varied with the environment, which the v1 stability note allows in a patch release. It also lowers the required Go version to 1.23. No exported symbol changes. If you commit generated documents, check the padding of `CustomTable` tables after updating.

### Fixed

* `CodeBlocks` closed early when its text held a line of three or more backticks, and the rest of the text was rendered as Markdown. The fence is now one backtick longer than the longest line that would close it. Text without such a line keeps the three-backtick fence and its output. A fence behind one tab also gets the longer fence. It would not close the block at the top level, but it does once the block is put in a quote.
* `CustomTable` without rows wrote only the header line, which renders as text. It now writes the delimiter row as well, as `Table` does.
* `TableOptions.AutoFormatHeaders` also rewrote the cells of the rows, so `userName` in a row became `USER NAME`. It now formats the header only.
* `CustomTable` wrote different bytes for the same table depending on where it ran. The width of a tab came from the terminal, `TABWIDTH`, `.editorconfig` and the files in the working directory, and was usually 4 or 8 spaces. Characters such as `…` and `①` were padded as two columns under `RUNEWIDTH_EASTASIAN=1`, or under a Chinese, Japanese or Korean locale outside a terminal it knew. A tab is now always 4 spaces and those characters one column, as they were in the root of a Go module with neither set.

### Changed

* markdown now requires Go 1.23 or later (was 1.26).
* `CustomTable` no longer uses tablewriter, so importing markdown no longer pulls in tablewriter and the 10 modules behind it. clipperhouse/displaywidth, which tablewriter already used to measure text, stays. Apart from the fixes above, the output is byte for byte the same.
* The godoc of `TableOptions.AutoWrapText` now says that it has no effect, as was already the case in v1.3.0.

## [v1.3.0](https://github.com/nao1215/markdown/compare/v1.2.0...v1.3.0) (2026-12-04)

This release adds one function, `EscapeText`. Every existing method writes the same bytes as in v1.2.0, and no exported symbol changes.

### Added

* `EscapeText`, which puts a backslash before every ASCII punctuation character so that a renderer shows text from users or other programs as written. `PlainText`, the headings, the lists and the other text methods keep writing their input unchanged, so Markdown in it is rendered; until now the package had no helper to show one string literally. Whitespace is left alone: line breaks and leading spaces or tabs keep their Markdown meaning.

### Changed

* The package documentation and the `PlainText` godoc now say that text is written as is, and point to `EscapeText` and `EscapeTableCell`.

## [v1.2.0](https://github.com/nao1215/markdown/compare/v1.1.3...v1.2.0) (2026-12-02)

This release adds one opt-in option, `WithUnixLineEndings`. Documents built without it are byte for byte the same as in v1.1.3, and no exported symbol changes.

### Added

* `WithUnixLineEndings`, an option for `NewMarkdown` that makes `String` and `Build` end every line with `\n` on every platform, including any `\r\n` the caller passed in. Without it the output is unchanged: `\r\n` on Windows, `\n` elsewhere.

### Changed

* New golden files and read-back tests cover documents put together from several builders: `CustomTable` with both options off and a cell longer than 80 characters, `Details` whose body is another document holding a list, a diff block, a mermaid diagram and a quote, a badge right after a list item, and tables whose cells hold `Bold(Link(...))` and `Link(...)`.
* New examples show a fenced code block inside `Details` and a flowchart built with `io.Discard` and embedded with `CodeBlocks`, whose link text holds a `|`.
* The mermaid render check (`scripts/mermaid-check`, development only) pins its transitive ws to 8.23.0, the first 8.x release that fixes CVE-2026-140009.
* Mutation testing runs gomagi instead of gremlins, on every package of each pull request that changes Go code rather than only the lines it changes; the run takes 13 seconds locally and scores 91.47%.

## [v1.1.3](https://github.com/nao1215/markdown/compare/v1.1.2...v1.1.3) (2026-11-19)

This release fixes two outputs that rendered as something other than what the call described, which the v1 stability note allows in a patch release. Every other generated byte and the exported API are the same as v1.1.2.

### Fixed

* `HorizontalRule` right after a line of text (`PlainText("Above").HorizontalRule()`) wrote `Above` and `---` on consecutive lines, which markdown reads as a setext heading: the text became an H2 and the rule disappeared. A blank line now separates them. After headings, lists, tables, code blocks and blank lines the output is unchanged.
* Table of contents links keep the characters GitHub keeps in a heading anchor: `_` and other connector punctuation, and combining marks. `## snake_case option` linked to `#snakecase-option` instead of `#snake_case-option`, and headings in scripts that use combining marks (Devanagari, decomposed accents) linked to anchors the page did not have.

### Changed

* CI scans the repository with gosec and Trivy on every pull request (Trivy covers dependency vulnerabilities, committed secrets and misconfigurations, and also runs daily). Workflow actions are recorded in `.github/workflows/actions.lock`, which CI verifies against the pinned commits.
* gitleaks now also scans pushes to main, not only pull requests, and skips Dependabot runs.
* Property-based tests (rapid, with goldmark reading the output back) check escaped tables, lists, headings and code blocks for generated input, and a metamorphic test checks that `WithBlockSpacing` never changes which blocks a document parses into. rapid is a test-only dependency.
* Mutation testing (gremlins) runs on the lines each pull request changes and weekly on every package; the first full run killed 91.84% of the mutants.
* A new push to a pull request cancels the CI runs of the previous commit, the unit tests run with `-count=1` so a restored build cache cannot replay old results, and govulncheck is pinned at v1.10.0.
* golang.org/x/sys is v0.50.0 and goccy/go-json v0.12.0 (indirect, through tablewriter). The Go minimum stays 1.26.
* Releases now attach a source archive, `checksums.txt`, a keyless cosign signature of the checksums and the build provenance of the archive to the GitHub Release. See "Verifying releases" in the README.

## [v1.1.2](https://github.com/nao1215/markdown/compare/v1.1.1...v1.1.2) (2026-11-09)

This release changes no library code: the exported API and the generated bytes are the same as v1.1.1. It updates the indirect dependencies that the library links.

### Changed

* golang.org/x/sys is v0.49.0 (indirect, through fatih/color and tablewriter). The Go minimum stays 1.26.
* The other indirect dependencies of tablewriter are updated: goccy/go-json v0.11.2, mattn/go-colorable v0.1.16, mattn/go-runewidth v0.0.31 and olekukonko/ll v0.1.9.
* github.com/yuin/goldmark, used only by the tests that parse the generated markdown, is v1.8.7 (was v1.8.6).
* The mermaid render check (`scripts/mermaid-check`, development only) pins its transitive dompurify, katex, undici and zod to the first releases that fix their published advisories.
* CI checks that every dependency linked on Linux, Windows and macOS carries a license that allows redistribution (go-licenses v2.0.1).

## [v1.1.1](https://github.com/nao1215/markdown/compare/v1.1.0...v1.1.1) (2026-09-28)

This release changes no library code: the exported API and the generated bytes are the same as v1.1.0. It carries the repository's supply-chain hardening.

### Changed

* Workflow tokens are least-privilege: every workflow defaults to read-only contents, only the job that creates the GitHub Release is granted `contents: write`, and the other write permissions (pull request comments, code scanning upload, OIDC) are granted per job, only to the jobs that use them [#213](https://github.com/nao1215/markdown/pull/213)
* CodeQL and OpenSSF Scorecard run on the repository, and the README shows the Scorecard badge [#213](https://github.com/nao1215/markdown/pull/213) [#214](https://github.com/nao1215/markdown/pull/214)
* govulncheck scans pull requests, main and a daily schedule [#216](https://github.com/nao1215/markdown/pull/216)
* golangci-lint in CI is v2.14.0 [#215](https://github.com/nao1215/markdown/pull/215)

## [v1.1.0](https://github.com/nao1215/markdown/compare/v1.0.0...v1.1.0) (2026-09-21)

### Changed

* markdown now requires Go 1.26 or later (was 1.23). golang.org/x/sys v0.48.0, which fatih/color and tablewriter pull in, declares `go 1.26.0`, and Go 1.26 and 1.27 are the two releases the Go team still supports. The exported API and the generated bytes are unchanged.

## [v1.0.0](https://github.com/nao1215/markdown/compare/v0.13.0...v1.0.0) (2026-08-13)

**From this release the exported API and the generated bytes are stable.** Within
v1.x nothing exported is removed, renamed or re-signatured, and every builder
keeps producing byte-for-byte identical output; the only exception is output
that is objectively wrong, which is fixed in a patch release with the reasoning
recorded here. [doc/v1-api-audit.md](doc/v1-api-audit.md) is the inventory of
the exported symbols they cover.

### Added: mermaid diagram types

* Timeline [#149](https://github.com/nao1215/markdown/pull/149)
* Sankey [#150](https://github.com/nao1215/markdown/pull/150)
* Radar [#151](https://github.com/nao1215/markdown/pull/151)
* Treemap [#153](https://github.com/nao1215/markdown/pull/153)
* C4 context [#156](https://github.com/nao1215/markdown/pull/156)
* Venn [#182](https://github.com/nao1215/markdown/pull/182)
* Wardley map [#183](https://github.com/nao1215/markdown/pull/183)

### Added: API

* `EscapeTableCell`, and `TableSet.EscapeCells` to apply it to a whole table [#113](https://github.com/nao1215/markdown/pull/113)
* `WithBlockSpacing`, and with it the `Option` parameter on `NewMarkdown` [#111](https://github.com/nao1215/markdown/pull/111)
* `Markdown.BlankLine`, the clearer name for `LF` [#111](https://github.com/nao1215/markdown/pull/111)
* `Error` on the entity relationship, flowchart and pie chart builders, which every other builder already had [#176](https://github.com/nao1215/markdown/pull/176)
* Flowchart subgraphs, direction, and the styling the other builders have [#181](https://github.com/nao1215/markdown/pull/181)

### Fixed: output that did not render

Each of these replaced output that mermaid refused to draw or that GitHub read
as something other than what the call described. Labels that already rendered
are untouched, which the golden files enforce.

* A quotation mark lost a flowchart, a pie chart, an entity relationship diagram [#157](https://github.com/nao1215/markdown/pull/157) [#159](https://github.com/nao1215/markdown/pull/159) [#161](https://github.com/nao1215/markdown/pull/161)
* A colon cut a gantt task name short, ended a class statement, ended a state note [#162](https://github.com/nao1215/markdown/pull/162) [#163](https://github.com/nao1215/markdown/pull/163) [#168](https://github.com/nao1215/markdown/pull/168)
* Each user journey field lost a different set of characters, including a comma that split one actor into two [#164](https://github.com/nao1215/markdown/pull/164)
* Shape delimiters lost a mindmap; a kanban card label was rejected rather than encoded [#166](https://github.com/nao1215/markdown/pull/166) [#167](https://github.com/nao1215/markdown/pull/167)
* An xy chart label of non-ASCII text went out unquoted and lost the chart [#165](https://github.com/nao1215/markdown/pull/165)
* A sequence diagram read a hyphen in a participant name as an arrow, and a "#" in a message as a comment [#169](https://github.com/nao1215/markdown/pull/169)
* A quadrant chart could not read most punctuation in any of its labels [#170](https://github.com/nao1215/markdown/pull/170)
* Front matter titles are quoted, and control characters in them escaped, so YAML cannot swallow a title [#117](https://github.com/nao1215/markdown/pull/117)
* Table alignment, nil writers, the table of contents indent, and line endings on Windows [#110](https://github.com/nao1215/markdown/pull/110) [#112](https://github.com/nao1215/markdown/pull/112)
* A class annotation is emitted inside the class body, where GitHub accepts it [#115](https://github.com/nao1215/markdown/pull/115)
* The index links to markdown files relative to itself, with URL separators [#142](https://github.com/nao1215/markdown/pull/142)

Extending the probe set past the first measurement found more, fixed the same
way [#187](https://github.com/nao1215/markdown/issues/187):

* A raw line break in a label lost or silently corrupted every diagram type
  that accepts one; it is written as `<br/>`, or as `#10;` where that is the
  form the drawing decodes
* A `~`, `@` or `^` lost a quadrant chart; a `+` or `@` lost a sequence
  diagram from its participant name; a `^` in kanban metadata lost the board
* A `<` in a title was eaten by the renderer's sanitizer along with the rest;
  it is written as `#60;` in the title statements that decode it
* A timeline colon was drawn as `&:`, a `#` cut a period short, and `%%` lost
  a whole line — the timeline package was the one type the probe had missed
* A backslash in a quoted class, xy chart, packet, block, git graph or
  requirement string was drawn as `&\`, the half decoded HTML form; it is
  written as `#92;`, which draws the character
* An `&`, `<` or `>` in a git graph or xy chart string was drawn as the
  literal text `&amp;`, `&lt;` or `&gt;`; a `<` in a block label or a
  requirement name was read as an opening tag and ate the rest; a `"` in a
  packet field or an xy chart title was drawn as the literal `&quot;` — each
  is written as the entity form its drawing decodes
* The renderer check now asserts, character by character, that everything an
  edge-case document declares actually reaches the rendered SVG text; parse
  and render alone had let each of the above ship

`mermaid/arch` is the one place a label still cannot carry punctuation:
mermaid's `architecture-beta` grammar accepts only `[A-Za-z0-9_ ]` and refuses
its own escape form, so there is nothing to encode to. The package documentation
says so [#171](https://github.com/nao1215/markdown/pull/171). A sankey node
name refuses `<`, tab and zero-width characters along with non-ASCII text, and
a front matter title draws every escape of `<` as literal text, so those two
limits are documented the same way.

A mermaid title that is not valid UTF-8 is reinterpreted rather than mangled,
which is documented rather than changed [#155](https://github.com/nao1215/markdown/pull/155).

### Documentation

* A godoc example for every exported symbol, 705 of them, each output-verified [#174](https://github.com/nao1215/markdown/pull/174) [#175](https://github.com/nao1215/markdown/pull/175)
* [doc/v1-api-audit.md](doc/v1-api-audit.md): every exported symbol and its verdict [#176](https://github.com/nao1215/markdown/pull/176)
* Every README example reproduces the file it links to, and a test keeps it that way [#173](https://github.com/nao1215/markdown/pull/173)

### Tests and CI

* Golden files pin the output of every builder [#135](https://github.com/nao1215/markdown/pull/135)
* The generated markdown is read back with a GFM parser [#143](https://github.com/nao1215/markdown/pull/143)
* Fuzzing over the quoting and escaping boundaries, with a parser as the oracle [#145](https://github.com/nao1215/markdown/pull/145)
* Every committed mermaid diagram is drawn by the real renderer in CI, including one document per diagram type whose every label holds the punctuation that type can carry [#147](https://github.com/nao1215/markdown/pull/147) [#172](https://github.com/nao1215/markdown/pull/172)
* Pull requests are rejected for incompatible API changes [#138](https://github.com/nao1215/markdown/pull/138) [#152](https://github.com/nao1215/markdown/pull/152)
* The error handling every builder shares is pinned in one place [#141](https://github.com/nao1215/markdown/pull/141)
* Tests live in one file per package rather than one per viewpoint [#154](https://github.com/nao1215/markdown/pull/154)

### Upgrading from v0.13.0

**Your code needs no change.** The exported API gained 112 symbols and lost none;
the only signature that changed is `NewMarkdown`, which gained a variadic
options parameter, so every existing call site still compiles. Only code that
assigned the function itself to a `func(io.Writer) *Markdown` variable is
affected.

**Your regenerated documents will differ**, and not only where the old output
was broken. Running the v0.13.0 sample generators unchanged against this release
gives these differences:

| change | what it affects |
| --- | --- |
| every document now ends with a line ending | **every document** |
| a mermaid front matter title is quoted: `title: Checkout` becomes `title: "Checkout"` | diagrams whose title goes in front matter, which is not the ones writing a `title` statement |
| a block diagram title moves from a `title` statement into the front matter | block diagrams with a title |
| a class annotation moves inside the class body | class diagrams using `<<Interface>>` |
| the label escaping listed above | only labels holding the punctuation concerned, which did not render before |

The first is the widest: nothing about it was broken, and it changes every file.
It is deliberate. markdownlint's MD047 requires the trailing line ending, and
without it a second document appended to the same writer splices its first line
onto the last line of the first. The rest each replaced output that mermaid
would not draw or that YAML read as something other than the title given.

Expect a one-line diff in every generated file, and review the diagram titles
once. After that, v1.x holds the bytes still.

## [v0.13.0](https://github.com/nao1215/markdown/compare/v0.12.0...v0.13.0) (2026-02-24)

* Add Mermaid Requirement Diagram support [#87](https://github.com/nao1215/markdown/pull/87) ([nao1215](https://github.com/nao1215))
* Add Mermaid XY Chart support [#88](https://github.com/nao1215/markdown/pull/88) ([nao1215](https://github.com/nao1215))
* Add Mermaid Packet Diagram support [#89](https://github.com/nao1215/markdown/pull/89) ([nao1215](https://github.com/nao1215))
* Add Mermaid Block Diagram support [#90](https://github.com/nao1215/markdown/pull/90) ([nao1215](https://github.com/nao1215))
* Add Mermaid Kanban Diagram support [#91](https://github.com/nao1215/markdown/pull/91) ([nao1215](https://github.com/nao1215))

## [v0.12.0](https://github.com/nao1215/markdown/compare/v0.11.0...v0.12.0) (2026-02-24)

* Add Mermaid Class Diagram support [#83](https://github.com/nao1215/markdown/pull/83) ([nao1215](https://github.com/nao1215))
* Add Mermaid User Journey Diagram support [#84](https://github.com/nao1215/markdown/pull/84) ([nao1215](https://github.com/nao1215))
* Add Mermaid Git Graph Diagram support [#85](https://github.com/nao1215/markdown/pull/85) ([nao1215](https://github.com/nao1215))
* Add Mermaid Mindmap Diagram support [#86](https://github.com/nao1215/markdown/pull/86) ([nao1215](https://github.com/nao1215))

## [v0.11.0](https://github.com/nao1215/markdown/compare/v0.10.0...v0.11.0) (2026-02-23)

* Add Markdown footnote helpers [#82](https://github.com/nao1215/markdown/pull/82) ([nao1215](https://github.com/nao1215))
* Add safe helpers for inline and block math expressions [#82](https://github.com/nao1215/markdown/pull/82) ([nao1215](https://github.com/nao1215))
* Add Markdown reference link helpers [#82](https://github.com/nao1215/markdown/pull/82) ([nao1215](https://github.com/nao1215))
* Improve table of contents and index generation behavior [#81](https://github.com/nao1215/markdown/pull/81) ([nao1215](https://github.com/nao1215))
* Improve Makefile and CI configuration [#81](https://github.com/nao1215/markdown/pull/81) ([nao1215](https://github.com/nao1215))
* Delete unused metrics [#80](https://github.com/nao1215/markdown/pull/80) ([nao1215](https://github.com/nao1215))
* Bump github.com/olekukonko/tablewriter from 1.1.1 to 1.1.2 [#76](https://github.com/nao1215/markdown/pull/76) ([dependabot](https://github.com/dependabot))
* Bump github.com/olekukonko/tablewriter from 1.1.2 to 1.1.3 [#78](https://github.com/nao1215/markdown/pull/78) ([dependabot](https://github.com/dependabot))

## [v0.10.0](https://github.com/nao1215/markdown/compare/v0.9.0...v0.10.0) (2025-11-27)

* Add Mermaid Gantt Chart support [#74](https://github.com/nao1215/markdown/pull/74) ([nao1215](https://github.com/nao1215))

## [v0.9.0](https://github.com/nao1215/markdown/compare/v0.8.3...v0.9.0) (2025-11-27)

* Add Mermaid State Diagram support [#72](https://github.com/nao1215/markdown/pull/72) ([nao1215](https://github.com/nao1215))
* Add Mermaid Quadrant Chart support [#73](https://github.com/nao1215/markdown/pull/73) ([nao1215](https://github.com/nao1215))
* Bump github.com/olekukonko/tablewriter from 1.1.0 to 1.1.1 [#70](https://github.com/nao1215/markdown/pull/70) ([dependabot](https://github.com/dependabot))
* Bump actions/checkout from 5 to 6 [#71](https://github.com/nao1215/markdown/pull/71) ([dependabot](https://github.com/dependabot))
* Bump peter-evans/create-issue-from-file from 5 to 6 [#67](https://github.com/nao1215/markdown/pull/67) ([dependabot](https://github.com/dependabot))

## [v0.8.3](https://github.com/nao1215/markdown/compare/v0.8.2...v0.8.3) (2025-09-29)

* Fix TableOfContents generation [#65](https://github.com/nao1215/markdown/pull/65) ([nao1215](https://github.com/nao1215))

## [v0.8.2](https://github.com/nao1215/markdown/compare/v0.8.1...v0.8.2) (2025-09-27)

* Add TableOfContents method with customizable depth levels [#64](https://github.com/nao1215/markdown/pull/64) ([nao1215](https://github.com/nao1215))
* Bump github.com/olekukonko/tablewriter from 1.0.9 to 1.1.0 [#62](https://github.com/nao1215/markdown/pull/62) ([dependabot](https://github.com/dependabot))
* Bump actions/setup-go from 5 to 6 [#61](https://github.com/nao1215/markdown/pull/61) ([dependabot](https://github.com/dependabot))

## [v0.8.1](https://github.com/nao1215/markdown/compare/v0.8.0...v0.8.1) (2025-08-27)

* Add Table alignment support [#59](https://github.com/nao1215/markdown/pull/59) ([nchika](https://github.com/nchika))
* Add README in multiple languages (es, fr, ko, ru, zh-cn) [#58](https://github.com/nao1215/markdown/pull/58) ([nao1215](https://github.com/nao1215))
* Bump actions/checkout from 4 to 5 [#57](https://github.com/nao1215/markdown/pull/57) ([dependabot](https://github.com/dependabot))
* Bump github.com/olekukonko/tablewriter from 1.0.7 to 1.0.9 [#55](https://github.com/nao1215/markdown/pull/55) ([dependabot](https://github.com/dependabot))

## [v0.8.0](https://github.com/nao1215/markdown/compare/v0.7.1...v0.8.0) (2025-06-15)

* Migrate to tablewriter v2 [#52](https://github.com/nao1215/markdown/pull/52) ([nao1215](https://github.com/nao1215))
* Add error handling improvements [#52](https://github.com/nao1215/markdown/pull/52) ([nao1215](https://github.com/nao1215))
* Skip test on Windows runtime [#52](https://github.com/nao1215/markdown/pull/52) ([nao1215](https://github.com/nao1215))

## [v0.7.1](https://github.com/nao1215/markdown/compare/v0.7.0...v0.7.1) (2025-02-25)

* Support go version 1.21 or later ([nao1215](https://github.com/nao1215))
* Add go 1.24 support ([nao1215](https://github.com/nao1215))
* Add issue metrics [#36](https://github.com/nao1215/markdown/pull/36) ([nao1215](https://github.com/nao1215))
* Fix example [#40](https://github.com/nao1215/markdown/pull/40) ([nao1215](https://github.com/nao1215))
* Bump github.com/google/go-cmp from 0.6.0 to 0.7.0 [#42](https://github.com/nao1215/markdown/pull/42) ([dependabot](https://github.com/dependabot))

## [v0.7.0](https://github.com/nao1215/markdown/compare/v0.6.0...v0.7.0) (2024-12-18)

* Add Architecture Diagrams support [#34](https://github.com/nao1215/markdown/pull/34) ([nao1215](https://github.com/nao1215))
* Add architecture diagram example code [#35](https://github.com/nao1215/markdown/pull/35) ([nao1215](https://github.com/nao1215))

## [v0.6.0](https://github.com/nao1215/markdown/compare/v0.5.0...v0.6.0) (2024-08-29)

* Add Highlight() function to syntax_sugar [#30](https://github.com/nao1215/markdown/pull/30) ([amitaifrey](https://github.com/amitaifrey))
* Add go1.23 support [#29](https://github.com/nao1215/markdown/pull/29) ([nao1215](https://github.com/nao1215))
* Add FUNDING file [#28](https://github.com/nao1215/markdown/pull/28) ([nao1215](https://github.com/nao1215))
* Add all contributors entry [#32](https://github.com/nao1215/markdown/pull/32) ([allcontributors](https://github.com/apps/allcontributors))

## [v0.5.0](https://github.com/nao1215/markdown/compare/v0.4.0...v0.5.0) (2024-06-02)

* Add blue badge option [#26](https://github.com/nao1215/markdown/pull/26) ([claranceliberi](https://github.com/claranceliberi))
* Update project settings [#25](https://github.com/nao1215/markdown/pull/25) ([nao1215](https://github.com/nao1215))
* Update README [#27](https://github.com/nao1215/markdown/pull/27) ([nao1215](https://github.com/nao1215))


## [v0.4.0](https://github.com/nao1215/markdown/compare/v0.3.0...v0.4.0) (2024-05-06)

* Introduce mermaid flowchart syntax [#24](https://github.com/nao1215/markdown/pull/24) ([nao1215](https://github.com/nao1215))

## [v0.3.0](https://github.com/nao1215/markdown/compare/v0.2.0...v0.3.0) (2024-05-05)

* Introduce mermaid entity relationship diagram [#23](https://github.com/nao1215/markdown/pull/23) ([nao1215](https://github.com/nao1215))

## [v0.2.0](https://github.com/nao1215/markdown/compare/v0.1.0...v0.2.0) (2024-05-05)

* Introduce pie chart (mermaid) [#22](https://github.com/nao1215/markdown/pull/22) ([nao1215](https://github.com/nao1215))

## [v0.1.0](https://github.com/nao1215/markdown/compare/v0.0.8...v0.1.0) (2024-05-05)

* Introduce mermaid sequence [#21](https://github.com/nao1215/markdown/pull/21) ([nao1215](https://github.com/nao1215))
* Update project setting files [#20](https://github.com/nao1215/markdown/pull/20) ([nao1215](https://github.com/nao1215))
* Introduce multi version unit test [#19](https://github.com/nao1215/markdown/pull/19) ([nao1215](https://github.com/nao1215))

## [v0.0.8](https://github.com/nao1215/markdown/compare/v0.0.7...v0.0.8) (2024-03-29)

* Change owner from go-spectest to nao1215 [#18](https://github.com/nao1215/markdown/pull/18) ([nao1215](https://github.com/nao1215))
* Add SetAutoFormatHeaders to CustomTable [#17](https://github.com/nao1215/markdown/pull/17) ([Avihuc](https://github.com/Avihuc))
* feat(15): Expose Custom table to have ability to change table behaviour [#16](https://github.com/nao1215/markdown/pull/16) ([varmakarthik12](https://github.com/varmakarthik12))

## [v0.0.7](https://github.com/nao1215/markdown/compare/v0.0.6...v0.0.7) (2023-11-18)

* Bug fixes and improvements

## [v0.0.6](https://github.com/nao1215/markdown/compare/v0.0.5...v0.0.6) (2023-11-04)

* Bug fixes and improvements

## [v0.0.5](https://github.com/nao1215/markdown/compare/v0.0.4...v0.0.5) (2023-11-04)

* Bug fixes and improvements

## [v0.0.4](https://github.com/nao1215/markdown/compare/v0.0.3...v0.0.4) (2023-11-04)

* Bug fixes and improvements

## [v0.0.3](https://github.com/nao1215/markdown/compare/v0.0.2...v0.0.3) (2023-11-04)

* Bug fixes and improvements

## [v0.0.2](https://github.com/nao1215/markdown/compare/v0.0.1...v0.0.2) (2023-10-26)

* Bug fixes and improvements

## [v0.0.1](https://github.com/nao1215/markdown/compare/f79596a1a1e4...v0.0.1) (2023-10-22)

* Initial release
