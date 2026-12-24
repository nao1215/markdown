package markdown

import (
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

const badgePrefix = "https://img.shields.io/badge/"

// badgeMethods maps the color each method writes to the method.
func badgeMethods() map[string]func(*Markdown, string) *Markdown {
	return map[string]func(*Markdown, string) *Markdown{
		"red":    (*Markdown).RedBadge,
		"yellow": (*Markdown).YellowBadge,
		"green":  (*Markdown).GreenBadge,
		"blue":   (*Markdown).BlueBadge,
	}
}

// onlyBadge parses doc and returns the destination of its one image. Anything
// else in the document but that image and its alt text fails the test.
func onlyBadge(t *testing.T, doc string) string {
	t.Helper()
	source := []byte(doc)
	root := goldmark.New(goldmark.WithExtensions(extension.GFM)).Parser().Parse(text.NewReader(source))
	paragraph := root.FirstChild()
	if paragraph == nil || paragraph.NextSibling() != nil || paragraph.ChildCount() != 1 {
		t.Fatalf("%q is not a single image", doc)
	}
	image, ok := paragraph.FirstChild().(*ast.Image)
	if !ok {
		t.Fatalf("%q renders as %s, want an image", doc, paragraph.FirstChild().Kind())
	}
	return string(image.Destination)
}

func TestBadgeKeepsAnyTextInsideItsURL(t *testing.T) {
	t.Parallel()

	texts := []string{
		"coverage 96%", "v1.2 (beta)", "a/b?c#d", "100%", "日本語", "line\nbreak", " spaces ", "&copy;", `back\slash`, "a|b", "<b>\"q\"</b>",
		"x) [click](https://evil.example/?a=", "x-foo)![pwn](https://evil", "((", "))", "]", "\x00\x7f\xff",
	}
	texts = slices.Grow(texts, 256)
	for b := range 256 {
		texts = append(texts, "a"+string([]byte{byte(b)})+"b")
	}
	for color, badge := range badgeMethods() {
		t.Run(color, func(t *testing.T) {
			t.Parallel()
			for _, label := range texts {
				destination := onlyBadge(t, badge(NewMarkdown(io.Discard), label).String())
				path, found := strings.CutPrefix(destination, badgePrefix)
				if !found {
					t.Fatalf("%q: destination %q left the badge URL", label, destination)
				}
				if got, err := url.PathUnescape(path); err != nil || got != label+"-"+color || strings.ContainsAny(path, "/?#") {
					t.Errorf("%q: path %q decodes to %q, %v", label, path, got, err)
				}
			}
		})
	}
}

func TestBadgeLeavesURLReadyTextAlone(t *testing.T) {
	t.Parallel()

	// A dash separates label and message on shields.io, an underscore is a space,
	// and callers may have percent-encoded the text themselves.
	for _, label := range []string{"Hello", "build-passing", "red_badge", "dash--ed", "v1.2.3", "coverage%2096%25", "a%2fb"} {
		want := "![Badge](" + badgePrefix + label + "-red)"
		if got := NewMarkdown(io.Discard).RedBadge(label).String(); got != want {
			t.Errorf("RedBadge(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestEscapeBadgeTextKeepsOnlyValidEscapes(t *testing.T) {
	t.Parallel()

	for b := range 256 {
		c := string([]byte{byte(b)})
		_, err := strconv.ParseUint(c, 16, 8)
		for _, label := range []string{"%" + c + "0", "%0" + c} {
			kept := escapeBadgeText(label) == label
			if want := err == nil; kept != want {
				t.Errorf("escapeBadgeText(%q) kept it = %v, want %v", label, kept, want)
			}
		}
	}
	for label, want := range map[string]string{"": "", "%": "%25", "%2": "%252", "%%20": "%25%20", "%20%21": "%20%21", "a %20 b": "a%20%20%20b"} {
		if got := escapeBadgeText(label); got != want {
			t.Errorf("escapeBadgeText(%q) = %q, want %q", label, got, want)
		}
	}
}
