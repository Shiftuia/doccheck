// Package report is the shared currency of every rule: one finding, and how
// a run's findings are sorted and printed.
package report

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Finding is one line of doccheck's report.
type Finding struct {
	Severity string // "error" or "warning"
	Rule     string // "R1".."R25"
	Loc      string // "path" or "path:line"
	Message  string
	Preview  string // change id this finding came from previewing, "" otherwise
}

// Line renders the finding as one report line, without a trailing newline.
func (f Finding) Line() string {
	s := f.Severity + " " + f.Rule + " " + f.Loc + ": " + f.Message
	if f.Preview != "" {
		s += " (preview " + f.Preview + ")"
	}
	return s
}

// locKey splits a location into its path and line number (0 when there is
// none), so findings sort with line numbers in numeric order.
func locKey(loc string) (string, int) {
	p, l, ok := strings.Cut(loc, ":")
	if !ok {
		return loc, 0
	}
	n, err := strconv.Atoi(l)
	if err != nil {
		return loc, 0
	}
	return p, n
}

// Sort orders findings by location, then rule, then message.
func Sort(findings []Finding) {
	sort.Slice(findings, func(i, j int) bool {
		a, b := findings[i], findings[j]
		ap, al := locKey(a.Loc)
		bp, bl := locKey(b.Loc)
		if ap != bp {
			return ap < bp
		}
		if al != bl {
			return al < bl
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Message < b.Message
	})
}

// HasError reports whether any finding is an error.
func HasError(findings []Finding) bool {
	for _, f := range findings {
		if f.Severity == "error" {
			return true
		}
	}
	return false
}

// Print writes one line per finding, sorted, then a one-line summary.
func Print(w io.Writer, findings []Finding) {
	Sort(findings)
	errs, warns := 0, 0
	for _, f := range findings {
		_, _ = fmt.Fprintln(w, f.Line())
		if f.Severity == "error" {
			errs++
		} else {
			warns++
		}
	}
	_, _ = fmt.Fprintf(w, "%d error(s), %d warning(s)\n", errs, warns)
}
