package markdown_test

import (
	"bytes"
	"errors"
	"fmt"
	goast "go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/nao1215/markdown"
	"github.com/nao1215/markdown/internal"
	"github.com/nao1215/markdown/internal/buildertest"
	"github.com/nao1215/markdown/internal/golden"
	"github.com/nao1215/markdown/mermaid/arch"
	"github.com/nao1215/markdown/mermaid/block"
	"github.com/nao1215/markdown/mermaid/c4"
	"github.com/nao1215/markdown/mermaid/class"
	"github.com/nao1215/markdown/mermaid/er"
	"github.com/nao1215/markdown/mermaid/flowchart"
	"github.com/nao1215/markdown/mermaid/gantt"
	"github.com/nao1215/markdown/mermaid/gitgraph"
	"github.com/nao1215/markdown/mermaid/kanban"
	"github.com/nao1215/markdown/mermaid/mindmap"
	"github.com/nao1215/markdown/mermaid/packet"
	"github.com/nao1215/markdown/mermaid/piechart"
	"github.com/nao1215/markdown/mermaid/quadrant"
	"github.com/nao1215/markdown/mermaid/requirement"
	"github.com/nao1215/markdown/mermaid/sequence"
	"github.com/nao1215/markdown/mermaid/state"
	"github.com/nao1215/markdown/mermaid/userjourney"
	"github.com/nao1215/markdown/mermaid/venn"
	"github.com/nao1215/markdown/mermaid/wardley"
	"github.com/nao1215/markdown/mermaid/xychart"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"gopkg.in/yaml.v3"
	"pgregory.net/rapid"
)

// TestBuildContract asserts the error handling every builder in this module
// shares. The contract itself lives in internal/buildertest.
func TestBuildContract(t *testing.T) {
	t.Parallel()

	buildertest.RunBuildContract(t, func(w io.Writer) buildertest.Builder {
		return markdown.NewMarkdown(w).H1("Title")
	})
}

// TestRecordedErrorContract asserts that a table whose rows do not match its
// header surfaces from Build.
func TestRecordedErrorContract(t *testing.T) {
	t.Parallel()

	buildertest.RunRecordedErrorContract(t, func(w io.Writer) buildertest.Builder {
		return markdown.NewMarkdown(w).Table(markdown.TableSet{
			Header: []string{"one", "two"},
			Rows:   [][]string{{"only one cell"}},
		})
	})
}

// TestErrorSurfacesFromBothErrorAndBuild pins that the two ways of asking for
// the error agree. Callers use whichever suits the shape of their code, and a
// builder that reported an error from only one of them would be a trap.
func TestErrorSurfacesFromBothErrorAndBuild(t *testing.T) {
	t.Parallel()

	m := markdown.NewMarkdown(io.Discard).Table(markdown.TableSet{
		Header: []string{"one", "two"},
		Rows:   [][]string{{"only one cell"}},
	})

	fromError := m.Error()
	if fromError == nil {
		t.Fatal("Error() = nil, want the error the chain recorded")
	}
	if !errors.Is(fromError, markdown.ErrMismatchColumn) {
		t.Errorf("Error() = %v, want an error wrapping ErrMismatchColumn", fromError)
	}

	fromBuild := m.Build()
	if fromBuild == nil {
		t.Fatal("Build() = nil, want the error the chain recorded")
	}
	if !errors.Is(fromBuild, markdown.ErrMismatchColumn) {
		t.Errorf("Build() = %v, want an error wrapping ErrMismatchColumn", fromBuild)
	}
}

// TestTheChainContinuesAfterAnError pins that a rejected call does not stop the
// document. Callers write one long chain and check it once at the end, so the
// blocks after a bad table still have to appear.
func TestTheChainContinuesAfterAnError(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H1("Before").
		Table(markdown.TableSet{
			Header: []string{"one", "two"},
			Rows:   [][]string{{"only one cell"}},
		}).
		H2("After").
		Build()
	if err == nil {
		t.Fatal("Build() = nil, want the error the chain recorded")
	}

	for _, want := range []string{"# Before", "## After"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("document = %q, want it to contain %q", buf.String(), want)
		}
	}
}

// TestTheFirstErrorIsKept pins which error a caller sees when a chain records
// more than one. The first is the one that explains the rest, so it is the one
// that survives; the later ones are appended to its message rather than
// replacing it.
func TestTheFirstErrorIsKept(t *testing.T) {
	t.Parallel()

	m := markdown.NewMarkdown(io.Discard).
		TableOfContents(markdown.TableOfContentsDepthH3).
		TableOfContents(markdown.TableOfContentsDepthH3)

	err := m.Error()
	if err == nil {
		t.Fatal("Error() = nil, want the error the chain recorded")
	}
	if want := "table of contents has already been generated"; !strings.Contains(err.Error(), want) {
		t.Errorf("Error() = %v, want it to mention %q", err, want)
	}
}

// TestBuildWithNilWriterKeepsTheEarlierError pins that a nil writer does not
// hide what went wrong before it. Both failures are worth knowing about, so the
// message carries the earlier one too.
func TestBuildWithNilWriterKeepsTheEarlierError(t *testing.T) {
	t.Parallel()

	err := markdown.NewMarkdown(nil).
		Table(markdown.TableSet{
			Header: []string{"one", "two"},
			Rows:   [][]string{{"only one cell"}},
		}).
		Build()
	if err == nil {
		t.Fatal("Build() = nil, want an error")
	}

	for _, want := range []string{"destination writer is nil", markdown.ErrMismatchColumn.Error()} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Build() = %v, want it to mention %q", err, want)
		}
	}
}

// TestBuildWithFailingWriterKeepsTheEarlierError pins the same for a writer
// that refuses the document.
func TestBuildWithFailingWriterKeepsTheEarlierError(t *testing.T) {
	t.Parallel()

	err := markdown.NewMarkdown(buildertest.FailingWriter{}).
		Table(markdown.TableSet{
			Header: []string{"one", "two"},
			Rows:   [][]string{{"only one cell"}},
		}).
		Build()
	if err == nil {
		t.Fatal("Build() = nil, want an error")
	}

	for _, want := range []string{"failed to write markdown text", markdown.ErrMismatchColumn.Error()} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Build() = %v, want it to mention %q", err, want)
		}
	}
}

// TestBuildEndsTheDocumentWithALineFeed pins the trailing newline. markdownlint
// MD047 requires it, and without it a second document written to the same
// writer would splice its first line onto the last line of this one.
func TestBuildEndsTheDocumentWithALineFeed(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*markdown.Markdown) *markdown.Markdown{
		"a document ending in a heading": func(m *markdown.Markdown) *markdown.Markdown {
			return m.H1("Title")
		},
		"a document ending in a table": func(m *markdown.Markdown) *markdown.Markdown {
			return m.Table(markdown.TableSet{
				Header: []string{"key", "value"},
				Rows:   [][]string{{"a", "b"}},
			})
		},
		"an empty document": func(m *markdown.Markdown) *markdown.Markdown {
			return m
		},
	}

	for name, build := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			buf := &bytes.Buffer{}
			if err := build(markdown.NewMarkdown(buf)).Build(); err != nil {
				t.Fatalf("Build() = %v, want nil", err)
			}
			if !strings.HasSuffix(buf.String(), "\n") {
				t.Errorf("document = %q, want it to end with a line feed", buf.String())
			}
		})
	}
}

// TestGoldenDocument pins the output of every builder method of the root
// package. The document is deliberately one long chain rather than several
// small ones, because the blank lines the builder inserts between blocks depend
// on which blocks are adjacent, and that spacing is part of the contract too.
func TestGoldenDocument(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H1("Golden Document").
		PlainText("A paragraph written with PlainText.").
		PlainTextf("A paragraph written with %s.", "PlainTextf").
		H2("Headings").
		H3("Third level").
		H4("Fourth level").
		H5("Fifth level").
		H6("Sixth level").
		H1f("%s built with H1f", "Heading").
		H2f("%s built with H2f", "Heading").
		H3f("%s built with H3f", "Heading").
		H4f("%s built with H4f", "Heading").
		H5f("%s built with H5f", "Heading").
		H6f("%s built with H6f", "Heading").
		H2("Inline syntax").
		PlainText(markdown.Bold("bold")).
		PlainText(markdown.Italic("italic")).
		PlainText(markdown.BoldItalic("bold italic")).
		PlainText(markdown.Strikethrough("strikethrough")).
		PlainText(markdown.Code("code")).
		PlainText(markdown.Highlight("highlight")).
		PlainText(markdown.Link("nao1215/markdown", "https://github.com/nao1215/markdown")).
		PlainText(markdown.Image("gopher", "https://go.dev/images/gophers/ladder.svg")).
		PlainText(markdown.ReferenceLink("The Go Programming Language", "go-site")).
		PlainText(markdown.ReferenceLinkDefinition("go-site", "https://go.dev")).
		PlainText(markdown.ReferenceLinkDefinition("go-doc", "https://pkg.go.dev", `The "Go" package index`)).
		PlainTextf("A statement with a footnote%s", markdown.FootnoteReference("1")).
		PlainText(markdown.FootnoteDefinition("1", "The footnote body.")).
		H2("Math").
		PlainTextf("Inline math: %s", markdown.InlineMath("E=mc^2")).
		PlainText(markdown.BlockMath("x^2 + y^2 = z^2")).
		H2("Lists").
		BulletList("first bullet", "second bullet").
		OrderedList("first item", "second item").
		CheckBox([]markdown.CheckBoxSet{
			{Checked: true, Text: "done"},
			{Checked: false, Text: "not done"},
		}).
		H2("Quotes and alerts").
		Blockquote("A quote\nspanning two lines.").
		Note("A note.").
		Notef("A note built with %s.", "Notef").
		Tip("A tip.").
		Tipf("A tip built with %s.", "Tipf").
		Important("Something important.").
		Importantf("Something important built with %s.", "Importantf").
		Warning("A warning.").
		Warningf("A warning built with %s.", "Warningf").
		Caution("A caution.").
		Cautionf("A caution built with %s.", "Cautionf").
		H2("Badges").
		RedBadge("red").
		RedBadgef("%s-formatted", "red").
		YellowBadge("yellow").
		YellowBadgef("%s-formatted", "yellow").
		GreenBadge("green").
		GreenBadgef("%s-formatted", "green").
		BlueBadge("blue").
		BlueBadgef("%s-formatted", "blue").
		H2("Code blocks").
		CodeBlocks(markdown.SyntaxHighlightGo, `func main() {
	fmt.Println("hello")
}`).
		CodeBlocks(markdown.SyntaxHighlightNone, "plain text block").
		H2("Tables").
		Table(markdown.TableSet{
			Header: []string{"Name", "Kind", "Note"},
			Rows: [][]string{
				{"markdown", "library", "builder"},
				{"mermaid", "sub package", "diagrams"},
			},
		}).
		H2("Details").
		Details("Summary", "Hidden body.").
		Detailsf("Formatted summary", "Hidden body built with %s.", "Detailsf").
		H2("Separators").
		LF().
		BlankLine().
		HorizontalRule().
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	if err := golden.Assert("document.md", buf.String()); err != nil {
		t.Error(err)
	}
}

// TestGoldenDocumentWithBlockSpacing pins the output of the same document
// shape under WithBlockSpacing, which is the only construction time option of
// the root package.
func TestGoldenDocumentWithBlockSpacing(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf, markdown.WithBlockSpacing()).
		H1("Block Spacing").
		PlainText("A paragraph.").
		BulletList("first bullet", "second bullet").
		OrderedList("first item", "second item").
		Blockquote("A quote.").
		Note("A note.").
		CodeBlocks(markdown.SyntaxHighlightShell, "echo hello").
		Table(markdown.TableSet{
			Header: []string{"Key", "Value"},
			Rows:   [][]string{{"spacing", "on"}},
		}).
		HorizontalRule().
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	if err := golden.Assert("document_block_spacing.md", buf.String()); err != nil {
		t.Error(err)
	}
}

// TestGoldenTables pins table rendering: every alignment, cell escaping, and
// the padded CustomTable with both of its options.
func TestGoldenTables(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	err := markdown.NewMarkdown(buf).
		H2("Alignment").
		Table(markdown.TableSet{
			Header: []string{"default", "left", "center", "right"},
			Rows: [][]string{
				{"a", "b", "c", "d"},
				{"e", "f", "g", "h"},
			},
			Alignment: []markdown.TableAlignment{
				markdown.AlignDefault,
				markdown.AlignLeft,
				markdown.AlignCenter,
				markdown.AlignRight,
			},
		}).
		H2("Escaped cells").
		Table(markdown.TableSet{
			Header: []string{"input", "note"},
			Rows: [][]string{
				{"a|b", "a pipe would split the cell"},
				{"line\nbreak", "a newline would end the row"},
			},
			EscapeCells: true,
		}).
		H2("Escaped by hand").
		PlainText(markdown.EscapeTableCell("a|b")).
		H2("Custom table").
		CustomTable(
			markdown.TableSet{
				Header: []string{"name", "value"},
				Rows: [][]string{
					{"custom", "table"},
					{"auto", "format"},
				},
				Alignment: []markdown.TableAlignment{
					markdown.AlignLeft,
					markdown.AlignRight,
				},
			},
			markdown.TableOptions{AutoWrapText: false, AutoFormatHeaders: true},
		).
		CustomTable(
			markdown.TableSet{
				Header: []string{"name", "value"},
				Rows:   [][]string{{"wrapped", "a longer value that may be wrapped by tablewriter"}},
			},
			markdown.TableOptions{AutoWrapText: true, AutoFormatHeaders: false},
		).
		Build()
	if err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}

	if err := golden.Assert("tables.md", buf.String()); err != nil {
		t.Error(err)
	}
}

// TestGoldenTableOfContents pins both table of contents entry points, including
// the anchor suffix that repeated headings get.
func TestGoldenTableOfContents(t *testing.T) {
	t.Parallel()

	t.Run("full depth", func(t *testing.T) {
		t.Parallel()

		buf := &bytes.Buffer{}
		err := markdown.NewMarkdown(buf).
			H1("Table Of Contents").
			TableOfContents(markdown.TableOfContentsDepthH3).
			H2("Section").
			H3("Subsection").
			H4("Excluded from the table of contents").
			H2("Section").
			H3("Subsection with a Symbol: !").
			Build()
		if err != nil {
			t.Fatalf("Build() = %v, want nil", err)
		}

		if err := golden.Assert("toc.md", buf.String()); err != nil {
			t.Error(err)
		}
	})

	t.Run("depth range", func(t *testing.T) {
		t.Parallel()

		buf := &bytes.Buffer{}
		err := markdown.NewMarkdown(buf).
			H1("Excluded Title").
			H2("Contents").
			TableOfContentsWithRange(markdown.TableOfContentsDepthH2, markdown.TableOfContentsDepthH4).
			H2("Section").
			H3("Subsection").
			H4("Detail").
			H5("Excluded detail").
			Build()
		if err != nil {
			t.Fatalf("Build() = %v, want nil", err)
		}

		if err := golden.Assert("toc_range.md", buf.String()); err != nil {
			t.Error(err)
		}
	})
}

// The golden files pin the bytes this library emits. They cannot say whether
// those bytes mean what the call meant, because a document can be stable and
// wrong at the same time: an unescaped pipe silently drops a table column, and
// a heading built from text containing a newline silently becomes two.
//
// The tests here close that gap by reading the output back with goldmark in GFM
// mode, which is the parser GitHub's own renderer is closest to, and asserting
// the structure rather than the bytes. Nothing here compares rendered HTML: that
// would pin goldmark's version rather than this library's behavior.

// parse reads src back with the extensions this library targets and returns the
// document node.
func parse(t *testing.T, src string) (ast.Node, []byte) {
	t.Helper()

	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	source := []byte(src)
	return md.Parser().Parse(text.NewReader(source)), source
}

// build runs fn against a fresh builder and returns the document it wrote.
func build(t *testing.T, fn func(*markdown.Markdown) *markdown.Markdown) string {
	t.Helper()

	buf := &bytes.Buffer{}
	if err := fn(markdown.NewMarkdown(buf)).Build(); err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}
	return buf.String()
}

// nodesOfKind collects every node of the given kind, in document order.
func nodesOfKind(root ast.Node, kind ast.NodeKind) []ast.Node {
	var found []ast.Node
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && n.Kind() == kind {
			found = append(found, n)
		}
		return ast.WalkContinue, nil
	})
	return found
}

// cellText returns the text a parsed table cell holds, with the markup its
// inline nodes carry left out.
func cellText(cell ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(cell, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if text, ok := n.(*ast.Text); ok {
			b.Write(text.Segment.Value(source))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}

// firstOfKind returns the first node of the given kind, failing the test when
// the document has none.
func firstOfKind(t *testing.T, root ast.Node, kind ast.NodeKind) ast.Node {
	t.Helper()

	found := nodesOfKind(root, kind)
	if len(found) == 0 {
		t.Fatalf("the document has no %s node", kind)
	}
	return found[0]
}

func TestHeadingsParseAtTheLevelTheyWereBuiltAt(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.H1("One").H2("Two").H3("Three").H4("Four").H5("Five").H6("Six")
	})

	root, _ := parse(t, document)
	headings := nodesOfKind(root, ast.KindHeading)
	if len(headings) != 6 {
		t.Fatalf("parsed %d headings, want 6", len(headings))
	}

	for i, node := range headings {
		heading, ok := node.(*ast.Heading)
		if !ok {
			t.Fatalf("node %d is %T, want *ast.Heading", i, node)
		}
		if want := i + 1; heading.Level != want {
			t.Errorf("heading %d is level %d, want %d", i, heading.Level, want)
		}
	}
}

func TestATableParsesWithTheRowsAndColumnsItWasBuiltWith(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.Table(markdown.TableSet{
			Header: []string{"one", "two", "three"},
			Rows: [][]string{
				{"a", "b", "c"},
				{"d", "e", "f"},
			},
		})
	})

	root, _ := parse(t, document)
	table := firstOfKind(t, root, extast.KindTable)

	rows := 0
	for child := table.FirstChild(); child != nil; child = child.NextSibling() {
		cells := child.ChildCount()
		if cells != 3 {
			t.Errorf("a table row parsed with %d cells, want 3", cells)
		}
		if child.Kind() == extast.KindTableRow {
			rows++
		}
	}
	if rows != 2 {
		t.Errorf("the table parsed with %d body rows, want 2", rows)
	}
}

func TestAlignmentReachesTheParsedTable(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.Table(markdown.TableSet{
			Header: []string{"left", "center", "right"},
			Rows:   [][]string{{"a", "b", "c"}},
			Alignment: []markdown.TableAlignment{
				markdown.AlignLeft,
				markdown.AlignCenter,
				markdown.AlignRight,
			},
		})
	})

	root, _ := parse(t, document)
	table := firstOfKind(t, root, extast.KindTable)

	header := table.FirstChild()
	if header == nil {
		t.Fatal("the table parsed with no header row")
	}

	want := []extast.Alignment{extast.AlignLeft, extast.AlignCenter, extast.AlignRight}
	i := 0
	for cell := header.FirstChild(); cell != nil; cell = cell.NextSibling() {
		parsed, ok := cell.(*extast.TableCell)
		if !ok {
			t.Fatalf("header child %d is %T, want *extast.TableCell", i, cell)
		}
		if i >= len(want) {
			t.Fatalf("the header parsed with more than %d cells", len(want))
		}
		if parsed.Alignment != want[i] {
			t.Errorf("column %d parsed with alignment %v, want %v", i, parsed.Alignment, want[i])
		}
		i++
	}
	if i != len(want) {
		t.Errorf("the header parsed with %d cells, want %d", i, len(want))
	}
}

func TestListsParseWithTheItemsTheyWereBuiltWith(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		build     func(*markdown.Markdown) *markdown.Markdown
		items     int
		isOrdered bool
	}{
		"bullet list": {
			build: func(m *markdown.Markdown) *markdown.Markdown {
				return m.BulletList("one", "two", "three")
			},
			items: 3,
		},
		"ordered list": {
			build: func(m *markdown.Markdown) *markdown.Markdown {
				return m.OrderedList("one", "two")
			},
			items:     2,
			isOrdered: true,
		},
		"checkbox list": {
			build: func(m *markdown.Markdown) *markdown.Markdown {
				return m.CheckBox([]markdown.CheckBoxSet{
					{Checked: true, Text: "done"},
					{Checked: false, Text: "not done"},
				})
			},
			items: 2,
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root, _ := parse(t, build(t, tt.build))
			list, ok := firstOfKind(t, root, ast.KindList).(*ast.List)
			if !ok {
				t.Fatal("the first list node is not an *ast.List")
			}

			if got := list.ChildCount(); got != tt.items {
				t.Errorf("the list parsed with %d items, want %d", got, tt.items)
			}
			if list.IsOrdered() != tt.isOrdered {
				t.Errorf("the list parsed as ordered=%v, want %v", list.IsOrdered(), tt.isOrdered)
			}
		})
	}
}

func TestCheckboxesParseAsTaskItems(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.CheckBox([]markdown.CheckBoxSet{
			{Checked: true, Text: "done"},
			{Checked: false, Text: "not done"},
		})
	})

	root, _ := parse(t, document)
	tasks := nodesOfKind(root, extast.KindTaskCheckBox)
	if len(tasks) != 2 {
		t.Fatalf("parsed %d task checkboxes, want 2", len(tasks))
	}

	want := []bool{true, false}
	for i, node := range tasks {
		task, ok := node.(*extast.TaskCheckBox)
		if !ok {
			t.Fatalf("task %d is %T, want *extast.TaskCheckBox", i, node)
		}
		if task.IsChecked != want[i] {
			t.Errorf("task %d parsed as checked=%v, want %v", i, task.IsChecked, want[i])
		}
	}
}

func TestACodeBlockParsesWithItsLanguage(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.CodeBlocks(markdown.SyntaxHighlightGo, "package main")
	})

	root, source := parse(t, document)
	block, ok := firstOfKind(t, root, ast.KindFencedCodeBlock).(*ast.FencedCodeBlock)
	if !ok {
		t.Fatal("the first fenced code block node is not an *ast.FencedCodeBlock")
	}

	if got := string(block.Language(source)); got != "go" {
		t.Errorf("the code block parsed with language %q, want %q", got, "go")
	}
}

func TestQuotesAndAlertsParseAsBlockquotes(t *testing.T) {
	t.Parallel()

	tests := map[string]func(*markdown.Markdown) *markdown.Markdown{
		"blockquote": func(m *markdown.Markdown) *markdown.Markdown { return m.Blockquote("quoted") },
		"note":       func(m *markdown.Markdown) *markdown.Markdown { return m.Note("a note") },
		"tip":        func(m *markdown.Markdown) *markdown.Markdown { return m.Tip("a tip") },
		"important":  func(m *markdown.Markdown) *markdown.Markdown { return m.Important("important") },
		"warning":    func(m *markdown.Markdown) *markdown.Markdown { return m.Warning("a warning") },
		"caution":    func(m *markdown.Markdown) *markdown.Markdown { return m.Caution("a caution") },
	}

	for name, fn := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			root, _ := parse(t, build(t, fn))
			if got := len(nodesOfKind(root, ast.KindBlockquote)); got != 1 {
				t.Errorf("parsed %d blockquotes, want 1", got)
			}
		})
	}
}

func TestAMultiLineAlertStaysOneBlockquote(t *testing.T) {
	t.Parallel()

	// Every line of an alert carries the marker, so a body with a list in it
	// belongs to the callout instead of escaping it and rendering as a sibling.
	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.Note("first line\n\n- an item\n- another item")
	})

	root, _ := parse(t, document)
	quotes := nodesOfKind(root, ast.KindBlockquote)
	if len(quotes) != 1 {
		t.Fatalf("parsed %d blockquotes, want 1: the alert body escaped the callout", len(quotes))
	}
	if got := len(nodesOfKind(quotes[0], ast.KindList)); got != 1 {
		t.Errorf("the blockquote holds %d lists, want 1", got)
	}
}

func TestLinksAndImagesParseWithTheirDestination(t *testing.T) {
	t.Parallel()

	const url = "https://example.com/page?a=1&b=2"

	t.Run("link", func(t *testing.T) {
		t.Parallel()

		document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.PlainText(markdown.Link("the text", url))
		})

		root, _ := parse(t, document)
		link, ok := firstOfKind(t, root, ast.KindLink).(*ast.Link)
		if !ok {
			t.Fatal("the first link node is not an *ast.Link")
		}
		if got := string(link.Destination); got != url {
			t.Errorf("the link parsed with destination %q, want %q", got, url)
		}
	})

	t.Run("image", func(t *testing.T) {
		t.Parallel()

		document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.PlainText(markdown.Image("the alt text", url))
		})

		root, _ := parse(t, document)
		image, ok := firstOfKind(t, root, ast.KindImage).(*ast.Image)
		if !ok {
			t.Fatal("the first image node is not an *ast.Image")
		}
		if got := string(image.Destination); got != url {
			t.Errorf("the image parsed with destination %q, want %q", got, url)
		}
	})
}

func TestAFootnoteReferenceFindsItsDefinition(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.
			PlainTextf("a statement%s", markdown.FootnoteReference("1")).
			BlankLine().
			PlainText(markdown.FootnoteDefinition("1", "the note")).
			BlankLine()
	})

	root, _ := parse(t, document)
	if got := len(nodesOfKind(root, extast.KindFootnoteLink)); got != 1 {
		t.Errorf("parsed %d footnote references, want 1", got)
	}
	if got := len(nodesOfKind(root, extast.KindFootnote)); got != 1 {
		t.Errorf("parsed %d footnote definitions, want 1", got)
	}
}

// TestEscapedCellsStayOneCell is the point of EscapeTableCell. A pipe in the
// data ends the cell and drops the last column of the row; a newline ends the
// row outright. Neither produces an error, and the row still has the right
// length before it is serialized, so nothing but a parser can catch it.
func TestEscapedCellsStayOneCell(t *testing.T) {
	t.Parallel()

	cells := map[string]string{
		"a pipe":               "a|b",
		"two pipes":            "a|b|c",
		"a newline":            "first\nsecond",
		"a carriage return":    "first\r\nsecond",
		"a backtick":           "`code`",
		"emphasis markers":     "*star* _underscore_",
		"brackets":             "[not a link]",
		"a backslash":          `a\b`,
		"an escaped pipe":      `a\|b`,
		"a trailing backslash": `a\`,
	}

	for name, cell := range cells {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return m.Table(markdown.TableSet{
					Header:      []string{"one", "two"},
					Rows:        [][]string{{cell, "second column"}},
					EscapeCells: true,
				})
			})

			root, source := parse(t, document)
			table := firstOfKind(t, root, extast.KindTable)

			rows := nodesOfKind(table, extast.KindTableRow)
			if len(rows) != 1 {
				t.Fatalf("the table parsed with %d body rows, want 1: %q", len(rows), document)
			}
			if got := rows[0].ChildCount(); got != 2 {
				t.Errorf("the row parsed with %d cells, want 2: %q", got, document)
			}
			// The column after the offending one is the one that disappears
			// when the cell is not escaped, so it is the one worth asserting.
			last := rows[0].LastChild()
			if last == nil {
				t.Fatalf("the row parsed with no cells: %q", document)
			}
			if got := cellText(last, source); got != "second column" {
				t.Errorf("the last cell holds %q, want %q: %q", got, "second column", document)
			}
		})
	}
}

// TestAnUnescapedPipeIsWhyEscapeCellsExists pins the failure the option
// prevents, so that a change making escaping unnecessary shows up here rather
// than leaving a dead option behind.
//
// The failure is quiet. GFM drops the cells a row has beyond its header, so a
// pipe in the first value pushes the last column off the end of the row and the
// table still parses, one column short, with no error anywhere.
func TestAnUnescapedPipeIsWhyEscapeCellsExists(t *testing.T) {
	t.Parallel()

	document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.Table(markdown.TableSet{
			Header: []string{"one", "two"},
			Rows:   [][]string{{"a|b", "second column"}},
		})
	})

	root, source := parse(t, document)
	table := firstOfKind(t, root, extast.KindTable)

	rows := nodesOfKind(table, extast.KindTableRow)
	if len(rows) != 1 {
		t.Fatalf("the table parsed with %d body rows, want 1", len(rows))
	}

	last := rows[0].LastChild()
	if last == nil {
		t.Fatal("the row parsed with no cells")
	}
	if got := cellText(last, source); got == "second column" {
		t.Error("the unescaped pipe no longer costs the row its last column; EscapeCells may no longer be needed")
	}
}

// TestAHorizontalRuleAfterTextStaysARule pins that a rule written right after
// a line of text is a thematic break. "---" on the line under a paragraph is a
// setext heading underline, so without the blank line in between the text
// became an H2 and the rule disappeared.
func TestAHorizontalRuleAfterTextStaysARule(t *testing.T) {
	t.Parallel()

	before := map[string]func(*markdown.Markdown) *markdown.Markdown{
		"plain text": func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText("Above") },
		"two lines": func(m *markdown.Markdown) *markdown.Markdown {
			return m.PlainText("Above" + internal.LineFeed() + "still above")
		},
		"bold text": func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText(markdown.Bold("Above")) },
		"a link": func(m *markdown.Markdown) *markdown.Markdown {
			return m.PlainText(markdown.Link("Above", "https://example.com"))
		},
		// Text that only starts like a block construct is still paragraph text.
		"a hashtag":    func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText("#hashtag") },
		"seven hashes": func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText("####### seven") },
		"a pipe":       func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText("| literal") },
		"an autolink":  func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText("<https://example.com>") },
	}

	for name, write := range before {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return write(m).HorizontalRule().PlainText("Below")
			})
			root, _ := parse(t, document)

			if headings := nodesOfKind(root, ast.KindHeading); len(headings) != 0 {
				t.Errorf("the text above the rule parsed as a heading: %q", document)
			}
			if rules := nodesOfKind(root, ast.KindThematicBreak); len(rules) != 1 {
				t.Errorf("the document parsed with %d thematic breaks, want 1: %q", len(rules), document)
			}
		})
	}
}

// TestHeadingTextDoesNotProduceExtraHeadings pins that text carrying its own
// markdown cannot turn one heading into several.
func TestHeadingTextDoesNotProduceExtraHeadings(t *testing.T) {
	t.Parallel()

	texts := map[string]string{
		"a hash":            "# not a heading",
		"trailing hashes":   "text ###",
		"an underline rule": "text\n---",
	}

	for name, heading := range texts {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return m.H2(heading)
			})

			root, _ := parse(t, document)
			if got := len(nodesOfKind(root, ast.KindHeading)); got != 1 {
				t.Errorf("parsed %d headings from one H2 call, want 1: %q", got, document)
			}
		})
	}
}

// TestEveryMermaidSubpackageProducesAMermaidBlock covers the one part of a
// diagram a markdown parser sees. The body is opaque to it, and the renderer
// checks that separately in continuous integration.
func TestEveryMermaidSubpackageProducesAMermaidBlock(t *testing.T) {
	t.Parallel()

	for _, diagram := range mermaidDiagrams(t) {
		t.Run(diagram.name, func(t *testing.T) {
			t.Parallel()

			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return m.CodeBlocks(markdown.SyntaxHighlightMermaid, diagram.body)
			})

			root, source := parse(t, document)
			block, ok := firstOfKind(t, root, ast.KindFencedCodeBlock).(*ast.FencedCodeBlock)
			if !ok {
				t.Fatal("the first fenced code block node is not an *ast.FencedCodeBlock")
			}
			if got := string(block.Language(source)); got != "mermaid" {
				t.Errorf("the block parsed with language %q, want %q", got, "mermaid")
			}

			var body strings.Builder
			for i := 0; i < block.Lines().Len(); i++ {
				line := block.Lines().At(i)
				body.WriteString(string(line.Value(source)))
			}
			if !strings.Contains(body.String(), diagram.body) {
				t.Errorf("the block parsed with body %q, want it to contain the diagram", body.String())
			}
		})
	}
}

// TestGeneratedDocumentsHoldNoStrayFence guards the invariant that keeps a
// mermaid diagram inside its block: a diagram body carrying "```" would end the
// fence early and spill the rest of the document into the page.
func TestGeneratedDocumentsHoldNoStrayFence(t *testing.T) {
	t.Parallel()

	for _, diagram := range mermaidDiagrams(t) {
		t.Run(diagram.name, func(t *testing.T) {
			t.Parallel()

			if strings.Contains(diagram.body, "```") {
				t.Errorf("the diagram body holds a fence, which would end the code block early: %q", diagram.body)
			}
		})
	}
}

// diagram is one mermaid subpackage's output, named for the package.
type diagram struct {
	name string
	body string
}

// mermaidDiagrams builds one diagram per mermaid subpackage.
func mermaidDiagrams(t *testing.T) []diagram {
	t.Helper()

	builders := mermaidBuilders()
	diagrams := make([]diagram, 0, len(builders))
	for _, b := range builders {
		body := b.build()
		if body == "" {
			t.Fatalf("the %s builder produced an empty diagram", b.name)
		}
		diagrams = append(diagrams, diagram{name: b.name, body: body})
	}
	return diagrams
}

// String makes a diagram printable in a failure message.
func (d diagram) String() string {
	return fmt.Sprintf("%s: %q", d.name, d.body)
}

// Every defect this package has shipped lived on a boundary between the text a
// caller passes in and the syntax that text is dropped into: a pipe ends a table
// cell, a newline ends a row, a colon ends a YAML key, a backtick run ends a
// fence. The targets in markdown_test.go cover the table and alert boundaries
// from inside the package. The ones here cover the rest through the exported
// API, with a real parser as the oracle rather than a string comparison,
// because the failure mode is always a document that looks fine and means
// something else.

// boundarySeeds are the inputs that have historically broken one boundary or
// another, plus the shapes of text that reach a builder from a database or a
// command's output.
func boundarySeeds() []string {
	return []string{
		"",
		"plain text",
		"a: b",
		"# comment",
		"*ref",
		"&anchor",
		"~",
		"true",
		"123",
		"  leading and trailing  ",
		"---",
		"...",
		"line\nbreak",
		"line\r\nbreak",
		"carriage\rreturn",
		"null\x00byte",
		"bell\x07",
		"tab\tseparated",
		`quote"inside`,
		`back\slash`,
		"emoji 🎉 here",
		"日本語のタイトル",
		"مرحبا بالعالم",
		"```",
		"````",
		"a|b",
		"[link](https://go.dev)",
		strings.Repeat("long ", 2048),
	}
}

// FuzzFrontMatterTitle asserts that a diagram title survives the YAML front
// matter it is written into.
//
// mermaid runs the front matter through a YAML parser before it draws anything,
// so a title is not a string in a template but a value in a document. A bare
// scalar built from arbitrary text can end the value early, turn into a comment,
// resolve to a boolean, or fail to parse at all, and any of those loses the
// whole diagram rather than one line of it.
//
// The title reads back as the text the drawing is given: the caller's text
// after FoldFrontMatterTitleCR, which folds a carriage return into the line
// feed the renderer draws.
func FuzzFrontMatterTitle(f *testing.F) {
	for _, seed := range boundarySeeds() {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, title string) {
		if strings.TrimSpace(title) == "" {
			// A title that is blank once trimmed writes no front matter at all,
			// which is a different property and is covered by the unit tests.
			return
		}
		diagram := flowchart.NewFlowchart(io.Discard, flowchart.WithTitle(title)).
			NodeWithText("A", "Node A").
			String()

		block, ok := frontMatter(diagram)
		if !ok {
			t.Fatalf("the diagram built with title %q has no front matter block:\n%s", title, diagram)
		}

		var parsed struct {
			Title string `yaml:"title"`
		}
		if err := yaml.Unmarshal([]byte(block), &parsed); err != nil {
			t.Fatalf("the front matter of the diagram built with title %q is not valid YAML: %v\n%s", title, err, block)
		}
		if want := asYAMLReadsIt(internal.FoldFrontMatterTitleCR(title)); parsed.Title != want {
			t.Errorf("the front matter title parsed as %q, want %q", parsed.Title, want)
		}
	})
}

// asYAMLReadsIt returns the title a YAML parser reads back out of the front
// matter this library writes for it.
//
// It is the identity for every title that is valid UTF-8, which is every title
// a caller has. Below that the two disagree in one specific way, documented in
// internal/frontmatter.go: strconv.Quote writes a byte no valid UTF-8 sequence covers as \xNN,
// meaning that byte, and YAML reads \xNN as the code point U+00NN. Spelling the
// disagreement out here rather than skipping those inputs is what keeps the
// fuzzer able to find a second one.
func asYAMLReadsIt(title string) string {
	if utf8.ValidString(title) {
		return title
	}

	var b strings.Builder
	for i := 0; i < len(title); {
		r, size := utf8.DecodeRuneInString(title[i:])
		if r == utf8.RuneError && size == 1 {
			b.WriteRune(rune(title[i]))
			i++
			continue
		}
		b.WriteString(title[i : i+size])
		i += size
	}
	return b.String()
}

// frontMatter returns the body between the first two "---" lines of a diagram.
func frontMatter(diagram string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(diagram, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return "", false
	}
	for i := 1; i < len(lines); i++ {
		if lines[i] == "---" {
			return strings.Join(lines[1:i], "\n"), true
		}
	}
	return "", false
}

// FuzzCodeBlockContent asserts that content placed in a fenced block comes back
// out of a parser unchanged.
//
// Content that holds a fence is included: CodeBlocks writes a longer one.
func FuzzCodeBlockContent(f *testing.F) {
	for _, seed := range boundarySeeds() {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, content string) {
		document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.CodeBlocks(markdown.SyntaxHighlightGo, content)
		})

		root, source := parse(t, document)
		blocks := nodesOfKind(root, ast.KindFencedCodeBlock)
		if len(blocks) != 1 {
			t.Fatalf("content %q produced %d fenced code blocks, want 1:\n%s", content, len(blocks), document)
		}

		block, ok := blocks[0].(*ast.FencedCodeBlock)
		if !ok {
			t.Fatalf("the parsed node is %T, want *ast.FencedCodeBlock", blocks[0])
		}

		var got strings.Builder
		for i := 0; i < block.Lines().Len(); i++ {
			line := block.Lines().At(i)
			got.Write(line.Value(source))
		}

		// The builder writes a line ending after the content, and a parser
		// reports the block's lines with theirs, so compare without the one at
		// the end. Content whose own last line is empty is indistinguishable
		// from that, which is why both sides are trimmed rather than one.
		if want, have := normalizeContent(content), normalizeContent(got.String()); want != have {
			t.Errorf("content %q came back as %q", want, have)
		}
	})
}

// normalizeContent puts code block content in the one shape a round trip can be
// compared in: every line ending resolved to "\n", and the trailing one dropped.
//
// A parser reads "\r", "\n", and "\r\n" as the same thing, so a round trip
// through a document cannot preserve which one the caller wrote. Nor can a
// document tell content ending in line breaks apart from content that does not,
// since the closing fence has to start on its own line either way, which is why
// every trailing one is dropped rather than a single one.
func normalizeContent(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimRight(s, "\n")
}

// TestAQuotedCodeBlockHoldsATabbedFence puts a code block in a quote. "> " leaves
// a tab only two columns to fill, so a fence behind a tab, which is too far
// indented to close a block at the top level, closes one there.
func TestAQuotedCodeBlockHoldsATabbedFence(t *testing.T) {
	t.Parallel()

	code := markdown.NewMarkdown(nil).CodeBlocks(markdown.SyntaxHighlightGo, "a\n\t```\nb").String()
	root, _ := parse(t, build(t, func(m *markdown.Markdown) *markdown.Markdown { return m.Blockquote(code) }))
	quote := firstOfKind(t, root, ast.KindBlockquote)
	if got := quote.ChildCount(); got != 1 || quote.FirstChild().Kind() != ast.KindFencedCodeBlock {
		t.Errorf("the quote holds %d blocks starting with %v, want one code block", got, quote.FirstChild().Kind())
	}
}

// TestACustomTableWithoutRowsIsATable checks that a header alone still gets the
// delimiter row that makes it a table, as Table writes it.
func TestACustomTableWithoutRowsIsATable(t *testing.T) {
	t.Parallel()

	root, _ := parse(t, build(t, func(m *markdown.Markdown) *markdown.Markdown {
		return m.CustomTable(markdown.TableSet{
			Header:    []string{"Name", "Age"},
			Alignment: []markdown.TableAlignment{markdown.AlignLeft},
		}, markdown.TableOptions{})
	}))
	if got := len(nodesOfKind(root, extast.KindTable)); got != 1 {
		t.Errorf("parsed %d tables, want 1", got)
	}
}

// TestACodeBlockHoldsAFenceInItsContent checks the fence CodeBlocks picks, and
// that a parser reads the document back as one block holding all of the content.
// The fence stays at three backticks whenever no line would close it, so those
// documents keep the bytes they had before CodeBlocks looked at its content.
func TestACodeBlockHoldsAFenceInItsContent(t *testing.T) {
	t.Parallel()

	for name, tt := range map[string]struct {
		content string
		fence   int
	}{
		"no backticks":              {"plain", 3},
		"empty":                     {"", 3},
		"two backticks":             {"``", 3},
		"fence":                     {"before\n```\nafter", 4},
		"whole markdown block":      {"```go\nx := 1\n```\n# not a heading", 4},
		"longer fence":              {"a\n`````\nb", 6},
		"longest of several":        {"```\n``````\n````", 7},
		"three spaces":              {"   ```\nb", 4},
		"four spaces":               {"    ```\nb", 3},
		"fence after indented":      {"    ```\n```\nb", 4},
		"tab before":                {"\t```\nb", 4},
		"space and tab before":      {" \t```\nb", 4},
		"three spaces and a tab":    {"   \t```\nb", 3},
		"tab and two spaces":        {"\t  ```\nb", 4},
		"two tabs before":           {"\t\t```\nb", 3},
		"spaces and tabs after":     {"``` \t \nb", 4},
		"info string":               {"```go\nb", 3},
		"inline code":               {"use ``` here\nb", 3},
		"text before":               {"x```\nb", 3},
		"tilde fence":               {"~~~\nb", 3},
		"CRLF":                      {"a\r\n```\r\nb", 4},
		"lone CR":                   {"a\r```\rb", 4},
		"first and last line":       {"```", 4},
		"no-break space is content": {"```\u00a0\nb", 3},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return m.CodeBlocks(markdown.SyntaxHighlightText, tt.content).PlainText("end")
			})
			fence := strings.Repeat("`", tt.fence)
			lf := internal.LineFeed()
			if want := fence + "text" + lf + tt.content + lf + fence + lf + "end" + lf; document != want {
				t.Errorf("document = %q, want %q", document, want)
			}

			root, source := parse(t, document)
			blocks := nodesOfKind(root, ast.KindFencedCodeBlock)
			if len(blocks) != 1 {
				t.Fatalf("parsed %d code blocks, want 1:\n%s", len(blocks), document)
			}
			if got := normalizeContent(string(blocks[0].Lines().Value(source))); got != normalizeContent(tt.content) {
				t.Errorf("content came back as %q, want %q", got, tt.content)
			}
		})
	}
}

// FuzzHeadingText asserts that a heading built from arbitrary text stays one
// heading, for the text a heading can hold.
//
// A heading is a single line by construction, so text carrying a line break is
// out of scope here: markdown has no multi-line heading to put it in. The rest
// of the punctuation that means something at the start of a line, "#" above all,
// has to be harmless.
func FuzzHeadingText(f *testing.F) {
	for _, seed := range boundarySeeds() {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		if strings.ContainsAny(text, "\r\n") {
			return
		}

		document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.H2(text)
		})

		root, _ := parse(t, document)
		if got := len(nodesOfKind(root, ast.KindHeading)); got != 1 {
			t.Errorf("H2(%q) produced %d headings, want 1:\n%s", text, got, document)
		}
	})
}

// FuzzLinkAndImageText asserts that a link or an image stays inline.
//
// The destination is not asserted for arbitrary input, because a URL holding a
// space or an unbalanced parenthesis has no inline form and the caller has to
// encode it. What has to hold for any input is that the helper cannot introduce
// block structure: a link built from a database value must not turn into a
// heading, a list, or a fenced block halfway through a paragraph.
func FuzzLinkAndImageText(f *testing.F) {
	for _, seed := range boundarySeeds() {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		if strings.ContainsAny(text, "\r\n") {
			// A line break in the text ends the paragraph, which is a property
			// of markdown rather than of these helpers.
			return
		}

		for name, inline := range map[string]string{
			"link":  markdown.Link(text, "https://example.com"),
			"image": markdown.Image(text, "https://example.com/image.png"),
			"url":   markdown.Link("the text", text),
		} {
			document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
				return m.PlainTextf("before %s after", inline)
			})

			root, _ := parse(t, document)
			for _, kind := range []ast.NodeKind{
				ast.KindHeading,
				ast.KindList,
				ast.KindFencedCodeBlock,
				ast.KindBlockquote,
				ast.KindThematicBreak,
			} {
				if got := len(nodesOfKind(root, kind)); got != 0 {
					t.Errorf("%s built from %q produced %d %s nodes, want 0:\n%s", name, text, got, kind, document)
				}
			}
		}
	})
}

// FuzzSafeLinkDestinationRoundTrips asserts the destination itself, for the
// destinations that have an inline form at all.
func FuzzSafeLinkDestinationRoundTrips(f *testing.F) {
	for _, seed := range []string{
		"https://go.dev",
		"https://example.com/page?a=1&b=2",
		"./relative/path.md",
		"#anchor",
		"mailto:someone@example.com",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, url string) {
		if url == "" || !isInlineDestination(url) {
			return
		}

		document := build(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.PlainText(markdown.Link("the text", url))
		})

		root, _ := parse(t, document)
		links := nodesOfKind(root, ast.KindLink)
		if len(links) != 1 {
			t.Fatalf("url %q produced %d links, want 1:\n%s", url, len(links), document)
		}

		link, ok := links[0].(*ast.Link)
		if !ok {
			t.Fatalf("the parsed node is %T, want *ast.Link", links[0])
		}
		if got := string(link.Destination); got != url {
			t.Errorf("url %q came back as %q", url, got)
		}
	})
}

// isInlineDestination reports whether url can be written between parentheses
// without being encoded first. Whitespace ends the destination, parentheses and
// angle brackets have to balance, and a control character is not a URL at all.
func isInlineDestination(url string) bool {
	if strings.ContainsAny(url, "()<>\\") {
		return false
	}
	for _, r := range url {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// mermaidBuilder names one mermaid subpackage and builds a small diagram with
// it.
//
// The list lives in the root package's tests because what it is used for is a
// property of the pair: a diagram is only ever seen by a reader after it has
// been handed to CodeBlocks, and it is the combination that has to hold. Seven
// lines per subpackage here beats a near-identical test file in each of the
// seventeen.
type mermaidBuilder struct {
	// name is the subpackage the diagram comes from.
	name string
	// build returns the diagram body, as CodeBlocks would receive it.
	build func() string
}

// mermaidBuilders holds one builder per mermaid subpackage. A new subpackage
// belongs here as soon as it exists.
func mermaidBuilders() []mermaidBuilder {
	return []mermaidBuilder{
		{
			name: "arch",
			build: func() string {
				return arch.NewArchitecture(io.Discard).
					Service("api", arch.IconServer, "API").
					String()
			},
		},
		{
			name: "block",
			build: func() string {
				return block.NewDiagram(io.Discard).
					Row(block.Node("a", block.WithNodeLabel("A"))).
					String()
			},
		},
		{
			name: "c4",
			build: func() string {
				return c4.NewDiagram(io.Discard).
					Person("customer", "Customer").
					System("ledger", "Ledger").
					Rel("customer", "ledger", "Uses").
					String()
			},
		},
		{
			name: "class",
			build: func() string {
				return class.NewDiagram(io.Discard).
					Class("Account", class.WithPublicField("string", "id")).
					String()
			},
		},
		{
			name: "er",
			build: func() string {
				return er.NewDiagram(io.Discard).
					NoRelationship(er.NewEntity("teachers", []*er.Attribute{
						{Type: "int", Name: "id", IsPrimaryKey: true, Comment: "Teacher ID"},
					})).
					String()
			},
		},
		{
			name: "flowchart",
			build: func() string {
				return flowchart.NewFlowchart(io.Discard).
					NodeWithText("A", "Node A").
					String()
			},
		},
		{
			name: "gantt",
			build: func() string {
				return gantt.NewChart(io.Discard).
					Section("Planning").
					Task("Design", "2024-01-01", "2d").
					String()
			},
		},
		{
			name: "gitgraph",
			build: func() string {
				return gitgraph.NewDiagram(io.Discard).
					Commit(gitgraph.WithCommitTag("v1.0.0")).
					String()
			},
		},
		{
			name: "kanban",
			build: func() string {
				return kanban.NewDiagram(io.Discard).
					Column("Todo").
					Task("Define scope").
					String()
			},
		},
		{
			name: "mindmap",
			build: func() string {
				return mindmap.NewDiagram(io.Discard).
					Root("Product").
					Child("Market").
					String()
			},
		},
		{
			name: "packet",
			build: func() string {
				return packet.NewDiagram(io.Discard).
					Field(0, 15, "Source Port").
					String()
			},
		},
		{
			name: "piechart",
			build: func() string {
				return piechart.NewPieChart(io.Discard).
					LabelAndIntValue("Go", 120).
					String()
			},
		},
		{
			name: "quadrant",
			build: func() string {
				return quadrant.NewChart(io.Discard).
					XAxis("Low Reach", "High Reach").
					Point("Campaign A", 0.3, 0.6).
					String()
			},
		},
		{
			name: "requirement",
			build: func() string {
				return requirement.NewDiagram(io.Discard).
					Requirement(
						"a requirement",
						requirement.WithID("1"),
						requirement.WithText("the system shall do the thing"),
						requirement.WithRisk(requirement.RiskLow),
						requirement.WithVerifyMethod(requirement.VerifyMethodTest),
					).
					String()
			},
		},
		{
			name: "sequence",
			build: func() string {
				return sequence.NewDiagram(io.Discard).
					SyncRequest("Client", "Server", "GET /users").
					String()
			},
		},
		{
			name: "state",
			build: func() string {
				return state.NewDiagram(io.Discard).
					State("Draft", "The order is being written").
					Transition("Draft", "Placed").
					String()
			},
		},
		{
			name: "userjourney",
			build: func() string {
				return userjourney.NewDiagram(io.Discard).
					Section("Discovery").
					Task("Find the site", userjourney.ScoreSatisfied, "Visitor").
					String()
			},
		},
		{
			name: "venn",
			build: func() string {
				return venn.NewDiagram(io.Discard).
					SetWithLabel("go", "Go").
					SetWithLabel("rust", "Rust").
					String()
			},
		},
		{
			name: "wardley",
			build: func() string {
				return wardley.NewMap(io.Discard).
					Anchor("Customer", 0.95, 0.95).
					Component("Checkout", 0.6, 0.8).
					Link("Customer", "Checkout").
					String()
			},
		},
		{
			name: "xychart",
			build: func() string {
				return xychart.NewDiagram(io.Discard).
					XAxisLabels("jan", "feb").
					Bar(5000, 6000).
					String()
			},
		},
	}
}

// TestReadmeShowsWhatTheGeneratorsProduce pins the README against the documents
// it links to.
//
// Every mermaid section shows a builder chain, then the document that chain
// produces, then a link to the committed sample under doc/. The three had drifted
// apart: the chains left out WithBlockSpacing while every generator used it, so a
// reader who copied an example and diffed the result against the linked file
// found a difference that nothing explained. Comparing them here is what keeps
// them together, since the samples are regenerated by "make generate" and the
// README is written by hand.
func TestReadmeShowsWhatTheGeneratorsProduce(t *testing.T) {
	t.Parallel()

	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("read README.md: %v", err)
	}

	// Normalized because git checks this file out with CRLF line endings on
	// Windows, where every line would otherwise end in a carriage return that
	// neither the pattern below nor the comparison expects.
	sections := readmeSamples(t, strings.ReplaceAll(string(readme), "\r\n", "\n"))
	if len(sections) == 0 {
		t.Fatal("found no linked samples in README.md; has the link wording changed?")
	}

	for name, shown := range sections {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The path is built from a directory name matched out of the
			// README by [\w-]+, so it cannot climb out of doc/.
			generated, err := os.ReadFile(filepath.Join("doc", name, "generated.md")) //nolint:gosec
			if err != nil {
				t.Fatalf("read the sample the README links to: %v", err)
			}

			want := strings.TrimRight(strings.ReplaceAll(string(generated), "\r\n", "\n"), "\n")
			if shown != want {
				t.Errorf(
					"the README block for %s is not what doc/%s/generated.md holds.\n"+
						"Run make generate, then copy the file into the README block.\n\ngot:\n%s\n\nwant:\n%s",
					name, name, shown, want,
				)
			}
		})
	}
}

// TestEveryExportedSymbolHasAnExample walks this module's packages and reports
// any exported function, or method on an exported type, that godoc would show
// without a runnable example beside it.
//
// The examples are the documentation this library ships: pkg.go.dev puts one
// under the symbol it is named for, and a reader deciding how to call something
// looks there first. Counting them here is what keeps a new API from arriving
// without one, since nothing else notices.
//
// Names have to match Go's rules exactly or godoc silently attaches the example
// to nothing: ExampleMarkdown_H1 for method H1 on Markdown, ExampleBold for the
// function Bold. The list of examples comes from go/doc rather than from a scan
// for the name, so an example that takes an argument, returns a value or has no
// output to check against does not count as documenting anything, which is what
// godoc does with it too.
func TestEveryExportedSymbolHasAnExample(t *testing.T) {
	t.Parallel()

	packages, err := filepath.Glob("mermaid/*")
	if err != nil {
		t.Fatalf("list the mermaid subpackages: %v", err)
	}
	packages = append(packages, ".")

	for _, dir := range packages {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()

			symbols, examples := exportedSymbols(t, dir)
			for _, symbol := range symbols {
				if !examples[symbol] {
					t.Errorf(
						"%s has no example. Add func %s() to %s/examples_test.go, with an // Output: block.",
						symbol, symbol, dir,
					)
				}
			}
		})
	}
}

// readmeSamples returns the document each "Plain text output" link is followed
// by, keyed by the directory under doc/ that it links to.
func readmeSamples(t *testing.T, readme string) map[string]string {
	t.Helper()

	link := regexp.MustCompile(`^Plain text output: \[markdown is here\]\(\./doc/([\w-]+)/generated\.md\)$`)
	samples := make(map[string]string)

	lines := strings.Split(readme, "\n")
	for i := 0; i < len(lines); i++ {
		m := link.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}

		// The sample follows the link inside a fence of four or more backticks,
		// long enough to hold the ```mermaid fence the document itself opens.
		if i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "````") {
			t.Errorf("the %s link is not followed by a fenced block", m[1])
			continue
		}
		close := strings.Repeat("`", len(lines[i+1])-len(strings.TrimLeft(lines[i+1], "`")))

		body := []string{}
		i += 2
		for i < len(lines) && lines[i] != close {
			body = append(body, lines[i])
			i++
		}
		if i >= len(lines) {
			t.Errorf("the block after the %s link is never closed", m[1])
			continue
		}
		samples[m[1]] = strings.Join(body, "\n")
	}
	return samples
}

// exportedSymbols returns the example name every exported symbol of the package
// in dir would be documented under, and the examples the package actually has.
//
// Types are in, because pkg.go.dev puts an example under a type and a reader
// looking at TableSet wants to see one filled in. Constants and variables are
// not: there are sixty one of them here, they are the enumerations a method
// takes rather than anything a caller calls, and an example under each would
// bury the page rather than document it.
func exportedSymbols(t *testing.T, dir string) ([]string, map[string]bool) {
	t.Helper()

	names, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}

	fset := token.NewFileSet()
	want := []string{}
	examples := map[string]bool{}
	for _, name := range names {
		file, err := parser.ParseFile(fset, name, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		if strings.HasSuffix(name, "_test.go") {
			// go/doc reports the examples godoc will actually show: it
			// leaves out anything that takes an argument, returns a value,
			// or has no output to check against, which a scan for the name
			// alone would count.
			for _, example := range doc.Examples(file) {
				if example.Output != "" {
					examples["Example"+example.Name] = true
				}
			}
			continue
		}
		want = append(want, documentedSymbols(file)...)
	}
	return want, examples
}

// documentedSymbols returns the example name each exported function, method on
// an exported type, and type in file would be documented under.
func documentedSymbols(file *goast.File) []string {
	symbols := []string{}
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *goast.FuncDecl:
			if !d.Name.IsExported() {
				continue
			}
			if symbol, ok := documentedAs(d); ok {
				symbols = append(symbols, symbol)
			}
		case *goast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				if ts, ok := spec.(*goast.TypeSpec); ok && ts.Name.IsExported() {
					symbols = append(symbols, "Example"+ts.Name.Name)
				}
			}
		}
	}
	return symbols
}

// documentedAs returns the example name godoc attaches to fn.
func documentedAs(fn *goast.FuncDecl) (string, bool) {
	if fn.Recv == nil {
		return "Example" + fn.Name.Name, true
	}
	if len(fn.Recv.List) != 1 {
		return "", false
	}

	receiver := fn.Recv.List[0].Type
	if star, ok := receiver.(*goast.StarExpr); ok {
		receiver = star.X
	}
	ident, ok := receiver.(*goast.Ident)
	if !ok || !ident.IsExported() {
		return "", false
	}
	return "Example" + ident.Name + "_" + fn.Name.Name, true
}

// TestABuilderBelongsToOneGoroutine pins the concurrency contract the package
// documentation states: a builder is not safe for concurrent use, and the way
// to build two documents at once is to build two builders.
//
// There is no test here that shares one builder between goroutines, because
// such a test is a data race: it would pass or fail depending on the scheduler,
// and under -race it would fail on purpose, which is not a test but a promise
// to break the build. What is pinned instead is the shape the contract points
// callers at, which has to keep working.
func TestABuilderBelongsToOneGoroutine(t *testing.T) {
	t.Parallel()

	const writers = 8

	documents := make([]string, writers)
	var wg sync.WaitGroup
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()

			// One builder per goroutine, which is what the contract asks for.
			documents[i] = markdown.NewMarkdown(io.Discard).
				H2(fmt.Sprintf("Section %d", i)).
				PlainText("Built on its own goroutine.").
				String()
		}()
	}
	wg.Wait()

	for i, document := range documents {
		if want := fmt.Sprintf("## Section %d", i); !strings.Contains(document, want) {
			t.Errorf("document %d = %q, want it to contain %q", i, document, want)
		}
	}
}

// Property-based tests: rapid draws the text, and goldmark (GFM) is the oracle
// that reads the document back. Each property states what must survive the
// round trip for any input, not only for the examples the other tests list.
// A failure prints the seed and a shrunk input; `go test -run <Name>
// -rapid.seed=<seed>` replays it and `-rapid.checks=10000` searches longer.

// buildDoc runs fn against a fresh builder and returns the document.
func buildDoc(t *rapid.T, fn func(*markdown.Markdown) *markdown.Markdown) string {
	buf := &bytes.Buffer{}
	if err := fn(markdown.NewMarkdown(buf)).Build(); err != nil {
		t.Fatalf("Build() = %v, want nil", err)
	}
	return buf.String()
}

// parseDoc reads the document back as parse does, for use inside rapid.
func parseDoc(src string) (ast.Node, []byte) {
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	source := []byte(src)
	return md.Parser().Parse(text.NewReader(source)), source
}

// anyCell draws cell text from all of Unicode, weighted toward the characters
// that end a cell or a row, or start inline markup.
func anyCell() *rapid.Generator[string] {
	special := rapid.SampledFrom([]string{"|", "\\", "\n", "\r", "\r\n", "`", "*", "_", "[", "]", "<", ">", "&", " ", "\t", "-", ":", "#"})
	piece := rapid.OneOf(special, rapid.String(), rapid.StringMatching(`[a-z]{1,4}`))
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOfN(piece, 0, 6).Draw(t, "pieces"), "")
	})
}

func TestPropertyAnEscapedTableKeepsItsShape(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		cols := rapid.IntRange(1, 4).Draw(t, "cols")
		header := make([]string, cols)
		for i := range header {
			header[i] = rapid.StringMatching(`[a-z]{1,6}`).Draw(t, "header")
		}
		rows := rapid.SliceOfN(rapid.SliceOfN(anyCell(), cols, cols), 1, 4).Draw(t, "rows")

		document := buildDoc(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.Table(markdown.TableSet{Header: header, Rows: rows, EscapeCells: true})
		})
		root, _ := parseDoc(document)
		tables := nodesOfKind(root, extast.KindTable)
		if len(tables) != 1 {
			t.Fatalf("the document parsed with %d tables, want 1:\n%s", len(tables), document)
		}
		bodyRows := nodesOfKind(tables[0], extast.KindTableRow)
		if len(bodyRows) != len(rows) {
			t.Fatalf("the table parsed with %d body rows, want %d:\n%s", len(bodyRows), len(rows), document)
		}
		for i, row := range bodyRows {
			if got := row.ChildCount(); got != cols {
				t.Fatalf("row %d parsed with %d cells, want %d:\n%s", i, got, cols, document)
			}
		}
	})
}

// plainWords draws text that carries no markdown of its own, so whatever the
// parser reads back must be exactly that text.
func plainWords() *rapid.Generator[string] {
	return rapid.StringMatching(`[A-Za-z0-9]+( [A-Za-z0-9]+){0,4}`)
}

func TestPropertyListsParseWithTheirItems(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		items := rapid.SliceOfN(plainWords(), 1, 8).Draw(t, "items")
		ordered := rapid.Bool().Draw(t, "ordered")
		document := buildDoc(t, func(m *markdown.Markdown) *markdown.Markdown {
			if ordered {
				return m.OrderedList(items...)
			}
			return m.BulletList(items...)
		})
		root, source := parseDoc(document)
		lists := nodesOfKind(root, ast.KindList)
		if len(lists) != 1 {
			t.Fatalf("the document parsed with %d lists, want 1:\n%s", len(lists), document)
		}
		list, ok := lists[0].(*ast.List)
		if !ok {
			t.Fatalf("the list node is a %T", lists[0])
		}
		if got := list.IsOrdered(); got != ordered {
			t.Fatalf("the list parsed as ordered=%v, want %v:\n%s", got, ordered, document)
		}
		got := nodesOfKind(lists[0], ast.KindListItem)
		if len(got) != len(items) {
			t.Fatalf("the list parsed with %d items, want %d:\n%s", len(got), len(items), document)
		}
		for i, item := range got {
			if text := cellText(item, source); text != items[i] {
				t.Fatalf("item %d parsed as %q, want %q:\n%s", i, text, items[i], document)
			}
		}
	})
}

func TestPropertyHeadingsParseAtTheirLevel(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		type heading struct {
			level int
			text  string
		}
		hs := rapid.SliceOfN(rapid.Custom(func(t *rapid.T) heading {
			return heading{level: rapid.IntRange(1, 6).Draw(t, "level"), text: plainWords().Draw(t, "text")}
		}), 1, 8).Draw(t, "headings")

		document := buildDoc(t, func(m *markdown.Markdown) *markdown.Markdown {
			for _, h := range hs {
				switch h.level {
				case 1:
					m.H1(h.text)
				case 2:
					m.H2(h.text)
				case 3:
					m.H3(h.text)
				case 4:
					m.H4(h.text)
				case 5:
					m.H5(h.text)
				default:
					m.H6(h.text)
				}
			}
			return m
		})
		root, source := parseDoc(document)
		got := nodesOfKind(root, ast.KindHeading)
		if len(got) != len(hs) {
			t.Fatalf("the document parsed with %d headings, want %d:\n%s", len(got), len(hs), document)
		}
		for i, n := range got {
			h, ok := n.(*ast.Heading)
			if !ok {
				t.Fatalf("the heading node is a %T", n)
			}
			if h.Level != hs[i].level || cellText(h, source) != hs[i].text {
				t.Fatalf("heading %d parsed as H%d %q, want H%d %q:\n%s", i, h.Level, cellText(h, source), hs[i].level, hs[i].text, document)
			}
		}
	})
}

func TestPropertyACodeBlockHoldsItsContent(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(anyCell().Filter(func(s string) bool {
			return !strings.ContainsAny(s, "\r\n")
		}), 1, 6).Draw(t, "lines")
		content := strings.Join(lines, "\n")
		document := buildDoc(t, func(m *markdown.Markdown) *markdown.Markdown {
			return m.CodeBlocks(markdown.SyntaxHighlightGo, content)
		})
		root, source := parseDoc(document)
		blocks := nodesOfKind(root, ast.KindFencedCodeBlock)
		if len(blocks) != 1 {
			t.Fatalf("the document parsed with %d code blocks, want 1:\n%s", len(blocks), document)
		}
		var b strings.Builder
		l := blocks[0].Lines()
		for i := 0; i < l.Len(); i++ {
			seg := l.At(i)
			b.Write(seg.Value(source))
		}
		// The builder writes the platform line feed (CRLF on Windows), so
		// the lines read back are compared with LF endings.
		got := strings.TrimSuffix(strings.ReplaceAll(b.String(), "\r\n", "\n"), "\n")
		if got != content {
			t.Fatalf("the code block holds %q, want %q:\n%s", got, content, document)
		}
	})
}

// blockKinds lists the kinds of the top-level blocks of a parsed document.
func blockKinds(root ast.Node) []string {
	var kinds []string
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		kinds = append(kinds, n.Kind().String())
	}
	return kinds
}

// A document op appends one block to a builder.
type docOp struct {
	name  string
	apply func(*markdown.Markdown) *markdown.Markdown
}

func anyOp() *rapid.Generator[docOp] {
	return rapid.Custom(func(t *rapid.T) docOp {
		words := plainWords().Draw(t, "words")
		switch rapid.IntRange(0, 12).Draw(t, "op") {
		case 0:
			return docOp{"H1", func(m *markdown.Markdown) *markdown.Markdown { return m.H1(words) }}
		case 1:
			return docOp{"H3", func(m *markdown.Markdown) *markdown.Markdown { return m.H3(words) }}
		case 2:
			return docOp{"PlainText", func(m *markdown.Markdown) *markdown.Markdown { return m.PlainText(words) }}
		case 3:
			return docOp{"BulletList", func(m *markdown.Markdown) *markdown.Markdown { return m.BulletList(words, words) }}
		case 4:
			return docOp{"OrderedList", func(m *markdown.Markdown) *markdown.Markdown { return m.OrderedList(words) }}
		case 5:
			return docOp{"CodeBlocks", func(m *markdown.Markdown) *markdown.Markdown { return m.CodeBlocks(markdown.SyntaxHighlightGo, words) }}
		case 6:
			return docOp{"Blockquote", func(m *markdown.Markdown) *markdown.Markdown { return m.Blockquote(words) }}
		case 7:
			return docOp{"Table", func(m *markdown.Markdown) *markdown.Markdown {
				return m.Table(markdown.TableSet{Header: []string{"h"}, Rows: [][]string{{words}}})
			}}
		case 8:
			return docOp{"HorizontalRule", func(m *markdown.Markdown) *markdown.Markdown { return m.HorizontalRule() }}
		case 9:
			return docOp{"CheckBox", func(m *markdown.Markdown) *markdown.Markdown {
				return m.CheckBox([]markdown.CheckBoxSet{{Text: words}, {Checked: true, Text: words}})
			}}
		case 10:
			return docOp{"Details", func(m *markdown.Markdown) *markdown.Markdown { return m.Details(words, words) }}
		case 11:
			return docOp{"H2", func(m *markdown.Markdown) *markdown.Markdown { return m.H2(words) }}
		default:
			return docOp{"Note", func(m *markdown.Markdown) *markdown.Markdown { return m.Note(words) }}
		}
	})
}

// TestMetamorphicBlockSpacingKeepsTheStructure: WithBlockSpacing only adds
// blank lines between blocks, so the same calls with and without it must parse
// into the same sequence of blocks.
func TestMetamorphicBlockSpacingKeepsTheStructure(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		// Consecutive PlainText lines are one paragraph without the option and
		// one paragraph each with it; that difference is the option's purpose.
		ops := rapid.SliceOfN(anyOp(), 1, 8).Filter(func(ops []docOp) bool {
			for i := 1; i < len(ops); i++ {
				if ops[i-1].name == "PlainText" && ops[i].name == "PlainText" {
					return false
				}
			}
			return true
		}).Draw(t, "ops")
		names := make([]string, 0, len(ops))
		for _, op := range ops {
			names = append(names, op.name)
		}
		render := func(opts ...markdown.Option) string {
			buf := &bytes.Buffer{}
			m := markdown.NewMarkdown(buf, opts...)
			for _, op := range ops {
				m = op.apply(m)
			}
			if err := m.Build(); err != nil {
				t.Fatalf("Build() = %v", err)
			}
			return buf.String()
		}
		compact, spaced := render(), render(markdown.WithBlockSpacing())
		rootCompact, _ := parseDoc(compact)
		rootSpaced, _ := parseDoc(spaced)
		a, b := blockKinds(rootCompact), blockKinds(rootSpaced)
		if strings.Join(a, ",") != strings.Join(b, ",") {
			t.Fatalf("%v parse differently:\ncompact %v\n%s\nspaced %v\n%s", names, a, compact, b, spaced)
		}
	})
}

// The tests below check EscapeText with goldmark as the oracle: text passed
// through it and written as a paragraph has to come back as the same text, with
// no markup the parser found in it.
//
// The input is limited to what the godoc promises. A line break, a blank line,
// and spaces or tabs at either end of a line are left to Markdown, which joins,
// splits or trims them, so the round trip uses one line with no outer spaces or
// tabs. A NUL byte is replaced with U+FFFD by every CommonMark parser, which
// is not markup either, so it is left out of the round trip too.

// fataler is the part of testing.TB that rapid.T also has.
type fataler interface {
	Helper()
	Fatalf(format string, args ...any)
}

// renderEscapedParagraph writes EscapeText(s) as a paragraph and returns the
// document and the text a renderer shows for it.
func renderEscapedParagraph(tb fataler, s string) (document, shown string) {
	tb.Helper()

	document = markdown.NewMarkdown(nil).PlainText(markdown.EscapeText(s)).String()
	buf := &bytes.Buffer{}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	if err := md.Convert([]byte(document), buf); err != nil {
		tb.Fatalf("goldmark could not render %q: %v", document, err)
	}

	rendered := buf.String()
	inner, ok := strings.CutPrefix(rendered, "<p>")
	if ok {
		inner, ok = strings.CutSuffix(inner, "</p>\n")
	}
	if !ok {
		tb.Fatalf("%q rendered as %q, want one paragraph", document, rendered)
	}
	return document, html.UnescapeString(inner)
}

// markupKinds returns the kinds of the nodes in root that are neither a
// paragraph, an indented code block nor plain text. EscapeText promises that
// the list is empty for any input.
func markupKinds(root ast.Node) []string {
	var kinds []string
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindDocument, ast.KindParagraph, ast.KindCodeBlock, ast.KindText:
		default:
			kinds = append(kinds, n.Kind().String())
		}
		return ast.WalkContinue, nil
	})
	return kinds
}

// roundTrips reports whether s is in the range where EscapeText promises that
// the renderer shows exactly s.
func roundTrips(s string) bool {
	return s != "" && utf8.ValidString(s) &&
		!strings.ContainsAny(s, "\r\n\x00") && strings.Trim(s, " \t") == s
}

func TestEscapedTextKeepsWhitespaceToMarkdown(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		in        string
		wantKinds []string
	}{
		"four leading spaces start a code block": {in: "    *code*", wantKinds: []string{"CodeBlock"}},
		"a leading tab starts a code block":      {in: "\t*code*", wantKinds: []string{"CodeBlock"}},
		"a blank line starts a new paragraph":    {in: "*a*\n\n*b*", wantKinds: []string{"Paragraph", "Paragraph"}},
		"a line break stays in the paragraph":    {in: "# a\n- b", wantKinds: []string{"Paragraph"}},
		"a setext underline stays text":          {in: "a\n===", wantKinds: []string{"Paragraph"}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			document := markdown.NewMarkdown(nil).PlainText(markdown.EscapeText(tt.in)).String()
			root, _ := parse(t, document)
			if kinds := markupKinds(root); len(kinds) != 0 {
				t.Errorf("%q parsed with markup %v:\n%s", tt.in, kinds, document)
			}
			if got := blockKinds(root); strings.Join(got, ",") != strings.Join(tt.wantKinds, ",") {
				t.Errorf("%q parsed as blocks %v, want %v:\n%s", tt.in, got, tt.wantKinds, document)
			}
		})
	}
}

// TestEscapedTextKeepsTheHardBreak pins the one line break the godoc says
// does not join two lines: two spaces before it make a hard break.
func TestEscapedTextKeepsTheHardBreak(t *testing.T) {
	t.Parallel()

	document := markdown.NewMarkdown(nil).PlainText(markdown.EscapeText("*a*  \n*b*")).String()
	buf := &bytes.Buffer{}
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote))
	if err := md.Convert([]byte(document), buf); err != nil {
		t.Fatalf("goldmark could not render %q: %v", document, err)
	}
	if want := "<p>*a*<br>\n*b*</p>\n"; buf.String() != want {
		t.Errorf("%q rendered as %q, want %q", document, buf.String(), want)
	}
}

// anyText draws text weighted toward Markdown syntax, including the inputs the
// GFM extensions turn into links, tables, strikethrough and task lists.
func anyText() *rapid.Generator[string] {
	special := rapid.SampledFrom([]string{
		"*", "_", "`", "~", "|", "\\", "[", "]", "(", ")", "<", ">", "&", "#", "!",
		"-", "+", "=", ":", ".", "\"", "'", "^", "$", "{", "}", "@", "%", " ", "\t",
		"**", "~~", "```", "[a](b)", "![a](b)", "<br>", "<!-- c -->", "&amp;", "&#42;",
		"[ ] ", "[^1]", "1. ", "- ", "> ", "# ", "---", "| a | b |",
		"www.example.com", "https://example.com/a_b", "user@example.com",
	})
	piece := rapid.OneOf(special, rapid.String(), rapid.StringMatching(`[a-z]{1,4}`))
	return rapid.Custom(func(t *rapid.T) string {
		return strings.Join(rapid.SliceOfN(piece, 1, 8).Draw(t, "pieces"), "")
	})
}

func TestPropertyEscapedTextReadsBackAsWritten(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		in := anyText().Filter(roundTrips).Draw(t, "text")

		document, shown := renderEscapedParagraph(t, in)
		if shown != in {
			t.Fatalf("EscapeText(%q) rendered as %q:\n%s", in, shown, document)
		}
	})
}

// FuzzEscapedTextHasNoMarkup asserts the promise of EscapeText for any input:
// the parser finds no markup in the result, and, within the range the godoc
// describes, a renderer shows the input unchanged.
func FuzzEscapedTextHasNoMarkup(f *testing.F) {
	for _, seed := range append(boundarySeeds(),
		"*a* _b_ `c`", "[a](b)", "<b>x</b>", "&amp;", "www.example.com", "user@example.com",
		"| a | b |", "~~s~~", "[ ] t", "[^1]", "    code", "a\n===", "a  \nb", `a\`,
	) {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, in string) {
		document := markdown.NewMarkdown(nil).PlainText(markdown.EscapeText(in)).String()
		root, _ := parse(t, document)
		if kinds := markupKinds(root); len(kinds) != 0 {
			t.Fatalf("EscapeText(%q) parsed with markup %v:\n%s", in, kinds, document)
		}

		if roundTrips(in) {
			if _, shown := renderEscapedParagraph(t, in); shown != in {
				t.Fatalf("EscapeText(%q) rendered as %q:\n%s", in, shown, document)
			}
		}
	})
}
