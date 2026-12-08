package main

// check_sources.go runs the rules over [sources]: R24 (no retired path) and
// R19's line-level citation scan. The source set is computed once per run.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Shiftuia/doccheck/v2/internal/config"
	"github.com/Shiftuia/doccheck/v2/internal/glob"
	"github.com/Shiftuia/doccheck/v2/internal/ids"
	"github.com/Shiftuia/doccheck/v2/internal/repo"
	"github.com/Shiftuia/doccheck/v2/internal/report"
	"github.com/Shiftuia/doccheck/v2/internal/sources"
)

// sourceSet is every tracked file matching sources.globs, minus sources.skip,
// the config file itself, every Markdown file (R16, R17 and R19's Markdown
// scan own those) and, while the Go rules are on, every .go file (R21 and
// R19's Go-comment scan own Go).
func sourceSet(r *repo.Repo, cfg *config.Config, configPath string) map[string]bool {
	out := map[string]bool{}
	if len(cfg.Sources.Globs) == 0 {
		return out
	}
	for _, f := range r.Files {
		if f == configPath || strings.HasSuffix(f, ".md") || (cfg.GoComments.Enabled && strings.HasSuffix(f, ".go")) {
			continue
		}
		if glob.MatchAny(cfg.Sources.Globs, f) && !glob.MatchAny(cfg.Sources.Skip, f) {
			out[f] = true
		}
	}
	return out
}

// R24: no source names a retired path as a path token.
func checkSourcePaths(r *repo.Repo, cfg *config.Config, srcs map[string]bool) []report.Finding {
	retired := retiredLocations(cfg)
	var out []report.Finding
	for _, f := range r.Files {
		if !srcs[f] {
			continue
		}
		for _, h := range sources.Hits(r.MustRead(f), retired) {
			out = append(out, report.Finding{Severity: "error", Rule: "R24", Loc: f + ":" + strconv.Itoa(h.Line),
				Message: fmt.Sprintf("names retired path %s; cite the spec requirement or decision it stood for, not the deleted document", h.Path)})
		}
	}
	return out
}

// sourceCitations is R19 over one source's whole text: requirement prefixes,
// ADR citations and retired prefixes, each reported once per id and line.
func sourceCitations(f, text string, cfg *config.Config, defs map[string]bool) []report.Finding {
	type key struct {
		retired bool
		id      string
		line    int
	}
	seen := map[key]bool{}
	var keys []key
	add := func(retired bool, c ids.Citation) {
		k := key{retired, c.ID, ids.Line(text, c.At)}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for _, c := range undefinedCitations(text, cfg.IDs.RequirementPrefixes, cfg, defs) {
		add(false, c)
	}
	for _, p := range cfg.IDs.RetiredPrefixes {
		for _, c := range ids.Citations(text, p, cfg.IDs.LetterSuffix) {
			add(true, c)
		}
	}
	sort.SliceStable(keys, func(a, b int) bool { return keys[a].line < keys[b].line })
	var out []report.Finding
	for _, k := range keys {
		msg := fmt.Sprintf("cites %s, which is not defined", k.id)
		if k.retired {
			msg = fmt.Sprintf("cites retired id %s; state the rule or name its entry in %s", k.id, decisionsDoc)
		}
		out = append(out, report.Finding{Severity: "error", Rule: "R19", Loc: f + ":" + strconv.Itoa(k.line), Message: msg})
	}
	return out
}

// undefinedCitations returns the citations in text of a prefix, and of ADR
// numbers per ids.adr, that the specs and decision log do not define. Every
// citing file goes through it, so Markdown, Go comments, whole-text files and
// sources cannot disagree. Sibling-qualified citations are never returned.
func undefinedCitations(text string, prefixes []string, cfg *config.Config, defs map[string]bool) []ids.Citation {
	var out []ids.Citation
	for _, c := range ids.CitationsOf(text, prefixes, cfg.IDs.LetterSuffix, cfg.IDs.SiblingQualifiers) {
		if !defs[c.ID] {
			out = append(out, c)
		}
	}
	if cfg.IDs.ADR == "decisions" || cfg.IDs.ADR == "retired" {
		for _, c := range ids.ADRCitations(text, cfg.IDs.SiblingQualifiers) {
			if cfg.IDs.ADR == "retired" || !defs[c.ID] {
				out = append(out, c)
			}
		}
	}
	return out
}
