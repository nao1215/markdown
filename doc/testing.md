# Testing

How markdown is tested, the command that runs each kind of test locally, and the CI job that runs it.

| Technique | Files | Local command | CI |
|---|---|---|---|
| Unit tests and godoc examples | `*_test.go`, `examples_test.go`, `mermaid/*/*_test.go` | `make test` | `unit_test.yml` (Linux, macOS, Windows; Go 1.26 and stable) |
| Golden files | `testdata/golden/*.md`, `internal/golden` | `go test -run Golden .` (`-update` rewrites them) | `unit_test.yml` |
| Parsing the output back | `contract_test.go` | `go test -run 'Parse|Contract' .` | `unit_test.yml` |
| Property-based tests | `contract_test.go` (`TestProperty*`) | `go test -run TestProperty .` | `unit_test.yml` |
| Metamorphic tests | `contract_test.go` (`TestMetamorphic*`) | `go test -run TestMetamorphic .` | `unit_test.yml` |
| Fuzzing | `Fuzz*` in `contract_test.go`, `markdown_test.go`, `testdata/fuzz/` | `go test -run '^$' -fuzz '^FuzzEscapeTableCell$' -fuzztime 1m .` | `fuzz.yml` (seed corpus on every run, real fuzzing on the schedule) |
| Mutation testing | `.github/workflows/mutation.yml` | `gomagi run $(go list ./... \| grep -v /doc/)` | `mutation.yml` (every package, on pull requests that change Go code and weekly) |
| Mermaid render check | `scripts/mermaid-check` | `make render-check` | `doc_render.yml` |

## Parsing the output back

The contract tests read every generated document back with [goldmark](https://github.com/yuin/goldmark) and the GFM extensions, and assert on the structure: how many tables, rows and cells, which heading levels, which list items. goldmark is a test-only dependency. Comparing structure rather than rendered HTML keeps the tests about this library instead of goldmark's version.

## Property-based tests

The properties use [rapid](https://pkg.go.dev/pgregory.net/rapid) and goldmark as the oracle. Each draws 100 inputs per run with a new seed. A failure is shrunk to a small input and prints the seed; `go test -run <Name> . -rapid.seed=<seed>` replays it, and `-rapid.checks=10000` searches longer.

- A table built with `EscapeCells` parses with the rows and columns it was built with, whatever the cells hold (pipes, backslashes, line breaks, backticks, emphasis markers, any Unicode).
- Bullet and ordered lists parse with their items, headings at the level they were written, and a code block holds exactly its content.
- Text passed through `EscapeText` and written as a paragraph renders as the same text, and the parser finds no markup in it. `FuzzEscapedTextHasNoMarkup` checks the same for any input; the round trip leaves out line breaks and spaces or tabs at either end, which the godoc leaves to Markdown, and NUL, which CommonMark parsers replace with U+FFFD.

## Metamorphic tests

`WithBlockSpacing` only adds blank lines between blocks, so any sequence of builder calls must parse into the same sequence of blocks with and without it. The one intended difference, consecutive `PlainText` lines that form one paragraph without the option, is left out. The relation found that `PlainText(...).HorizontalRule()` used to write a setext heading.

## Mutation testing

[gomagi](https://github.com/nao1215/gomagi) changes one expression at a time and checks that a test fails. It mutates every package on each pull request that changes Go code and weekly; install it with `go install github.com/nao1215/gomagi/cmd/gomagi@latest`. The 2026-11-19 row is the last gremlins v0.6.0 run.

| Date | Killed | Lived | Not covered | Score (killed / (killed + lived)) |
|---|---|---|---|---|
| 2026-11-19 | 889 | 79 | 109 | 91.84% |
| 2026-12-01 | 1019 | 95 | 18 | 91.47% |

The sample programs under `doc/` are excluded; `internal/buildertest`, which has no tests of its own, holds 9 of the 18 not-covered mutants. The CI job does not gate on the score; a drop below the recorded value is a reason to look at the new lived mutants.
