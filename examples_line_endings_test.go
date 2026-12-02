package markdown_test

import (
	"fmt"
	"io"
	"strings"

	md "github.com/nao1215/markdown"
)

// ExampleWithUnixLineEndings builds the same document twice. Without the option
// the lines end with the platform's line ending, "\r\n" on Windows; with it they
// end with "\n" everywhere, including the "\r\n" the caller passed in. The two
// documents differ only in their line endings, so on Linux and macOS they are
// the same.
//
// This example has no build constraint, unlike the others in this package, so
// it runs and passes on Windows too.
func ExampleWithUnixLineEndings() {
	build := func(opts ...md.Option) string {
		return md.NewMarkdown(io.Discard, opts...).
			H2("Summary").
			PlainText("first line\r\nsecond line").
			CodeBlocks(md.SyntaxHighlightGo, "package main").
			String()
	}

	platform := build()
	unix := build(md.WithUnixLineEndings())

	fmt.Printf("%q\n", unix)
	fmt.Println("only the line endings differ:", strings.ReplaceAll(platform, "\r\n", "\n") == unix)

	// Output:
	// "## Summary\nfirst line\nsecond line\n```go\npackage main\n```"
	// only the line endings differ: true
}
