package main

// check_go.go runs the Go-specific rules, gated by [go_comments]: R21
// (forbidden comments), R22 (invariant coverage) and R23 (named tests).

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/Shiftuia/doccheck/v2/internal/config"
	"github.com/Shiftuia/doccheck/v2/internal/gocheck"
	"github.com/Shiftuia/doccheck/v2/internal/ids"
	"github.com/Shiftuia/doccheck/v2/internal/markdown"
	"github.com/Shiftuia/doccheck/v2/internal/repo"
	"github.com/Shiftuia/doccheck/v2/internal/report"
	ospec "github.com/Shiftuia/doccheck/v2/internal/spec"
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

// capabilitySpecPath is the inverse of ospec.CapabilitySpec: the path a
// capability spec's specDir and capability sit at.
func capabilitySpecPath(hasModules bool, specDir, capability string) string {
	if !hasModules {
		return "openspec/specs/" + capability + "/spec.md"
	}
	return "openspec/specs/" + specDir + "/" + capability + "/spec.md"
}

// touchedRequirements returns, for every capability spec path, the ids
// (sorted) of every open change whose delta removes or modifies one of its
// requirements by name (R23).
func touchedRequirements(r *repo.Repo, hasModules bool, validDirs map[string]bool) map[string]map[string][]string {
	sets := map[string]map[string]map[string]bool{}
	for _, f := range r.Files {
		id, specDir, capability, isDeltaSpec, valid := ospec.ChangeDeltaSpec(f, hasModules, validDirs)
		if !isDeltaSpec || !valid {
			continue
		}
		specPath := capabilitySpecPath(hasModules, specDir, capability)
		section := ""
		for _, l := range markdown.Unfenced(r.MustRead(f)) {
			switch {
			case strings.HasPrefix(l, "## "):
				section = strings.TrimSpace(l[3:])
			case strings.HasPrefix(l, "### Requirement:"):
				if section != "REMOVED Requirements" && section != "MODIFIED Requirements" {
					continue
				}
				name := strings.TrimSpace(strings.TrimPrefix(l, "### Requirement:"))
				if sets[specPath] == nil {
					sets[specPath] = map[string]map[string]bool{}
				}
				if sets[specPath][name] == nil {
					sets[specPath][name] = map[string]bool{}
				}
				sets[specPath][name][id] = true
			}
		}
	}
	out := map[string]map[string][]string{}
	for p, names := range sets {
		out[p] = map[string][]string{}
		for name, idSet := range names {
			out[p][name] = sortedKeys(idSet)
		}
	}
	return out
}

// requirementNameAt returns the name of the requirement block of blocks that
// covers line (1-based), if any.
func requirementNameAt(blocks []ospec.ReqBlock, line int) (string, bool) {
	for _, b := range blocks {
		if line >= b.StartLine && line <= b.EndLine {
			return b.Name, true
		}
	}
	return "", false
}

// R23: every TestXxx named in a spec, a change document or a status file
// must be a test function of the repository. A finding inside a requirement
// an open change removes or modifies is a warning naming the change: its
// test may already be gone.
func checkTestNames(r *repo.Repo, cfg *config.Config) []report.Finding {
	hasModules := cfg.HasModules()
	validDirs := cfg.ValidSpecDirs()
	touched := touchedRequirements(r, hasModules, validDirs)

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
		lines := markdown.Unfenced(r.MustRead(f))
		var blocks []ospec.ReqBlock
		if isCapSpec && validCapSpec {
			blocks = ospec.RequirementBlocks(lines)
		}
		emit := func(line int, msg string) {
			severity := "error"
			if name, ok := requirementNameAt(blocks, line); ok {
				if ids := touched[f][name]; len(ids) > 0 {
					severity = "warning"
					msg += "; open change " + strings.Join(ids, ", ") + " removes or modifies this requirement"
				}
			}
			out = append(out, report.Finding{Severity: severity, Rule: "R23", Loc: f + ":" + strconv.Itoa(line), Message: msg})
		}
		for i, l := range lines {
			var qualified map[string]string
			if strings.HasPrefix(l, "#### Scenario:") {
				qualified = gocheck.HeadingPackages(l)
			}
			for _, name := range gocheck.TestTokens(l) {
				dirs := gocheck.MatchingTests(where, name)
				if len(dirs) == 0 {
					emit(i+1, fmt.Sprintf("names %s, which is not a test function of the module", name))
					continue
				}
				if pkg, ok := qualified[name]; ok && !gocheck.AnyDirIs(dirs, pkg) {
					emit(i+1, fmt.Sprintf("names %s under %q, but it is a test of %s", name, pkg, strings.Join(dirs, ", ")))
				}
			}
		}
	}
	return out
}
