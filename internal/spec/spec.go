// Package spec reads the OpenSpec layout: which paths are capability specs
// or change documents (R9), and the shape a capability spec's Purpose and
// Requirements sections must have (R10), its TBD placeholders (R11) and its
// requirements' length (R12).
package spec

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Shiftuia/doccheck/v2/internal/ids"
	"github.com/Shiftuia/doccheck/v2/internal/markdown"
	"github.com/Shiftuia/doccheck/v2/internal/report"
)

// IsSlug reports whether s is a repository, capability, spec-dir or change
// id slug: a-z, 0-9 and "-", not at either end.
func IsSlug(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return s[0] != '-' && s[len(s)-1] != '-'
}

// CapabilitySpec classifies p as a path under openspec/specs/ whose
// basename is spec.md. isSpec reports whether p is such a path at all (R9
// claims every one, valid or not, so its owner never falls to R3); when
// valid, specDir ("" without modules) and capability describe it.
func CapabilitySpec(p string, hasModules bool, validSpecDirs map[string]bool) (specDir, capability string, isSpec, valid bool) {
	rest, ok := strings.CutPrefix(p, "openspec/specs/")
	if !ok || path.Base(p) != "spec.md" {
		return "", "", false, false
	}
	parts := strings.Split(rest, "/")
	if !hasModules {
		if len(parts) == 2 && IsSlug(parts[0]) {
			return "", parts[0], true, true
		}
		return "", "", true, false
	}
	if len(parts) == 3 && IsSlug(parts[1]) && validSpecDirs[parts[0]] {
		return parts[0], parts[1], true, true
	}
	return "", "", true, false
}

// changeParts splits p under openspec/changes/<id>/ (not archive) into the
// change id and the rest of the path.
func changeParts(p string) (id string, rest []string, ok bool) {
	parts := strings.Split(p, "/")
	if len(parts) < 3 || parts[0] != "openspec" || parts[1] != "changes" || parts[2] == "archive" {
		return "", nil, false
	}
	return parts[2], parts[3:], true
}

// ChangeDir reports whether p sits under an open change folder, and its id.
func ChangeDir(p string) (id string, ok bool) {
	id, _, ok = changeParts(p)
	return id, ok
}

// ChangeDocument reports whether p is a change's proposal, design or tasks
// document.
func ChangeDocument(p string) (id string, ok bool) {
	cid, rest, ok := changeParts(p)
	if !ok || len(rest) != 1 {
		return "", false
	}
	switch rest[0] {
	case "proposal.md", "design.md", "tasks.md":
		return cid, true
	}
	return "", false
}

// ChangeDeltaSpec classifies p as a change's delta spec.md, shaped the same
// way as CapabilitySpec, under openspec/changes/<id>/specs/.
func ChangeDeltaSpec(p string, hasModules bool, validSpecDirs map[string]bool) (id, specDir, capability string, isSpec, valid bool) {
	cid, rest, ok := changeParts(p)
	if !ok || len(rest) == 0 || rest[0] != "specs" || path.Base(p) != "spec.md" {
		return "", "", "", false, false
	}
	tail := rest[1:]
	if !hasModules {
		if len(tail) == 2 && IsSlug(tail[0]) {
			return cid, "", tail[0], true, true
		}
		return cid, "", "", true, false
	}
	if len(tail) == 3 && IsSlug(tail[1]) && validSpecDirs[tail[0]] {
		return cid, tail[0], tail[1], true, true
	}
	return cid, "", "", true, false
}

// HeadingKind classifies one unfenced line of a spec or delta: the places
// stable ids are defined (R19).
type HeadingKind int

const (
	NotHeading HeadingKind = iota
	RequirementHeading
	ScenarioHeading
	ScenarioAndBullet
)

// ClassifyLine classifies one unfenced line.
func ClassifyLine(l string) HeadingKind {
	switch {
	case strings.HasPrefix(l, "### Requirement:"):
		return RequirementHeading
	case strings.HasPrefix(l, "#### Scenario:"):
		return ScenarioHeading
	case isScenarioAnd(l):
		return ScenarioAndBullet
	}
	return NotHeading
}

func isScenarioAnd(l string) bool {
	t := strings.TrimLeft(l, " \t")
	return strings.HasPrefix(t, "- **AND**") || strings.HasPrefix(t, "* **AND**")
}

// containsWord reports whether s contains word as a whole ASCII identifier
// token (not adjacent to letters, digits or underscores).
func containsWord(s, word string) bool {
	for i := 0; word != ""; {
		j := strings.Index(s[i:], word)
		if j < 0 {
			return false
		}
		at := i + j
		end := at + len(word)
		if (at == 0 || !isAlnum(s[at-1])) && (end == len(s) || !isAlnum(s[end])) {
			return true
		}
		i = at + 1
	}
	return false
}

func isAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b == '_'
}

func containsWordFold(s, lowerWord string) bool {
	return containsWord(strings.ToLower(s), lowerWord)
}

// CheckTBD reports every TBD placeholder of a capability spec outside code
// fences (R11).
func CheckTBD(f, text string) []report.Finding {
	var out []report.Finding
	for i, l := range markdown.Unfenced(text) {
		if containsWordFold(l, "tbd") {
			out = append(out, report.Finding{Severity: "error", Rule: "R11", Loc: loc(f, i+1),
				Message: "placeholder TBD; state the behaviour or file it in the tracker"})
		}
	}
	return out
}

func loc(f string, line int) string {
	if line <= 0 {
		return f
	}
	return f + ":" + strconv.Itoa(line)
}

func hasText(lines []string) bool {
	for _, l := range lines {
		if strings.TrimSpace(l) != "" {
			return true
		}
	}
	return false
}

type parsedScenario struct {
	name                 string
	line                 int
	firstWhen, firstThen int
}

type parsedReq struct {
	name      string
	line      int
	hasShall  bool
	body      []string
	scenarios []parsedScenario
}

// CheckShape checks a capability spec's Purpose and Requirements sections
// (R10) and each requirement's length (R12).
func CheckShape(f, text string, requirementChars int) []report.Finding {
	var out []report.Finding
	addf := func(line int, msg string) {
		out = append(out, report.Finding{Severity: "error", Rule: "R10", Loc: loc(f, line), Message: msg})
	}

	lines := markdown.Unfenced(text)
	purposeIdx, reqIdx := -1, -1
	purposeEnd, reqEnd := len(lines), len(lines)
	for i, l := range lines {
		if !strings.HasPrefix(l, "## ") {
			continue
		}
		if purposeIdx >= 0 && purposeEnd == len(lines) {
			purposeEnd = i
		}
		if reqIdx >= 0 && reqEnd == len(lines) {
			reqEnd = i
		}
		switch strings.TrimSpace(l[3:]) {
		case "Purpose":
			if purposeIdx >= 0 {
				addf(i+1, "duplicate ## Purpose section")
			} else {
				purposeIdx = i
			}
		case "Requirements":
			if reqIdx >= 0 {
				addf(i+1, "duplicate ## Requirements section")
			} else {
				reqIdx = i
			}
		}
	}
	if purposeIdx < 0 {
		addf(0, "missing ## Purpose section")
	} else if !hasText(lines[purposeIdx+1 : purposeEnd]) {
		addf(0, "## Purpose section is empty")
	}
	if reqIdx < 0 {
		addf(0, "missing ## Requirements section")
		return out
	}
	if purposeIdx > reqIdx {
		addf(purposeIdx+1, "## Purpose must appear before ## Requirements")
	}
	out = append(out, checkRequirements(f, lines[reqIdx+1:reqEnd], reqIdx+2, requirementChars)...)
	return out
}

func checkRequirements(f string, lines []string, startLine, requirementChars int) []report.Finding {
	var out []report.Finding
	addf := func(line int, msg string) {
		out = append(out, report.Finding{Severity: "error", Rule: "R10", Loc: loc(f, line), Message: msg})
	}
	addLen := func(line int, msg string) {
		out = append(out, report.Finding{Severity: "error", Rule: "R12", Loc: loc(f, line), Message: msg})
	}

	var reqs []parsedReq
	var req *parsedReq
	var scen *parsedScenario
	flushScenario := func() {
		if scen != nil && req != nil {
			req.scenarios = append(req.scenarios, *scen)
		}
		scen = nil
	}
	flush := func() {
		flushScenario()
		if req != nil {
			reqs = append(reqs, *req)
		}
		req = nil
	}
	for i, l := range lines {
		ln := startLine + i
		switch {
		case strings.HasPrefix(l, "### "):
			flush()
			name, ok := strings.CutPrefix(l, "### Requirement:")
			if !ok {
				addf(ln, "heading \""+strings.TrimSpace(l)+"\" under ## Requirements must start with \"### Requirement:\"")
				continue
			}
			if strings.TrimSpace(name) == "" {
				addf(ln, "### Requirement: heading must have a name")
			}
			req = &parsedReq{name: strings.TrimSpace(name), line: ln}
		case strings.HasPrefix(l, "#### "):
			if req == nil {
				addf(ln, "\""+strings.TrimSpace(l)+"\" appears before any ### Requirement:")
				continue
			}
			flushScenario()
			name, ok := strings.CutPrefix(l, "#### Scenario:")
			if !ok {
				addf(ln, "heading \""+strings.TrimSpace(l)+"\" under requirement \""+req.name+"\" must start with \"#### Scenario:\"")
				continue
			}
			scen = &parsedScenario{name: strings.TrimSpace(name), line: ln}
		case scen != nil:
			if isScenarioBullet(l, "WHEN") && scen.firstWhen == 0 {
				scen.firstWhen = ln
			}
			if isScenarioBullet(l, "THEN") && scen.firstThen == 0 {
				scen.firstThen = ln
			}
		case req != nil:
			if containsWord(l, "SHALL") || containsWord(l, "MUST") {
				req.hasShall = true
			}
			req.body = append(req.body, l)
		}
	}
	flush()
	if len(reqs) == 0 {
		addf(0, "## Requirements has no ### Requirement: headings")
		return out
	}
	for _, q := range reqs {
		if !q.hasShall {
			addf(q.line, "requirement \""+q.name+"\" must include normative SHALL text")
		}
		if n := utf8.RuneCountInString(strings.TrimSpace(strings.Join(q.body, "\n"))); n > requirementChars {
			addLen(q.line, "requirement \""+q.name+"\" text is "+strconv.Itoa(n)+" characters, limit "+strconv.Itoa(requirementChars)+"; move detail into its scenarios")
		}
		if len(q.scenarios) == 0 {
			addf(q.line, "requirement \""+q.name+"\" has no #### Scenario:")
		}
		for _, s := range q.scenarios {
			switch {
			case s.firstWhen == 0:
				addf(s.line, "scenario \""+s.name+"\" has no - **WHEN** bullet")
			case s.firstThen == 0:
				addf(s.line, "scenario \""+s.name+"\" has no - **THEN** bullet")
			case s.firstWhen > s.firstThen:
				addf(s.line, "scenario \""+s.name+"\" puts **THEN** before **WHEN**")
			}
		}
	}
	return out
}

// isScenarioBullet reports whether line is a Markdown bullet carrying
// **WHEN** or **THEN** followed by non-empty clause text.
func isScenarioBullet(line, kw string) bool {
	t := strings.TrimLeft(line, " \t")
	if !strings.HasPrefix(t, "- ") && !strings.HasPrefix(t, "* ") {
		return false
	}
	rest, ok := strings.CutPrefix(strings.TrimLeft(t[2:], " \t"), "**"+kw+"**")
	return ok && strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(rest), ":")) != ""
}

// ReqBlock is one ### Requirement: heading and its block (R23, R25): the
// heading's line through the line before the next ## or ### heading, or the
// end of the file.
type ReqBlock struct {
	Name      string
	StartLine int // 1-based, the heading's own line
	EndLine   int // 1-based, inclusive
}

// RequirementBlocks splits the unfenced lines of a capability spec into its
// requirement blocks.
func RequirementBlocks(lines []string) []ReqBlock {
	var out []ReqBlock
	var cur *ReqBlock
	flush := func(endLine int) {
		if cur != nil {
			cur.EndLine = endLine
			out = append(out, *cur)
			cur = nil
		}
	}
	for i, l := range lines {
		ln := i + 1
		switch {
		case strings.HasPrefix(l, "### Requirement:"):
			flush(ln - 1)
			cur = &ReqBlock{Name: strings.TrimSpace(strings.TrimPrefix(l, "### Requirement:")), StartLine: ln}
		case cur != nil && (strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "### ")):
			flush(ln - 1)
		}
	}
	flush(len(lines))
	return out
}

// Capability is one capability spec (R8, R15): its path, the spec_dir it
// sits under ("" without modules, else a module's spec_dir or "shared")
// and its text.
type Capability struct {
	Path    string
	SpecDir string
	Text    string
}

// CheckBudgets checks the combined byte budget of every capability spec
// (R8, totalBudget, "openspec/specs", at totalSeverity) and, for every
// spec_dir named in moduleBudget, that spec_dir's own total (R8,
// "openspec/specs/<dir>", always an error). 0 means no limit, for the total
// and for a module.
func CheckBudgets(specs []Capability, totalBudget int, totalSeverity string, moduleBudget map[string]int) []report.Finding {
	var out []report.Finding
	total := 0
	perDir := map[string]int{}
	for _, s := range specs {
		total += len(s.Text)
		perDir[s.SpecDir] += len(s.Text)
	}
	if totalBudget > 0 && total > totalBudget {
		out = append(out, report.Finding{Severity: totalSeverity, Rule: "R8", Loc: "openspec/specs",
			Message: fmt.Sprintf("%d bytes across %d capabilities, budget %d; review for duplication or stale text; do not cut context to fit",
				total, len(specs), totalBudget)})
	}
	for dir, budget := range moduleBudget {
		if budget > 0 && perDir[dir] > budget {
			out = append(out, report.Finding{Severity: "error", Rule: "R8", Loc: "openspec/specs/" + dir,
				Message: fmt.Sprintf("%d bytes, budget %d", perDir[dir], budget)})
		}
	}
	return out
}

// BaselineIDs returns the ids one of prefixes defines in text: a line that
// is a bullet ("- " or "* ", optionally indented) opening with "**<id>**".
func BaselineIDs(text string, prefixes []string) []string {
	var out []string
	for _, l := range markdown.Unfenced(text) {
		t := strings.TrimLeft(l, " \t")
		var rest string
		switch {
		case strings.HasPrefix(t, "- "):
			rest = t[2:]
		case strings.HasPrefix(t, "* "):
			rest = t[2:]
		default:
			continue
		}
		body, ok := strings.CutPrefix(rest, "**")
		if !ok {
			continue
		}
		id, _, ok := strings.Cut(body, "**")
		if !ok {
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(id, p) {
				out = append(out, id)
				break
			}
		}
	}
	return out
}

// PreservedIDCounts counts, across the capability specs' requirement
// headings and the given obsolete ids, every occurrence of each id with
// one of prefixes (R15).
func PreservedIDCounts(specs []Capability, prefixes []string, letterSuffix bool, obsolete []string) map[string]int {
	counts := map[string]int{}
	for _, s := range specs {
		for _, l := range markdown.Unfenced(s.Text) {
			if ClassifyLine(l) != RequirementHeading {
				continue
			}
			for _, p := range prefixes {
				for _, id := range ids.CitationIDs(l, p, letterSuffix) {
					counts[id]++
				}
			}
		}
	}
	for _, id := range obsolete {
		counts[id]++
	}
	return counts
}

// CheckPreservedIDs checks that every one of baseline's ids, minus exclude,
// appears exactly once in counts (R15).
func CheckPreservedIDs(counts map[string]int, baseline, exclude []string) []report.Finding {
	excluded := map[string]bool{}
	for _, id := range exclude {
		excluded[id] = true
	}
	var out []report.Finding
	for _, id := range baseline {
		if excluded[id] {
			continue
		}
		if n := counts[id]; n != 1 {
			out = append(out, report.Finding{Severity: "error", Rule: "R15", Loc: "openspec/specs",
				Message: fmt.Sprintf("%s appears %d times across requirement headings and the obsolete ids, want exactly once", id, n)})
		}
	}
	return out
}

// SpecBudgets groups CheckSet's byte budgets (R8) and requirement length
// limit (R12).
type SpecBudgets struct {
	Total            int
	TotalSeverity    string
	PerDir           map[string]int
	RequirementChars int
}

// Preserved groups CheckSet's preserved-id inputs (R15): the prefixes and
// letter-suffix rule of docs/config.md, the baseline config.Load read once
// at preserved_ids.ref, the ids to exclude, and the obsolete ids of this
// call's copy of openspec/decisions.md. Prefixes is empty when
// preserved_ids is unconfigured, which turns R15 off.
type Preserved struct {
	Prefixes     []string
	LetterSuffix bool
	Baseline     []string
	Exclude      []string
	Obsolete     []string
}

// CheckSet runs every spec-set rule (R8, R10, R11, R12 and R15) over specs.
// It is the one function through which the work-tree check and the preview
// reach those rules, so the two runs can never disagree on what they check
// or on how they fail.
func CheckSet(specs []Capability, b SpecBudgets, p Preserved) []report.Finding {
	var out []report.Finding
	for _, s := range specs {
		out = append(out, CheckShape(s.Path, s.Text, b.RequirementChars)...)
		out = append(out, CheckTBD(s.Path, s.Text)...)
	}
	out = append(out, CheckBudgets(specs, b.Total, b.TotalSeverity, b.PerDir)...)
	if len(p.Prefixes) > 0 {
		counts := PreservedIDCounts(specs, p.Prefixes, p.LetterSuffix, p.Obsolete)
		out = append(out, CheckPreservedIDs(counts, p.Baseline, p.Exclude)...)
	}
	return out
}
