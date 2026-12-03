// Package sources finds retired paths named in the text of a source file
// (R24): whole-text scanning by hand, no per-language lexer.
package sources

import (
	"sort"
	"strings"
)

// Hit is one retired path named at a line (1-based).
type Hit struct {
	Line int
	Path string
}

type span struct {
	start, end int
	path       string
}

// Hits returns every occurrence in text of one of paths as a path token, in
// text order: the path itself, not preceded by a letter, digit, "_", "-" or
// ".", and not followed by a letter, digit, "_" or "-", nor by a "." that one
// of those follows. When one hit lies inside another (a module's
// "engine/docs/decisions" holds the root's "docs/decisions"), only the longer
// one is reported. A path named twice on one line is reported once.
func Hits(text string, paths []string) []Hit {
	var spans []span
	for _, p := range paths {
		if p == "" {
			continue
		}
		for i := 0; ; {
			j := strings.Index(text[i:], p)
			if j < 0 {
				break
			}
			at := i + j
			end := at + len(p)
			if tokenStart(text, at) && tokenEnd(text, end) {
				spans = append(spans, span{at, end, p})
			}
			i = at + 1
		}
	}
	sort.Slice(spans, func(a, b int) bool {
		if spans[a].start != spans[b].start {
			return spans[a].start < spans[b].start
		}
		return spans[a].end > spans[b].end
	})
	var out []Hit
	seen := map[Hit]bool{}
	covered := 0
	for _, s := range spans {
		if s.end <= covered {
			continue
		}
		covered = s.end
		h := Hit{Line: 1 + strings.Count(text[:s.start], "\n"), Path: s.path}
		if !seen[h] {
			seen[h] = true
			out = append(out, h)
		}
	}
	return out
}

func tokenStart(text string, at int) bool {
	if at == 0 {
		return true
	}
	b := text[at-1]
	return !wordByte(b) && b != '-' && b != '.'
}

func tokenEnd(text string, end int) bool {
	if end == len(text) {
		return true
	}
	b := text[end]
	if wordByte(b) || b == '-' {
		return false
	}
	if b == '.' && end+1 < len(text) {
		n := text[end+1]
		return !wordByte(n) && n != '-'
	}
	return true
}

func wordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
}
