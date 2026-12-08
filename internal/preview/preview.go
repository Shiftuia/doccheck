// Package preview runs R20: a change archives and validates in a temporary
// copy of openspec/ with the real openspec CLI, and R8-R12 and R15 rerun on
// the result. The repository itself is never written.
package preview

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Shiftuia/doccheck/v2/internal/config"
	"github.com/Shiftuia/doccheck/v2/internal/ids"
	"github.com/Shiftuia/doccheck/v2/internal/report"
	"github.com/Shiftuia/doccheck/v2/internal/spec"
)

// oneLine collapses a multi-line CLI message into a single report line.
func oneLine(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	for strings.Contains(s, "\n\n") {
		s = strings.ReplaceAll(s, "\n\n", "\n")
	}
	return strings.ReplaceAll(strings.TrimSpace(s), "\n", "; ")
}

// Run archives changeID in a temporary copy of root's openspec/ tree with
// the openspec CLI, validates the result, and reruns R8-R12 and R15 on it.
// Every returned finding is tagged with changeID.
func Run(root, changeID string, cfg *config.Config) ([]report.Finding, error) {
	work, err := os.MkdirTemp("", "doccheck-preview-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(work) }()

	if err := os.CopyFS(filepath.Join(work, "openspec"), os.DirFS(filepath.Join(root, "openspec"))); err != nil {
		return nil, err
	}

	env := append(os.Environ(), "OPENSPEC_TELEMETRY=0", "NO_COLOR=1")
	for _, args := range [][]string{{"archive", "-y", changeID}, {"validate", "--all", "--strict", "--no-interactive"}} {
		cmd := exec.Command("openspec", args...)
		cmd.Dir = work
		cmd.Env = env
		if out, err := cmd.CombinedOutput(); err != nil {
			msg := "openspec " + strings.Join(args, " ") + ": " + oneLine(string(out))
			return []report.Finding{{Severity: "error", Rule: "R20", Loc: "openspec/changes/" + changeID,
				Message: msg, Preview: changeID}}, nil
		}
	}

	specs, err := capabilitySpecs(work, cfg)
	if err != nil {
		return nil, err
	}
	moduleBudget := map[string]int{}
	for _, m := range cfg.Modules {
		moduleBudget[m.SpecDir] = m.Budgets.SpecBytes
	}
	var obsolete []string
	if b, err := os.ReadFile(filepath.Join(work, "openspec", "decisions.md")); err == nil {
		obsolete = ids.ObsoleteIDs(string(b), cfg.IDs.ObsoleteMarker, cfg.PreservedIDs.Prefixes, cfg.IDs.LetterSuffix)
	}
	findings := spec.CheckSet(specs,
		spec.SpecBudgets{Total: cfg.Budgets.SpecsTotalBytes, TotalSeverity: cfg.Budgets.SpecsTotalSeverity,
			PerDir: moduleBudget, RequirementChars: cfg.Budgets.RequirementChars},
		spec.Preserved{Prefixes: cfg.PreservedIDs.Prefixes, LetterSuffix: cfg.IDs.LetterSuffix,
			Baseline: cfg.PreservedIDs.Baseline, Exclude: cfg.PreservedIDs.Exclude, Obsolete: obsolete})

	for i := range findings {
		findings[i].Preview = changeID
	}
	return findings, nil
}

// capabilitySpecs walks work/openspec for valid capability spec.md files.
func capabilitySpecs(work string, cfg *config.Config) ([]spec.Capability, error) {
	validDirs := cfg.ValidSpecDirs()
	hasModules := cfg.HasModules()
	var out []spec.Capability
	err := filepath.WalkDir(filepath.Join(work, "openspec"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(work, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		specDir, _, isSpec, valid := spec.CapabilitySpec(rel, hasModules, validDirs)
		if !isSpec || !valid {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out = append(out, spec.Capability{Path: rel, SpecDir: specDir, Text: string(b)})
		return nil
	})
	return out, err
}

// OpenChanges returns the ids of the change folders under
// openspec/changes/ (other than archive) that hold at least one tracked
// file.
func OpenChanges(files []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range files {
		id, ok := spec.ChangeDir(f)
		if !ok {
			continue
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
