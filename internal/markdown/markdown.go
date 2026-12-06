// Package markdown provides the small, line-based Markdown reading the rules
// need: fenced blocks (blockquotes included), inline code spans, link and
// reference-definition targets, and GitHub heading anchors.
package markdown

import (
	"fmt"
	"strings"
	"unicode"
)

// fenceOpen reports whether a line opens a CommonMark code fence: up to
// three spaces, then a run of at least three backticks or tildes (a
// backtick fence's info string holds no backtick). It returns the marker and
// its length.
func fenceOpen(l string) (marker byte, n int, ok bool) {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 || t == "" || (t[0] != '`' && t[0] != '~') {
		return 0, 0, false
	}
	for n < len(t) && t[n] == t[0] {
		n++
	}
	if n < 3 || (t[0] == '`' && strings.IndexByte(t[n:], '`') >= 0) {
		return 0, 0, false
	}
	return t[0], n, true
}

// fenceCloses reports whether a line closes a fence opened with marker x n:
// the same character, at least as many, and nothing after it but spaces.
func fenceCloses(l string, marker byte, n int) bool {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 {
		return false
	}
	k := 0
	for k < len(t) && t[k] == marker {
		k++
	}
	return k >= n && strings.TrimSpace(t[k:]) == ""
}

// unquote strips the blockquote markers of a line (each up to three spaces,
// a ">" and one optional space) and returns how many it stripped and the
// rest.
func unquote(l string) (depth int, rest string) {
	for {
		t := strings.TrimLeft(l, " ")
		if len(l)-len(t) > 3 || !strings.HasPrefix(t, ">") {
			return depth, l
		}
		l = strings.TrimPrefix(t[1:], " ")
		depth++
	}
}

// FenceScan returns the lines of a Markdown text with every fenced-block
// line, fences included, blanked, so a fence's content is never read as a
// definition, heading, reference or link, plus the 1-based line of a fence
// left open at the end, or 0. A fence inside a blockquote is read after its
// quote markers and closes when its quote ends, as CommonMark has it.
func FenceScan(text string) ([]string, int) {
	lines := strings.Split(text, "\n")
	var marker byte
	n, open, quote := 0, 0, 0
	for i, l := range lines {
		depth, body := unquote(l)
		if open != 0 {
			if depth >= quote {
				if depth == quote && fenceCloses(body, marker, n) {
					open = 0
				}
				lines[i] = ""
				continue
			}
			open = 0
		}
		if m, k, ok := fenceOpen(body); ok {
			marker, n, open, quote = m, k, i+1, depth
			lines[i] = ""
		}
	}
	return lines, open
}

// Unfenced returns the lines of a Markdown text with every fenced block
// blanked out; line numbers are kept (see FenceScan).
func Unfenced(text string) []string {
	lines, _ := FenceScan(text)
	return lines
}

// CodeSpans returns the inline code spans of a Markdown text, with the line
// each starts on. Fenced blocks are skipped.
func CodeSpans(text string) (spans []string, lines []int) {
	for i, l := range Unfenced(text) {
		for {
			start := strings.IndexByte(l, '`')
			if start < 0 {
				break
			}
			n := 0
			for start+n < len(l) && l[start+n] == '`' {
				n++
			}
			fence := l[start : start+n]
			rest := l[start+n:]
			end := strings.Index(rest, fence)
			if end < 0 {
				break
			}
			spans = append(spans, strings.TrimSpace(rest[:end]))
			lines = append(lines, i+1)
			l = rest[end+n:]
		}
	}
	return spans, lines
}

// WithoutCodeSpans drops the inline code spans of one line.
func WithoutCodeSpans(l string) string {
	var b strings.Builder
	for {
		start := strings.IndexByte(l, '`')
		if start < 0 {
			break
		}
		n := 0
		for start+n < len(l) && l[start+n] == '`' {
			n++
		}
		end := strings.Index(l[start+n:], l[start:start+n])
		if end < 0 {
			break
		}
		b.WriteString(l[:start])
		l = l[start+n+end+n:]
	}
	b.WriteString(l)
	return b.String()
}

// refDefinition parses a reference-style link definition ("[label]: target")
// on one line. split reports a definition whose target is not on its line,
// which CommonMark allows but this check does not follow.
func refDefinition(l string) (target string, ok, split bool) {
	t := strings.TrimLeft(l, " ")
	if len(l)-len(t) > 3 || !strings.HasPrefix(t, "[") {
		return "", false, false
	}
	j := strings.Index(t, "]:")
	if j <= 1 {
		return "", false, false
	}
	rest := strings.TrimSpace(t[j+2:])
	if rest == "" {
		return "", true, true
	}
	target, _, _ = strings.Cut(rest, " ")
	return strings.TrimSuffix(strings.TrimPrefix(target, "<"), ">"), true, false
}

// Links returns the targets of inline Markdown links and of reference-style
// link definitions, with their lines, and the lines of definitions and
// inline destinations split across lines (R17). Code spans and fenced blocks
// are not links; blockquote markers are stripped first.
func Links(text string) (targets []string, lines []int, splitRefs, splitInline []int) {
	for i, l := range Unfenced(text) {
		_, l = unquote(l)
		l = WithoutCodeSpans(l)
		if target, ok, isSplit := refDefinition(l); ok {
			if isSplit {
				splitRefs = append(splitRefs, i+1)
			} else {
				targets = append(targets, target)
				lines = append(lines, i+1)
			}
			continue
		}
		for {
			j := strings.Index(l, "](")
			if j < 0 {
				break
			}
			rest := l[j+2:]
			end := strings.IndexByte(rest, ')')
			if end < 0 {
				splitInline = append(splitInline, i+1)
				break
			}
			targets = append(targets, rest[:end])
			lines = append(lines, i+1)
			l = rest[end+1:]
		}
	}
	return targets, lines, splitRefs, splitInline
}

// Anchors returns the fragment ids GitHub gives the headings of a Markdown
// text: lowercased, punctuation other than "-" and "_" dropped, spaces
// turned into "-", and "-1", "-2" … appended to repeats.
func Anchors(text string) map[string]bool {
	out := map[string]bool{}
	seen := map[string]int{}
	for _, l := range Unfenced(text) {
		t := strings.TrimLeft(l, "#")
		if t == l || len(l)-len(t) > 6 || (t != "" && t[0] != ' ') {
			continue
		}
		var b strings.Builder
		for _, c := range strings.ToLower(strings.TrimSpace(t)) {
			switch {
			case c == ' ':
				b.WriteByte('-')
			case c == '-' || c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c):
				b.WriteRune(c)
			}
		}
		id := b.String()
		if n := seen[id]; n > 0 {
			out[fmt.Sprintf("%s-%d", id, n)] = true
		} else {
			out[id] = true
		}
		seen[id]++
	}
	return out
}

// Entry is one top-level list entry of a Markdown text: the 1-based line it
// opens on and its text, the opening line and its continuation lines.
type Entry struct {
	Line int
	Text string
}

// ListEntries returns the top-level list entries of a Markdown text: a line
// opening with "- " at column 0 (or "<digits>. " when numbered) and every
// indented line after it; blank lines followed by an indented line continue
// the entry, any other line ends it.
func ListEntries(text string, numbered bool) []Entry {
	lines := strings.Split(text, "\n")
	var out []Entry
	for i := 0; i < len(lines); i++ {
		if !opensEntry(lines[i], numbered) {
			continue
		}
		end := i + 1
		for j := i + 1; j < len(lines); j++ {
			l := lines[j]
			if strings.TrimSpace(l) == "" {
				continue
			}
			if l[0] != ' ' && l[0] != '\t' {
				break
			}
			end = j + 1
		}
		out = append(out, Entry{Line: i + 1, Text: strings.Join(lines[i:end], "\n")})
		i = end - 1
	}
	return out
}

func opensEntry(l string, numbered bool) bool {
	if strings.HasPrefix(l, "- ") {
		return true
	}
	if !numbered {
		return false
	}
	d := 0
	for d < len(l) && l[d] >= '0' && l[d] <= '9' {
		d++
	}
	return d > 0 && strings.HasPrefix(l[d:], ". ")
}
