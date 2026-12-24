package markdown

import (
	"fmt"
	"net/url"
	"strings"
)

// badge appends a shields.io badge that shows text in color.
func (m *Markdown) badge(text, color string) *Markdown {
	m.body = append(m.body, fmt.Sprintf("![Badge](https://img.shields.io/badge/%s-%s)", escapeBadgeText(text), color))
	return m
}

// escapeBadgeText percent-encodes what would end a link destination or the
// path of a URL, such as a space, a parenthesis or a question mark. A percent
// sign that already starts an escape is left alone, so text the caller has
// encoded is not encoded twice.
func escapeBadgeText(text string) string {
	var b strings.Builder
	start := 0
	for i := 0; i+2 < len(text); i++ {
		if text[i] == '%' && isHexDigit(text[i+1]) && isHexDigit(text[i+2]) {
			b.WriteString(url.PathEscape(text[start:i]))
			b.WriteString(text[i : i+3])
			i += 2
			start = i + 1
		}
	}
	b.WriteString(url.PathEscape(text[start:]))
	return b.String()
}

// isHexDigit reports whether c is a hexadecimal digit.
func isHexDigit(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// RedBadge set text with red badge format. Characters that cannot stand in the
// badge URL are percent-encoded, so text from a third party needs no escaping.
// As on shields.io, a dash separates a label from a message and an underscore
// is shown as a space.
func (m *Markdown) RedBadge(text string) *Markdown {
	return m.badge(text, "red")
}

// RedBadgef set text with red badge format. It is similar to fmt.Sprintf.
func (m *Markdown) RedBadgef(format string, args ...interface{}) *Markdown {
	return m.RedBadge(fmt.Sprintf(format, args...))
}

// YellowBadge set text with yellow badge format. Characters that cannot stand in the
// badge URL are percent-encoded, so text from a third party needs no escaping.
// As on shields.io, a dash separates a label from a message and an underscore
// is shown as a space.
func (m *Markdown) YellowBadge(text string) *Markdown {
	return m.badge(text, "yellow")
}

// YellowBadgef set text with yellow badge format. It is similar to fmt.Sprintf.
func (m *Markdown) YellowBadgef(format string, args ...interface{}) *Markdown {
	return m.YellowBadge(fmt.Sprintf(format, args...))
}

// GreenBadge set text with green badge format. Characters that cannot stand in the
// badge URL are percent-encoded, so text from a third party needs no escaping.
// As on shields.io, a dash separates a label from a message and an underscore
// is shown as a space.
func (m *Markdown) GreenBadge(text string) *Markdown {
	return m.badge(text, "green")
}

// GreenBadgef set text with green badge format. It is similar to fmt.Sprintf.
func (m *Markdown) GreenBadgef(format string, args ...interface{}) *Markdown {
	return m.GreenBadge(fmt.Sprintf(format, args...))
}

// BlueBadge set text with blue badge format. Characters that cannot stand in the
// badge URL are percent-encoded, so text from a third party needs no escaping.
// As on shields.io, a dash separates a label from a message and an underscore
// is shown as a space.
func (m *Markdown) BlueBadge(text string) *Markdown {
	return m.badge(text, "blue")
}

// BlueBadgef set text with blue badge format. It is similar to fmt.Sprintf.
func (m *Markdown) BlueBadgef(format string, args ...interface{}) *Markdown {
	return m.BlueBadge(fmt.Sprintf(format, args...))
}
