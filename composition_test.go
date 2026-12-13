package markdown_test

import (
	"bytes"
	"io"
	"runtime"
	"strings"
	"testing"

	"github.com/nao1215/markdown"
	"github.com/nao1215/markdown/internal/golden"
	"github.com/nao1215/markdown/mermaid/flowchart"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
)

// The tests in this file pin documents put together from several builders:
// a table whose cells hold inline markup, a details block whose body is
// another document, a badge placed right after a list. Each piece has its own
// tests elsewhere; what these add is the combination, where a change to one
// piece shows up as a different document.

// TestGoldenCustomTableWithoutWrapping pins CustomTable with both options off:
// headers stay as written, and a cell longer than a terminal line stays on one
// line instead of being wrapped by tablewriter. A change in tablewriter's
// padding or wrapping rules would otherwise reach every document generated this
// way without a failing test.
func TestGoldenCustomTableWithoutWrapping(t *testing.T) {
	t.Parallel()

	const long = "The value of the workflow parameter named message. " +
		"Every template in the workflow can read it after the workflow starts."
	if len(long) <= 80 {
		t.Fatalf("the long cell is %d bytes; it has to be longer than 80 to test wrapping", len(long))
	}

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H2("Variables").
		CustomTable(
			markdown.TableSet{
				Header: []string{"variable", "description"},
				Rows: [][]string{
					{markdown.Code("{{workflow.parameters.message}}"), long},
					{markdown.Code("{{workflow.name}}"), "Workflow name"},
				},
			},
			markdown.TableOptions{AutoWrapText: false},
		).
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	if err := golden.Assert("custom_table_unwrapped.md", buf.String()); err != nil {
		t.Error(err)
	}

	root, source := parse(t, buf.String())
	table := firstOfKind(t, root, extast.KindTable)

	header := table.FirstChild()
	if got := cellText(header.FirstChild(), source); got != "variable" {
		t.Errorf("the first header parsed as %q, want %q", got, "variable")
	}

	row := header.NextSibling()
	if row == nil {
		t.Fatal("the table parsed with no body rows")
	}
	if got := strings.TrimSpace(cellText(row.LastChild(), source)); got != long {
		t.Errorf("the long cell parsed as %q, want %q", got, long)
	}
	if spans := nodesOfKind(row.FirstChild(), ast.KindCodeSpan); len(spans) != 1 {
		t.Errorf("the first cell parsed with %d code spans, want 1", len(spans))
	}
}

// detailsBody returns the document the details tests put inside <details>: a
// list, a fenced code block, a mermaid diagram and a quote, built with a second
// Markdown and handed over as its String.
func detailsBody() string {
	diagram := flowchart.NewFlowchart(io.Discard).
		NodeWithText("A", "plan").
		NodeWithText("B", "apply").
		LinkWithArrowHead("A", "B").
		String()

	return markdown.NewMarkdown(io.Discard).
		BulletList("2 to add", "1 to change").
		CodeBlocks(markdown.SyntaxHighlight("diff"), "- old\n+ new").
		CodeBlocks(markdown.SyntaxHighlightMermaid, diagram).
		Blockquote("Review before merging.").
		String()
}

// TestGoldenDetailsHoldingADocument pins a details block whose body is another
// document, and checks that the body still parses as markdown: the fences, the
// list and the quote have to survive being wrapped in HTML, and the heading
// after </details> must not be swallowed by the HTML block.
func TestGoldenDetailsHoldingADocument(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H2("Plan").
		Details("Show the plan", detailsBody()).
		H2("Next").
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	if err := golden.Assert("details_document.md", buf.String()); err != nil {
		t.Error(err)
	}

	root, source := parse(t, buf.String())

	blocks := nodesOfKind(root, ast.KindFencedCodeBlock)
	languages := make([]string, 0, len(blocks))
	for _, node := range blocks {
		block, ok := node.(*ast.FencedCodeBlock)
		if !ok {
			t.Fatalf("a fenced code block node is %T", node)
		}
		languages = append(languages, string(block.Language(source)))
	}
	if got, want := strings.Join(languages, ","), "diff,mermaid"; got != want {
		t.Errorf("the fenced code blocks parsed with languages %q, want %q", got, want)
	}

	if items := nodesOfKind(root, ast.KindListItem); len(items) != 2 {
		t.Errorf("parsed %d list items, want 2", len(items))
	}
	if quotes := nodesOfKind(root, ast.KindBlockquote); len(quotes) != 1 {
		t.Errorf("parsed %d blockquotes, want 1", len(quotes))
	}
	if headings := nodesOfKind(root, ast.KindHeading); len(headings) != 2 {
		t.Errorf("parsed %d headings, want 2: the one after </details> was swallowed", len(headings))
	}
}

// TestABadgeAfterAListIsNotPartOfTheList pins a badge written right after a
// list item, both when the item text ends with a line feed and when it does
// not. Either way the badge must parse as its own paragraph: inside the item it
// would render indented and belong to the wrong entry.
func TestABadgeAfterAListIsNotPartOfTheList(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H2("Item text ending with a line feed").
		BulletList("Removed the name field\n").
		YellowBadge("Breaking").
		H2("Item text without a line feed").
		BulletList("Removed the id field").
		YellowBadge("Breaking").
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	// The item text carries a "\n" of its own. On Windows that is not the
	// platform line ending, so the join adds one more blank line there; the
	// golden file holds the output every other platform writes. The structure
	// checked below is the same on all of them.
	if runtime.GOOS != "windows" {
		if err := golden.Assert("list_then_badge.md", buf.String()); err != nil {
			t.Error(err)
		}
	}

	root, _ := parse(t, buf.String())
	images := nodesOfKind(root, ast.KindImage)
	if len(images) != 2 {
		t.Fatalf("parsed %d images, want 2", len(images))
	}
	for i, image := range images {
		for parent := image.Parent(); parent != nil; parent = parent.Parent() {
			if parent.Kind() == ast.KindListItem {
				t.Errorf("badge %d parsed inside a list item", i)
			}
		}
	}
}

// TestLinksInsideTableCellsKeepTheirDestination reads back tables whose cells
// hold a bold link and a plain link. The cell has to stay one cell, the link
// has to keep its destination, and the bold has to wrap the link rather than
// leak into the next cell.
func TestLinksInsideTableCellsKeepTheirDestination(t *testing.T) {
	t.Parallel()

	set := markdown.TableSet{
		Header: []string{"name", "docs"},
		Rows: [][]string{
			{markdown.Bold(markdown.Link("Go", "https://go.dev/")), markdown.Link("reference", "https://pkg.go.dev/std")},
		},
	}

	builders := map[string]func(*markdown.Markdown) *markdown.Markdown{
		"Table": func(m *markdown.Markdown) *markdown.Markdown { return m.Table(set) },
		"CustomTable": func(m *markdown.Markdown) *markdown.Markdown {
			return m.CustomTable(set, markdown.TableOptions{})
		},
	}

	for name, fn := range builders {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root, source := parse(t, build(t, fn))
			table := firstOfKind(t, root, extast.KindTable)
			row := table.FirstChild().NextSibling()
			if row == nil {
				t.Fatal("the table parsed with no body rows")
			}
			if cells := row.ChildCount(); cells != 2 {
				t.Fatalf("the row parsed with %d cells, want 2", cells)
			}

			first, second := row.FirstChild(), row.LastChild()

			strong := nodesOfKind(first, ast.KindEmphasis)
			if len(strong) != 1 {
				t.Fatalf("the first cell parsed with %d emphasis nodes, want 1", len(strong))
			}
			emphasis, ok := strong[0].(*ast.Emphasis)
			if !ok {
				t.Fatalf("the emphasis node is %T", strong[0])
			}
			if emphasis.Level != 2 {
				t.Errorf("the first cell parsed with emphasis level %d, want 2 (bold)", emphasis.Level)
			}

			wantLinks := []struct {
				cell ast.Node
				text string
				url  string
			}{
				{strong[0], "Go", "https://go.dev/"},
				{second, "reference", "https://pkg.go.dev/std"},
			}
			for _, want := range wantLinks {
				links := nodesOfKind(want.cell, ast.KindLink)
				if len(links) != 1 {
					t.Fatalf("parsed %d links where %q should be, want 1", len(links), want.text)
				}
				link, ok := links[0].(*ast.Link)
				if !ok {
					t.Fatalf("the link node is %T", links[0])
				}
				if got := string(link.Destination); got != want.url {
					t.Errorf("link %q parsed with destination %q, want %q", want.text, got, want.url)
				}
				if got := cellText(link, source); got != want.text {
					t.Errorf("link parsed with text %q, want %q", got, want.text)
				}
			}
		})
	}
}

// TestWithUnixLineEndingsOnlyChangesTheLineEndings checks the option against
// the default output of the same document: the two must be identical once
// "\r\n" is rewritten to "\n". The document holds a "\r\n" of the caller's own,
// so the rewrite has something to do on every platform; for a document without
// one, the option changes nothing on Linux and macOS.
func TestWithUnixLineEndingsOnlyChangesTheLineEndings(t *testing.T) {
	t.Parallel()

	document := func(m *markdown.Markdown) *markdown.Markdown {
		return m.
			H1("Report").
			PlainText("first line\r\nsecond line").
			Table(markdown.TableSet{Header: []string{"a", "b"}, Rows: [][]string{{"1", "2"}}}).
			CustomTable(markdown.TableSet{Header: []string{"a", "b"}, Rows: [][]string{{"1", "2"}}}, markdown.TableOptions{}).
			Details("More", "body").
			Blockquote("one\ntwo").
			CodeBlocks(markdown.SyntaxHighlightGo, "package main\r\n")
	}

	plain := &bytes.Buffer{}
	if err := document(markdown.NewMarkdown(plain)).Build(); err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	unix := &bytes.Buffer{}
	m := document(markdown.NewMarkdown(unix, markdown.WithUnixLineEndings()))
	if err := m.Build(); err != nil {
		t.Fatalf("Build() with WithUnixLineEndings = %v, want nil", err)
	}

	want := strings.ReplaceAll(plain.String(), "\r\n", "\n")
	if got := unix.String(); got != want {
		t.Errorf("Build() with WithUnixLineEndings =\n%q\nwant\n%q", got, want)
	}
	if strings.Contains(unix.String(), "\r") {
		t.Errorf("Build() with WithUnixLineEndings wrote a carriage return: %q", unix.String())
	}
	if !strings.HasSuffix(unix.String(), "\n") {
		t.Errorf("Build() with WithUnixLineEndings does not end with a line feed: %q", unix.String())
	}
	if got := m.String() + "\n"; got != unix.String() {
		t.Errorf("String() with WithUnixLineEndings = %q, want what Build wrote without its final line feed", m.String())
	}
}

// TestWithUnixLineEndingsLeavesALoneCarriageReturn pins the one byte the option
// does not touch: a "\r" that is not followed by "\n" is not a line ending, and
// rewriting it would change text the caller meant to keep.
func TestWithUnixLineEndingsLeavesALoneCarriageReturn(t *testing.T) {
	t.Parallel()

	got := markdown.NewMarkdown(io.Discard, markdown.WithUnixLineEndings()).
		PlainText("progress\r100%").
		String()
	if got != "progress\r100%" {
		t.Errorf("String() = %q, want %q", got, "progress\r100%")
	}
}
