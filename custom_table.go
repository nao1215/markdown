package markdown

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// The table CustomTable writes was rendered by tablewriter until v1.3.0. The
// code below writes the same bytes for the part of it CustomTable used, except
// that a header without rows gets a delimiter row too, that formatting the header
// leaves the rows alone, and that widths do not depend on the environment.
//
// headerTitle and splitCamelCase are adapted from its Title and SplitCamelCase,
// which come with this license. tablewriter took SplitCamelCase from
// github.com/fatih/camelcase, under the same license, Copyright (c) 2015 Fatih
// Arslan.
//
//	Copyright (C) 2014 by Oleku Konko
//
//	Permission is hereby granted, free of charge, to any person obtaining a copy
//	of this software and associated documentation files (the "Software"), to deal
//	in the Software without restriction, including without limitation the rights
//	to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
//	copies of the Software, and to permit persons to whom the Software is
//	furnished to do so, subject to the following conditions:
//
//	The above copyright notice and this permission notice shall be included in
//	all copies or substantial portions of the Software.
//
//	THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
//	IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
//	FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
//	AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
//	LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
//	OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
//	THE SOFTWARE.

// tableTab is what a tab inside a cell becomes. The width is fixed so that a
// table does not depend on the terminal or the directory it is built in.
const tableTab = "    "

// ansiSequence matches the terminal escape sequences that take no columns: CSI
// (colors) and OSC (hyperlinks).
var ansiSequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]|\x1b\\].*?(?:\x1b\\\\|\x07)")

// renderPaddedTable renders a table whose cells are padded to line up in the
// source: headers centered, rows left aligned. Lines end with "\n".
//
// Rows may be shorter or longer than the header; missing cells are blank.
func renderPaddedTable(header []string, rows [][]string, formatHeader bool) string {
	head := tableLines(header, formatHeader)
	columns := len(header)
	body := make([][][]string, len(rows))
	for i, row := range rows {
		body[i] = tableLines(row, false)
		columns = max(columns, len(row))
	}

	widths := make([]int, columns)
	measure := func(lines [][]string) {
		for _, line := range lines {
			for i, cell := range line {
				widths[i] = max(widths[i], displayWidth(cell))
			}
		}
	}
	measure(head)
	for _, lines := range body {
		measure(lines)
	}

	var b strings.Builder
	for _, line := range head {
		writeTableLine(&b, line, widths, true)
	}
	if len(head) > 0 {
		for _, width := range widths {
			b.WriteString("|")
			b.WriteString(strings.Repeat("-", width+2)) //nolint:mnd // one space on each side of the cell
		}
		b.WriteString("|\n")
	}
	for _, lines := range body {
		for i, line := range lines {
			if i > 0 && strings.Join(line, "") == "" {
				continue // a line break left nothing on this line in any cell
			}
			writeTableLine(&b, line, widths, false)
		}
	}
	return b.String()
}

// tableLines expands the tabs in the cells of one row, formats them when asked,
// and splits them into the lines the row takes. A cell with fewer lines than its neighbors is blank on the rest.
func tableLines(row []string, formatText bool) [][]string {
	var lines [][]string
	for column, cell := range row {
		cell = strings.ReplaceAll(cell, "\t", tableTab)
		if formatText {
			cell = headerTitle(strings.Join(splitCamelCase(cell), " "))
		}
		for i, text := range strings.Split(cell, "\n") {
			if i == len(lines) {
				lines = append(lines, make([]string, len(row)))
			}
			lines[i][column] = text
		}
	}
	return lines
}

// writeTableLine writes one line of cells, each padded to its column width.
func writeTableLine(b *strings.Builder, line []string, widths []int, center bool) {
	for i, width := range widths {
		cell := ""
		if i < len(line) {
			cell = line[i]
		}
		right := width - displayWidth(cell)
		left := 0
		if center {
			left = right / 2 //nolint:mnd // the odd space goes to the right
			right -= left
		}
		b.WriteString("| ")
		b.WriteString(strings.Repeat(" ", left))
		b.WriteString(cell)
		b.WriteString(strings.Repeat(" ", right))
		b.WriteString(" ")
	}
	b.WriteString("|\n")
}

// displayWidth returns how many terminal columns s takes. It adds up the width
// of each rune, so an emoji joined from several counts every part.
func displayWidth(s string) int {
	if strings.Contains(s, "\x1b") {
		s = ansiSequence.ReplaceAllLiteralString(s, "")
	}
	// displaywidth.Rune would read package defaults that a program can change.
	var options displaywidth.Options
	width := 0
	for _, r := range s {
		width += options.Rune(r)
	}
	return width
}

// headerTitle upper-cases s and turns underscores into spaces. A dot becomes a
// space too, unless each side of it is a digit, a space or the end of s.
func headerTitle(s string) string {
	runes := []rune(s)
	keepsDot := func(i int) bool {
		return i < 0 || i >= len(runes) || runes[i] == ' ' || ('0' <= runes[i] && runes[i] <= '9')
	}
	for i, r := range runes {
		if r == '_' || (r == '.' && (!keepsDot(i-1) || !keepsDot(i+1))) {
			runes[i] = ' '
		}
	}
	title := strings.TrimSpace(string(runes))
	if title == "" && s != "" {
		return " "
	}
	return strings.ToUpper(title)
}

// splitCamelCase splits s where the kind of character changes: lower case,
// upper case, digit or anything else. The last upper case letter before a lower
// case one starts the next word, so "HTTPServer" is "HTTP" and "Server". Words
// that are blank or a single underscore are dropped.
func splitCamelCase(s string) []string {
	if !utf8.ValidString(s) {
		return []string{s}
	}

	const (
		lower = iota + 1
		upper
		digit
		other
	)
	var groups [][]rune
	last := 0
	for _, r := range s {
		class := other
		switch {
		case unicode.IsLower(r):
			class = lower
		case unicode.IsUpper(r):
			class = upper
		case unicode.IsDigit(r):
			class = digit
		}
		if class != last {
			groups = append(groups, nil)
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], r)
		last = class
	}

	for i := 0; i+1 < len(groups); i++ {
		if end := len(groups[i]) - 1; unicode.IsUpper(groups[i][0]) && unicode.IsLower(groups[i+1][0]) {
			groups[i+1] = append([]rune{groups[i][end]}, groups[i+1]...)
			groups[i] = groups[i][:end]
		}
	}

	var words []string
	for _, group := range groups {
		if word := string(group); strings.TrimSpace(word) != "" && word != "_" {
			words = append(words, word)
		}
	}
	return words
}
