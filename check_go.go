package main

// check_go.go runs the Go-specific rules, gated by [go_comments]: R21
// (forbidden comments), R22 (invariant coverage) and R23 (named tests).

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/Shiftuia/doccheck/internal/config"
	"github.com/Shiftuia/doccheck/internal/gocheck"
	"github.com/Shiftuia/doccheck/internal/ids"
	"github.com/Shiftuia/doccheck/internal/markdown"
	"github.com/Shiftuia/doccheck/internal/repo"
	"github.com/Shiftuia/doccheck/internal/report"
	ospec "github.com/Shiftuia/doccheck/internal/spec"
)

func hasGoMod(r *repo.Repo) func(dir string) bool {
	return func(dir string) bool { return r.Tracked(dir + "/go.mod") }
}

// R21: Go comments cite no doc path or forbidden string, no forbidden id,
// and no process id outside tests when allowed there.
func checkGoComments(r *repo.Repo, cfg *config.Config) []report.Finding {
	g := cfg.GoComments
	var out []report.Finding
	for _, f := range r.Files {
		if !strings.HasSuffix(f, ".go") {
			continue
		}
		isTest := gocheck.IsTestFile(f, g.TestDirs)
		for _, c := range gocheck.Comments(f, r.MustRead(f)) {
			var bad []string
			for _, s := range g.Forbidden {
				if strings.Contains(c.Text, s) {
					bad = append(bad, s)
				}
			}
			for _, p := range g.ForbiddenIDs {
				if cids := ids.CitationIDs(c.Text, p, cfg.IDs.LetterSuffix); len(cids) > 0 {
					bad = append(bad, cids[0])
				}
			}
			if !isTest || !g.ProcessIDsInTests {
				for _, p := range g.ProcessIDs {
					if cids := ids.CitationIDs(c.Text, p, cfg.IDs.LetterSuffix); len(cids) > 0 {
						bad = append(bad, cids[0])
					}
				}
				if gocheck.HasKfixToken(c.Text) {
					bad = append(bad, "kfix")
				}
				if toks := gocheck.RoundTokens(c.Text); len(toks) > 0 {
					bad = append(bad, toks[0])
				}
			}
			if len(bad) > 0 {
				out = append(out, report.Finding{Severity: "error", Rule: "R21", Loc: f + ":" + strconv.Itoa(c.Line),
					Message: fmt.Sprintf("comment cites %s; comments explain why and point at stable ids, never at documents or process", strings.Join(bad, ", "))})
			}
		}
	}
	return out
}

// R22: every invariant defined in the specs is cited in the doc comment or
// body of a runnable test.
func checkInvariantCoverage(r *repo.Repo, cfg *config.Config, defs map[string]bool) []report.Finding {
	prefix := cfg.GoComments.InvariantPrefix
	cited := map[string]bool{}
	for _, f := range r.Files {
		if !strings.HasSuffix(f, "_test.go") {
			continue
		}
		if cfg.GoComments.InvariantGateBuild {
			if !gocheck.InModule(f, hasGoMod(r)) {
				continue
			}
			ok, err := gocheck.GateBuilds(gocheck.Dir(r.Root, f), path.Base(f))
			if err != nil || !ok {
				continue
			}
		}
		file, err := gocheck.ParseFile(f, r.MustRead(f))
		if err != nil {
			continue
		}
		for _, id := range gocheck.TestCitations(file, prefix, cfg.IDs.LetterSuffix) {
			cited[id] = true
		}
	}
	var out []report.Finding
	for _, id := range sortedKeys(defs) {
		if strings.HasPrefix(id, prefix) && !cited[id] {
			out = append(out, report.Finding{Severity: "error", Rule: "R22", Loc: "openspec/specs",
				Message: fmt.Sprintf("%s is not cited by any test function make check runs; add // %s to the doc comment or body of a test that proves it", id, id)})
		}
	}
	return out
}

// R23: every TestXxx named in a spec, a change document or a status file
// must be a test function of the repository.
func checkTestNames(r *repo.Repo, cfg *config.Config) []report.Finding {
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()

	where := map[string][]string{}
	for _, f := range r.Files {
		if !strings.HasSuffix(f, "_test.go") || !gocheck.InModule(f, hasGoMod(r)) {
			continue
		}
		file, err := gocheck.ParseFile(f, r.MustRead(f))
		if err != nil {
			continue
		}
		for _, fn := range gocheck.TestFuncs(file) {
			where[fn.Name.Name] = append(where[fn.Name.Name], path.Dir(f))
		}
	}

	statusFiles := map[string]bool{"docs/status.md": true}
	for _, m := range cfg.Modules {
		statusFiles[m.Path+"/docs/status.md"] = true
	}

	var out []report.Finding
	for _, f := range r.Files {
		_, _, isCapSpec, validCapSpec := ospec.CapabilitySpec(f, hasModules, validDirs)
		_, isDoc := ospec.ChangeDocument(f)
		_, _, _, isDeltaSpec, validDelta := ospec.ChangeDeltaSpec(f, hasModules, validDirs)
		isTarget := (isCapSpec && validCapSpec) || isDoc || (isDeltaSpec && validDelta) || statusFiles[f]
		if !isTarget {
			continue
		}
		for i, l := range markdown.Unfenced(r.MustRead(f)) {
			var qualified map[string]string
			if strings.HasPrefix(l, "#### Scenario:") {
				qualified = gocheck.HeadingPackages(l)
			}
			for _, name := range gocheck.TestTokens(l) {
				dirs := gocheck.MatchingTests(where, name)
				if len(dirs) == 0 {
					out = append(out, report.Finding{Severity: "error", Rule: "R23", Loc: f + ":" + strconv.Itoa(i+1),
						Message: fmt.Sprintf("names %s, which is not a test function of the module", name)})
					continue
				}
				if pkg, ok := qualified[name]; ok && !gocheck.AnyDirIs(dirs, pkg) {
					out = append(out, report.Finding{Severity: "error", Rule: "R23", Loc: f + ":" + strconv.Itoa(i+1),
						Message: fmt.Sprintf("names %s under %q, but it is a test of %s", name, pkg, strings.Join(dirs, ", "))})
				}
			}
		}
	}
	return out
}
