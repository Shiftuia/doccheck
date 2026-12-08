// Package ids scans text for citations of stable ids (requirement prefixes,
// scenario prefixes, retired prefixes) and "ADR NNNN" mentions, and collects
// the obsolete ids a decision log lists after its marker.
package ids

import (
	"strings"

	"github.com/Shiftuia/doccheck/v2/internal/markdown"
)

// Citation is one id found in text, with its byte offset.
type Citation struct {
	ID string
	At int
}

func IsAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// Citations returns every id with the given prefix in text: the prefix must
// not follow a letter, digit or underscore and must be followed by at least
// one digit. When letterSuffix, lowercase letters right after the digits
// belong to the id (G-1a is its own id) and the id must end at a
// non-identifier boundary; otherwise the id ends at the last digit (S-8d
// cites S-8), whatever follows.
func Citations(text, prefix string, letterSuffix bool) []Citation {
	var out []Citation
	for i := 0; ; {
		j := strings.Index(text[i:], prefix)
		if j < 0 {
			return out
		}
		at := i + j
		end := at + len(prefix)
		k := end
		for k < len(text) && isDigit(text[k]) {
			k++
		}
		if letterSuffix {
			if k > end {
				for k < len(text) && text[k] >= 'a' && text[k] <= 'z' {
					k++
				}
			}
			if k > end && (at == 0 || !IsAlnum(text[at-1]) && text[at-1] != '-') &&
				(k == len(text) || !IsAlnum(text[k])) {
				out = append(out, Citation{ID: text[at:k], At: at})
			}
		} else if k > end && (at == 0 || !IsAlnum(text[at-1])) {
			out = append(out, Citation{ID: text[at:k], At: at})
		}
		i = end
	}
}

// CitationIDs is Citations without the offsets.
func CitationIDs(text, prefix string, letterSuffix bool) []string {
	var out []string
	for _, c := range Citations(text, prefix, letterSuffix) {
		out = append(out, c.ID)
	}
	return out
}

// FilterSibling drops citations immediately preceded by one of qualifiers: a
// citation of another repository's id (ids.sibling_qualifiers), not this
// one's.
func FilterSibling(cs []Citation, text string, qualifiers []string) []Citation {
	if len(qualifiers) == 0 {
		return cs
	}
	var out []Citation
	for _, c := range cs {
		qualified := false
		for _, q := range qualifiers {
			if strings.HasSuffix(text[:c.At], q) {
				qualified = true
				break
			}
		}
		if !qualified {
			out = append(out, c)
		}
	}
	return out
}

// CitationsOf returns the citations of every prefix in text, skipping any
// qualified as a sibling's.
func CitationsOf(text string, prefixes []string, letterSuffix bool, qualifiers []string) []Citation {
	var out []Citation
	for _, p := range prefixes {
		out = append(out, FilterSibling(Citations(text, p, letterSuffix), text, qualifiers)...)
	}
	return out
}

// ADRCitations returns every "ADR NNNN" in text (ID "ADR 0042", At the offset
// of "ADR"), skipping any qualified as a sibling's.
func ADRCitations(text string, qualifiers []string) []Citation {
	var cs []Citation
	for i := 0; ; {
		j := strings.Index(text[i:], "ADR ")
		if j < 0 {
			return FilterSibling(cs, text, qualifiers)
		}
		start := i + j
		at := start + len("ADR ")
		if at+4 <= len(text) && isDigits(text[at:at+4]) && (at+4 == len(text) || !IsAlnum(text[at+4])) {
			cs = append(cs, Citation{ID: text[start : at+4], At: start})
		}
		i = at
	}
}

// Line returns the 1-based line of the byte offset at in text.
func Line(text string, at int) int { return 1 + strings.Count(text[:at], "\n") }

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// ObsoleteIDs returns the ids listed after marker on any line of text (the
// decision log), for the given requirement prefixes.
func ObsoleteIDs(text, marker string, prefixes []string, letterSuffix bool) []string {
	var out []string
	for _, l := range markdown.Unfenced(text) {
		if _, rest, ok := strings.Cut(l, marker); ok {
			for _, p := range prefixes {
				out = append(out, CitationIDs(rest, p, letterSuffix)...)
			}
		}
	}
	return out
}
