package main

// check.go runs every rule but the Go-specific ones (check_go.go) and the
// preview (internal/preview): R1-R19 of README.md.

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Shiftuia/doccheck/v2/internal/config"
	"github.com/Shiftuia/doccheck/v2/internal/dupes"
	"github.com/Shiftuia/doccheck/v2/internal/glob"
	"github.com/Shiftuia/doccheck/v2/internal/gocheck"
	"github.com/Shiftuia/doccheck/v2/internal/ids"
	"github.com/Shiftuia/doccheck/v2/internal/markdown"
	"github.com/Shiftuia/doccheck/v2/internal/repo"
	"github.com/Shiftuia/doccheck/v2/internal/report"
	ospec "github.com/Shiftuia/doccheck/v2/internal/spec"
)

const decisionsDoc = "openspec/decisions.md"

// Check runs every rule against r, configured by cfg, and returns every
// finding. configPath is the config file itself (relative to r.Root): the
// tool's own configuration, never a document to scan for citations.
func Check(r *repo.Repo, cfg *config.Config, configPath string) []report.Finding {
	var out []report.Finding
	out = append(out, checkRequired(r, cfg)...)

	allowed := allowedMarkdownSet(r, cfg)
	out = append(out, checkAllowlist(r, cfg, allowed)...)
	out = append(out, checkRetired(r, cfg)...)
	out = append(out, checkOpenSpecConfig(r)...)
	out = append(out, checkNoArchive(r)...)
	out = append(out, checkBudgets(r, cfg)...)
	out = append(out, checkSpecs(r, cfg)...)
	out = append(out, checkStatus(r, cfg)...)
	out = append(out, checkFences(r, allowed)...)
	out = append(out, checkReferences(r, cfg, allowed)...)

	defs, dupFindings := gatherDefinitions(r, cfg)
	out = append(out, dupFindings...)
	srcs := sourceSet(r, cfg, configPath)
	if len(srcs) > 0 {
		out = append(out, checkSourcePaths(r, cfg, srcs)...)
	}
	if len(cfg.IDs.RequirementPrefixes) > 0 {
		out = append(out, checkCitations(r, cfg, defs, allowed, srcs, configPath)...)
	}

	if cfg.GoComments.Enabled {
		out = append(out, checkGoComments(r, cfg)...)
		if cfg.GoComments.InvariantPrefix != "" {
			out = append(out, checkInvariantCoverage(r, cfg, defs)...)
		}
		if cfg.GoComments.TestNames {
			out = append(out, checkTestNames(r, cfg)...)
		}
	}
	return out
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j-1] > out[j]; j-- {
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

func countLines(s string) int {
	n := strings.Count(s, "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

func underRetired(p string, retired []string) bool {
	for _, rp := range retired {
		if p == rp || strings.HasPrefix(p, rp+"/") {
			return true
		}
	}
	return false
}

// retiredLocations returns every retired path at the root and under every
// module path (R3, R4, stale).
func retiredLocations(cfg *config.Config) []string {
	var out []string
	for _, base := range cfg.Retired {
		out = append(out, base)
		for _, m := range cfg.Modules {
			out = append(out, m.Path+"/"+base)
		}
	}
	return out
}

// R1, R2: required documents and CLAUDE.md's content.
func checkRequired(r *repo.Repo, cfg *config.Config) []report.Finding {
	var out []report.Finding
	required := []string{"AGENTS.md", "CLAUDE.md", "README.md", "docs/status.md", "openspec/config.yaml", decisionsDoc}
	for _, m := range cfg.Modules {
		required = append(required, m.Path+"/AGENTS.md", m.Path+"/CLAUDE.md", m.Path+"/docs/status.md")
	}
	for _, f := range required {
		if !r.Tracked(f) {
			out = append(out, report.Finding{Severity: "error", Rule: "R1", Loc: f, Message: "required document is missing"})
		}
	}
	for _, f := range r.Files {
		if path.Base(f) == "CLAUDE.md" {
			if strings.TrimSuffix(r.MustRead(f), "\n") != "@AGENTS.md" {
				out = append(out, report.Finding{Severity: "error", Rule: "R2", Loc: f, Message: "must contain exactly @AGENTS.md"})
			}
		}
	}
	return out
}

// allowedMarkdownSet is every tracked Markdown file the layout allows: the
// fixed root and module documents, every CLAUDE.md beside an allowed
// AGENTS.md, valid capability specs, change documents and valid delta
// specs, and markdown_allow.
func allowedMarkdownSet(r *repo.Repo, cfg *config.Config) map[string]bool {
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()
	out := map[string]bool{}
	mark := func(f string) {
		if r.Tracked(f) {
			out[f] = true
		}
	}
	mark("AGENTS.md")
	mark("README.md")
	mark("docs/status.md")
	mark(decisionsDoc)
	for _, m := range cfg.Modules {
		mark(m.Path + "/AGENTS.md")
		mark(m.Path + "/docs/status.md")
	}
	for _, f := range r.Files {
		if !strings.HasSuffix(f, ".md") || out[f] {
			continue
		}
		if _, _, isSpec, valid := ospec.CapabilitySpec(f, hasModules, validDirs); isSpec {
			if valid {
				out[f] = true
			}
			continue
		}
		if _, isDoc := ospec.ChangeDocument(f); isDoc {
			out[f] = true
			continue
		}
		if _, _, _, isDeltaSpec, valid := ospec.ChangeDeltaSpec(f, hasModules, validDirs); isDeltaSpec {
			if valid {
				out[f] = true
			}
			continue
		}
		if glob.MatchAny(cfg.MarkdownAllow, f) {
			out[f] = true
		}
	}
	for _, f := range r.Files {
		if !strings.HasSuffix(f, "CLAUDE.md") {
			continue
		}
		agents := strings.TrimSuffix(f, "CLAUDE.md") + "AGENTS.md"
		if out[agents] {
			out[f] = true
		}
	}
	return out
}

// R3: Markdown outside the allowed tree, R4 and R9's territory excepted.
func checkAllowlist(r *repo.Repo, cfg *config.Config, allowed map[string]bool) []report.Finding {
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()
	retired := retiredLocations(cfg)
	var out []report.Finding
	for _, f := range r.Files {
		if !strings.HasSuffix(f, ".md") || allowed[f] || underRetired(f, retired) {
			continue
		}
		if _, _, isSpec, _ := ospec.CapabilitySpec(f, hasModules, validDirs); isSpec {
			continue
		}
		if _, _, _, isDeltaSpec, _ := ospec.ChangeDeltaSpec(f, hasModules, validDirs); isDeltaSpec {
			continue
		}
		out = append(out, report.Finding{Severity: "error", Rule: "R3", Loc: f,
			Message: "Markdown outside the allowed tree (AGENTS.md lists it); fold it into an allowed document or delete it"})
	}
	return out
}

// R4: retired paths, at the root and under every module.
func checkRetired(r *repo.Repo, cfg *config.Config) []report.Finding {
	var out []report.Finding
	for _, p := range retiredLocations(cfg) {
		if retiredPresent(r, p) {
			out = append(out, report.Finding{Severity: "error", Rule: "R4", Loc: p,
				Message: "retired; behaviour lives in openspec/specs/<capability>/spec.md and decisions in " + decisionsDoc})
		}
	}
	return out
}

func retiredPresent(r *repo.Repo, p string) bool {
	if r.Tracked(p) {
		return true
	}
	for _, f := range r.Files {
		if strings.HasPrefix(f, p+"/") {
			return true
		}
	}
	return repo.LstatExists(r.Root, p)
}

// R5: openspec/config.yaml has content other than comments.
func checkOpenSpecConfig(r *repo.Repo) []report.Finding {
	const f = "openspec/config.yaml"
	if !r.Tracked(f) || hasYAMLContent(r.MustRead(f)) {
		return nil
	}
	return []report.Finding{{Severity: "error", Rule: "R5", Loc: f, Message: "must not be empty"}}
}

func hasYAMLContent(s string) bool {
	for _, l := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(l); t != "" && !strings.HasPrefix(t, "#") {
			return true
		}
	}
	return false
}

// R6: no openspec/changes/archive, tracked or on disk.
func checkNoArchive(r *repo.Repo) []report.Finding {
	const archive = "openspec/changes/archive"
	found := r.Tracked(archive) || r.Dir(archive) || repo.LstatExists(r.Root, archive)
	if !found {
		return nil
	}
	return []report.Finding{{Severity: "error", Rule: "R6", Loc: archive,
		Message: "forbidden; delete an archived change folder in the merge that archives it (git keeps history)"}}
}

// R7: byte and line budgets per doc kind, per module and per budgets.paths
// glob, and character budgets per top-level entry of status and decisions.
func checkBudgets(r *repo.Repo, cfg *config.Config) []report.Finding {
	var out []report.Finding
	check := func(f string, bytesBudget, linesBudget int, bytesSeverity string) {
		if !r.Tracked(f) {
			return
		}
		text := r.MustRead(f)
		if bytesBudget > 0 {
			if n := len(text); n > bytesBudget {
				out = append(out, report.Finding{Severity: bytesSeverity, Rule: "R7", Loc: f,
					Message: fmt.Sprintf("%d bytes, budget %d", n, bytesBudget)})
			}
		}
		if linesBudget > 0 {
			if n := countLines(text); n > linesBudget {
				out = append(out, report.Finding{Severity: "error", Rule: "R7", Loc: f,
					Message: fmt.Sprintf("%d lines, budget %d", n, linesBudget)})
			}
		}
	}
	entries := func(f string, budget int, numbered bool) {
		if budget == 0 || !r.Tracked(f) {
			return
		}
		for _, e := range markdown.ListEntries(r.MustRead(f), numbered) {
			if n := utf8.RuneCountInString(e.Text); n > budget {
				what := "entry"
				if t := boldTitle(e.Text); t != "" {
					what += fmt.Sprintf(" %q", t)
				}
				out = append(out, report.Finding{Severity: "error", Rule: "R7", Loc: f + ":" + strconv.Itoa(e.Line),
					Message: fmt.Sprintf("%s is %d characters, budget %d", what, n, budget)})
			}
		}
	}
	b := cfg.Budgets
	check("AGENTS.md", b.AgentsBytes, b.AgentsLines, "error")
	check("README.md", b.ReadmeBytes, b.ReadmeLines, "error")
	check("docs/status.md", b.StatusBytes, b.StatusLines, b.StatusBytesSeverity)
	entries("docs/status.md", b.StatusEntryChars, true)
	check(decisionsDoc, b.DecisionsBytes, 0, b.DecisionsBytesSeverity)
	entries(decisionsDoc, b.DecisionsEntryChars, false)
	for _, m := range cfg.Modules {
		agentsBytes, agentsLines := cfg.AgentsBudget(m)
		check(m.Path+"/AGENTS.md", agentsBytes, agentsLines, "error")
		statusBytes, statusLines := cfg.StatusBudget(m)
		check(m.Path+"/docs/status.md", statusBytes, statusLines, b.StatusBytesSeverity)
		entries(m.Path+"/docs/status.md", b.StatusEntryChars, true)
	}
	for _, pb := range b.Paths {
		for _, f := range r.Files {
			if glob.Match(pb.Glob, f) {
				check(f, pb.Bytes, pb.Lines, "error")
			}
		}
	}
	return out
}

// boldTitle returns the first **bold** text of an entry's first line, without
// its closing punctuation, or "".
func boldTitle(entry string) string {
	first, _, _ := strings.Cut(entry, "\n")
	_, rest, ok := strings.Cut(first, "**")
	if !ok {
		return ""
	}
	title, _, ok := strings.Cut(rest, "**")
	if !ok {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(title), ".:")
}

// R8, R9, R10, R11, R12, R15: the OpenSpec layout and the capability specs'
// shape, TBD, length and budgets, and preserved ids.
func checkSpecs(r *repo.Repo, cfg *config.Config) []report.Finding {
	layout, specs := checkSpecLayout(r, cfg)
	out := append([]report.Finding(nil), layout...)

	moduleBudget := map[string]int{}
	for _, m := range cfg.Modules {
		moduleBudget[m.SpecDir] = m.Budgets.SpecBytes
	}
	var obsolete []string
	if r.Tracked(decisionsDoc) {
		obsolete = ids.ObsoleteIDs(r.MustRead(decisionsDoc), cfg.IDs.ObsoleteMarker, cfg.PreservedIDs.Prefixes, cfg.IDs.LetterSuffix)
	}
	out = append(out, ospec.CheckSet(specs,
		ospec.SpecBudgets{Total: cfg.Budgets.SpecsTotalBytes, TotalSeverity: cfg.Budgets.SpecsTotalSeverity,
			PerDir: moduleBudget, RequirementChars: cfg.Budgets.RequirementChars},
		ospec.Preserved{Prefixes: cfg.PreservedIDs.Prefixes, LetterSuffix: cfg.IDs.LetterSuffix,
			Baseline: cfg.PreservedIDs.Baseline, Exclude: cfg.PreservedIDs.Exclude, Obsolete: obsolete})...)
	out = append(out, checkDuplicates(specs, cfg)...)
	return out
}

// R25: near-duplicate requirements across every capability spec (shared and
// every module), in the work tree only.
func checkDuplicates(specs []ospec.Capability, cfg *config.Config) []report.Finding {
	type reqInfo struct {
		Path string
		Line int
		Name string
	}
	var infos []reqInfo
	var reqs []dupes.Requirement
	for _, s := range specs {
		lines := markdown.Unfenced(s.Text)
		for _, b := range ospec.RequirementBlocks(lines) {
			text := strings.Join(lines[b.StartLine-1:b.EndLine], "\n")
			infos = append(infos, reqInfo{Path: s.Path, Line: b.StartLine, Name: b.Name})
			reqs = append(reqs, dupes.Requirement{Words: dupes.Words(text)})
		}
	}

	ignore := map[[2]string]bool{}
	for _, p := range cfg.Duplicates.Ignore {
		ignore[[2]string{p[0], p[1]}] = true
		ignore[[2]string{p[1], p[0]}] = true
	}

	var out []report.Finding
	for _, pair := range dupes.Find(reqs, cfg.Duplicates.MinWords, cfg.Duplicates.Threshold) {
		a, b := infos[pair.A], infos[pair.B]
		if b.Path < a.Path || (b.Path == a.Path && b.Line < a.Line) {
			a, b = b, a
		}
		if ignore[[2]string{a.Path + ":" + a.Name, b.Path + ":" + b.Name}] {
			continue
		}
		out = append(out, report.Finding{Severity: "warning", Rule: "R25", Loc: a.Path + ":" + strconv.Itoa(a.Line),
			Message: fmt.Sprintf("~ %s:%d (%.2f) near-duplicate requirements; merge them or list the pair in duplicates.ignore",
				b.Path, b.Line, pair.Score)})
	}
	return out
}

func checkSpecLayout(r *repo.Repo, cfg *config.Config) ([]report.Finding, []ospec.Capability) {
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()
	var out []report.Finding
	var specs []ospec.Capability
	for _, f := range r.Files {
		specDir, _, isSpec, valid := ospec.CapabilitySpec(f, hasModules, validDirs)
		if !isSpec {
			continue
		}
		if !valid {
			out = append(out, report.Finding{Severity: "error", Rule: "R9", Loc: f,
				Message: "misplaced; capability specs live at openspec/specs/<capability>/spec.md"})
			continue
		}
		specs = append(specs, ospec.Capability{Path: f, SpecDir: specDir, Text: r.MustRead(f)})
	}
	if len(specs) == 0 {
		out = append(out, report.Finding{Severity: "error", Rule: "R9", Loc: "openspec/specs",
			Message: "no capability spec found; expected openspec/specs/<capability>/spec.md"})
	}
	for _, f := range r.Files {
		_, _, _, isDeltaSpec, valid := ospec.ChangeDeltaSpec(f, hasModules, validDirs)
		if isDeltaSpec && !valid {
			out = append(out, report.Finding{Severity: "error", Rule: "R9", Loc: f,
				Message: "misplaced; a change's delta specs live at openspec/changes/<id>/specs/<capability>/spec.md"})
		}
	}
	return out, specs
}

// R13, R14: status sections and no change-folder mentions, root and modules.
func checkStatus(r *repo.Repo, cfg *config.Config) []report.Finding {
	var out []report.Finding
	check := func(f string) {
		if !r.Tracked(f) {
			return
		}
		text := r.MustRead(f)
		var got []string
		for i, l := range markdown.Unfenced(text) {
			switch {
			case strings.HasPrefix(l, "## "):
				name := strings.TrimSpace(l[3:])
				if name == "Next" || name == "Known defects" {
					out = append(out, report.Finding{Severity: "error", Rule: "R13", Loc: f,
						Message: fmt.Sprintf("section %q; work items belong in the tracker, keep only State and Not verified", name)})
					continue
				}
				got = append(got, name)
			case strings.HasPrefix(l, "### "):
				out = append(out, report.Finding{Severity: "error", Rule: "R13", Loc: f,
					Message: fmt.Sprintf("subsection %q; keep only the sections State, Not verified", strings.TrimSpace(l[4:]))})
			}
			if strings.Contains(l, "openspec/changes/") {
				out = append(out, report.Finding{Severity: "error", Rule: "R14", Loc: f + ":" + strconv.Itoa(i+1),
					Message: "names a change folder; name the result (a requirement or a behaviour) instead"})
			}
		}
		want := []string{"State", "Not verified"}
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			out = append(out, report.Finding{Severity: "error", Rule: "R13", Loc: f,
				Message: fmt.Sprintf("sections %q, want exactly %q", got, want)})
		}
	}
	check("docs/status.md")
	for _, m := range cfg.Modules {
		check(m.Path + "/docs/status.md")
	}
	return out
}

// R18: every code fence closes.
func checkFences(r *repo.Repo, allowed map[string]bool) []report.Finding {
	var out []report.Finding
	for f := range allowed {
		if _, open := markdown.FenceScan(r.MustRead(f)); open > 0 {
			out = append(out, report.Finding{Severity: "error", Rule: "R18", Loc: f + ":" + strconv.Itoa(open),
				Message: "fenced block never closes"})
		}
	}
	return out
}

var checkedExtensions = map[string]bool{
	".go": true, ".md": true, ".json": true, ".sql": true, ".py": true, ".sh": true,
	".toml": true, ".yml": true, ".yaml": true, ".mod": true,
}

var extensionlessFiles = map[string]bool{
	"Makefile": true, "Dockerfile": true, "LICENSE": true, "CODEOWNERS": true, "Containerfile": true,
}

// repoPath reports whether a code span names a path in this repository and
// returns it normalized (faro's repoPath).
func repoPath(r *repo.Repo, s string) (string, bool) {
	if s == "" || strings.ContainsAny(s, " \t<>*{}$~|=\"'()[],;?#@") || strings.Contains(s, "://") {
		return "", false
	}
	s = strings.TrimPrefix(s, "./")
	if i := strings.LastIndexByte(s, ':'); i > 0 {
		if digitsOnly(s[i+1:]) {
			s = s[:i]
		} else {
			return "", false
		}
	}
	first, _, hasSlash := strings.Cut(s, "/")
	s = strings.TrimSuffix(s, "/...")
	s = strings.TrimSuffix(s, "/")
	base := path.Base(s)
	if hasSlash && r.Top(first) {
		return s, true
	}
	if hasSlash && first != "" && first != ".." && (checkedExtensions[path.Ext(s)] || extensionlessFiles[base] || r.Basename(base)) {
		return s, true
	}
	if !hasSlash && (strings.HasSuffix(s, ".md") || extensionlessFiles[s]) {
		return s, true
	}
	return "", false
}

func digitsOnly(s string) bool {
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

// stale reports whether a missing target of a warn_retired_in document is a
// retired path: a warning for that document's author, not a failure.
func stale(f, target string, cfg *config.Config) bool {
	if !glob.MatchAny(cfg.References.WarnRetiredIn, f) {
		return false
	}
	retired := retiredLocations(cfg)
	return underRetired(target, retired) || underRetired(path.Clean(path.Join(path.Dir(f), target)), retired)
}

// R16, R17: backticked repo paths and link targets.
func checkReferences(r *repo.Repo, cfg *config.Config, allowed map[string]bool) []report.Finding {
	var out []report.Finding
	for f := range allowed {
		text := r.MustRead(f)
		spans, lines := markdown.CodeSpans(text)
		for i, s := range spans {
			p, ok := repoPath(r, s)
			switch {
			case !ok || r.Resolves(p, f) || glob.MatchAny(cfg.References.Ignore, p):
			case stale(f, p, cfg):
				out = append(out, report.Finding{Severity: "warning", Rule: "R16", Loc: f + ":" + strconv.Itoa(lines[i]),
					Message: fmt.Sprintf("`%s` is retired; the owner of this document drops the pointer", s)})
			default:
				out = append(out, report.Finding{Severity: "error", Rule: "R16", Loc: f + ":" + strconv.Itoa(lines[i]),
					Message: fmt.Sprintf("`%s` does not exist in the repository", s)})
			}
		}
		targets, tl, splitRefs, splitInline := markdown.Links(text)
		for _, l := range splitRefs {
			out = append(out, report.Finding{Severity: "error", Rule: "R17", Loc: f + ":" + strconv.Itoa(l),
				Message: "reference definition has no target on its line; keep \"[label]: target\" on one line"})
		}
		for _, l := range splitInline {
			out = append(out, report.Finding{Severity: "error", Rule: "R17", Loc: f + ":" + strconv.Itoa(l),
				Message: "inline link destination does not close on the line of its \"](\"; keep \"](target)\" on one line"})
		}
		for i, t := range targets {
			if t == "" || strings.Contains(t, "://") || strings.HasPrefix(t, "mailto:") {
				continue
			}
			file, frag, _ := strings.Cut(t, "#")
			p := f
			if file != "" {
				p = path.Clean(path.Join(path.Dir(f), file))
				if glob.MatchAny(cfg.References.Ignore, p) {
					continue
				}
				if !r.Exists(p) {
					if stale(f, file, cfg) {
						out = append(out, report.Finding{Severity: "warning", Rule: "R17", Loc: f + ":" + strconv.Itoa(tl[i]),
							Message: fmt.Sprintf("link target %s is retired; the owner of this document drops the pointer", file)})
					} else {
						out = append(out, report.Finding{Severity: "error", Rule: "R17", Loc: f + ":" + strconv.Itoa(tl[i]),
							Message: fmt.Sprintf("link target %s does not exist", file)})
					}
					continue
				}
			}
			if frag != "" && strings.HasSuffix(p, ".md") && r.Tracked(p) && !markdown.Anchors(r.MustRead(p))[frag] {
				out = append(out, report.Finding{Severity: "error", Rule: "R17", Loc: f + ":" + strconv.Itoa(tl[i]),
					Message: fmt.Sprintf("link fragment #%s has no matching heading in %s", frag, p)})
			}
		}
	}
	return out
}

// gatherDefinitions collects the ids the specs and change documents define
// (R19): requirement and scenario headings of capability specs (once across
// the specs, unless ids.unique_scenarios is false for scenario ids) and of
// change deltas (without the once-only check), plus the decision log's ADR
// mentions and obsolete ids.
func gatherDefinitions(r *repo.Repo, cfg *config.Config) (map[string]bool, []report.Finding) {
	defs := map[string]bool{}
	where := map[string]string{}
	var out []report.Finding
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()

	mark := func(f string, line int, id string, checkDup bool) {
		if checkDup {
			at := f + ":" + strconv.Itoa(line)
			if prev, dup := where[id]; dup && prev != at {
				out = append(out, report.Finding{Severity: "error", Rule: "R19", Loc: at,
					Message: fmt.Sprintf("%s is defined twice (also %s)", id, prev)})
			}
			where[id] = at
		}
		defs[id] = true
	}

	for _, f := range r.Files {
		_, _, isCapSpec, validCapSpec := ospec.CapabilitySpec(f, hasModules, validDirs)
		_, isDoc := ospec.ChangeDocument(f)
		_, _, _, isDeltaSpec, validDelta := ospec.ChangeDeltaSpec(f, hasModules, validDirs)
		isCapability := isCapSpec && validCapSpec
		isChangeMarkdown := isDoc || (isDeltaSpec && validDelta)
		if !isCapability && !isChangeMarkdown {
			continue
		}
		text := r.MustRead(f)
		for i, l := range markdown.Unfenced(text) {
			switch ospec.ClassifyLine(l) {
			case ospec.RequirementHeading:
				for _, c := range ids.CitationsOf(l, cfg.IDs.RequirementPrefixes, cfg.IDs.LetterSuffix, cfg.IDs.SiblingQualifiers) {
					mark(f, i+1, c.ID, isCapability)
				}
			case ospec.ScenarioHeading, ospec.ScenarioAndBullet:
				for _, c := range ids.CitationsOf(l, cfg.IDs.ScenarioPrefixes, cfg.IDs.LetterSuffix, cfg.IDs.SiblingQualifiers) {
					mark(f, i+1, c.ID, isCapability && cfg.IDs.UniqueScenarios)
				}
			case ospec.NotHeading:
			}
		}
	}

	if r.Tracked(decisionsDoc) {
		text := r.MustRead(decisionsDoc)
		for _, c := range ids.ADRCitations(text, cfg.IDs.SiblingQualifiers) {
			defs[c.ID] = true
		}
		for _, id := range ids.ObsoleteIDs(text, cfg.IDs.ObsoleteMarker, cfg.IDs.RequirementPrefixes, cfg.IDs.LetterSuffix) {
			defs[id] = true
		}
	}
	return defs, out
}

// citingTexts returns, for every file eligible to cite ids, the text to
// scan: Go comments for .go files, the whole file for the other extensions
// docs/config.md lists (allowed Markdown only).
func citingTexts(r *repo.Repo, cfg *config.Config, allowed, srcs map[string]bool, configPath string) map[string]string {
	out := map[string]string{}
	for _, f := range r.Files {
		if f == configPath || glob.MatchAny(cfg.IDs.Skip, f) {
			continue
		}
		switch {
		case srcs[f]:
			out[f] = r.MustRead(f)
		case strings.HasSuffix(f, ".go"):
			var b strings.Builder
			for _, c := range gocheck.Comments(f, r.MustRead(f)) {
				b.WriteString(c.Text)
				b.WriteByte('\n')
			}
			out[f] = b.String()
		case isCitableText(f):
			if strings.HasSuffix(f, ".md") && !allowed[f] {
				continue
			}
			out[f] = r.MustRead(f)
		}
	}
	return out
}

func isCitableText(f string) bool {
	switch path.Ext(f) {
	case ".md", ".json", ".sql", ".py", ".sh", ".yml", ".yaml", ".toml":
		return true
	}
	return path.Base(f) == "Makefile"
}

// R19: every cited id is defined, defined once, and no retired prefix is
// cited in Markdown.
func checkCitations(r *repo.Repo, cfg *config.Config, defs map[string]bool, allowed map[string]bool, srcs map[string]bool, configPath string) []report.Finding {
	var out []report.Finding
	texts := citingTexts(r, cfg, allowed, srcs, configPath)
	for _, f := range r.Files {
		text, ok := texts[f]
		if !ok {
			continue
		}
		if srcs[f] {
			out = append(out, sourceCitations(f, text, cfg, defs)...)
			continue
		}
		prefixes := cfg.IDs.RequirementPrefixes
		if strings.HasSuffix(f, ".md") || strings.HasSuffix(f, ".go") {
			prefixes = append(append([]string(nil), prefixes...), cfg.IDs.ScenarioPrefixes...)
		}
		missing := map[string]bool{}
		for _, c := range undefinedCitations(text, prefixes, cfg, defs) {
			missing[c.ID] = true
		}
		if strings.HasSuffix(f, ".md") {
			for _, p := range cfg.IDs.RetiredPrefixes {
				for _, c := range ids.Citations(text, p, cfg.IDs.LetterSuffix) {
					out = append(out, report.Finding{Severity: "error", Rule: "R19", Loc: f,
						Message: fmt.Sprintf("cites retired id %s; state the rule or name its entry in %s", c.ID, decisionsDoc)})
				}
			}
		}
		for _, id := range sortedKeys(missing) {
			out = append(out, report.Finding{Severity: "error", Rule: "R19", Loc: f,
				Message: fmt.Sprintf("cites %s, which is not defined", id)})
		}
	}
	return out
}
