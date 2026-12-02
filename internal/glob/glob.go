// Package glob matches slash-separated repository paths against the glob
// syntax of docs/config.md: "*" matches within one path segment (as
// path.Match does), "**" as a whole segment matches zero or more segments.
// Nothing else is special; regular expressions are not supported.
package glob

import (
	"path"
	"strings"
)

// Match reports whether name matches pattern.
func Match(pattern, name string) bool {
	return match(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func match(pat, name []string) bool {
	if len(pat) == 0 {
		return len(name) == 0
	}
	if pat[0] == "**" {
		if match(pat[1:], name) {
			return true
		}
		if len(name) == 0 {
			return false
		}
		return match(pat, name[1:])
	}
	if len(name) == 0 {
		return false
	}
	if ok, err := path.Match(pat[0], name[0]); err != nil || !ok {
		return false
	}
	return match(pat[1:], name[1:])
}

// MatchAny reports whether name matches any of patterns.
func MatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if Match(p, name) {
			return true
		}
	}
	return false
}
