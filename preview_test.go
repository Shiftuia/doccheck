package main

// R20: `doccheck preview <change-id>` archives the change in a temporary copy
// of openspec/ with the real openspec CLI, validates the result strictly and
// reruns the spec rules (R8–R12, R15) on it; `doccheck` without arguments
// previews every open change. These tests need the openspec CLI on PATH.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func requireOpenspec(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("openspec"); err != nil {
		t.Skip("skipped: the openspec CLI is not on PATH; the preview tests need it (npm i -g @fission-ai/openspec)")
	}
}

// cliArchive is the precondition the preview tests stand on: it archives the
// change with the real CLI in its own copy of the fixture's openspec/ and
// validates the result, without doccheck, and returns the CLI's error.
func cliArchive(t *testing.T, root, change string) error {
	t.Helper()
	work := t.TempDir()
	if err := os.CopyFS(filepath.Join(work, "openspec"), os.DirFS(filepath.Join(root, "openspec"))); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"archive", "-y", change}, {"validate", "--all", "--strict", "--no-interactive"}} {
		cmd := exec.Command("openspec", args...)
		cmd.Dir = work
		cmd.Env = append(os.Environ(), "OPENSPEC_TELEMETRY=0", "NO_COLOR=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			return &cliError{args: args, out: string(out), err: err}
		}
	}
	return nil
}

type cliError struct {
	args []string
	out  string
	err  error
}

func (e *cliError) Error() string {
	return "openspec " + strings.Join(e.args, " ") + ": " + e.err.Error() + "\n" + e.out
}

// withChange adds an open change with the standard proposal and one delta.
func withChange(f fixture, id, deltaPath, delta string) fixture {
	f = f.clone()
	f.files["openspec/changes/"+id+"/proposal.md"] = proposal
	f.files["openspec/changes/"+id+"/specs/"+deltaPath+"/spec.md"] = delta
	return f
}

const addedNotes = `## ADDED Requirements

### Requirement: Notes
The engine SHALL keep every note it is given, in order, for as long as its task exists.

#### Scenario: Notes (step1: TestWriter)
- **WHEN** a note is written
- **THEN** it is kept
`

const removedStatic = `## REMOVED Requirements

### Requirement: Static binary (NFR-2)
**Reason**: the demo drops it.
**Migration**: none.
`

const modifiedGhost = `## MODIFIED Requirements

### Requirement: Ghost
The engine SHALL haunt a requirement that does not exist.

#### Scenario: Boo
- **WHEN** the change is archived
- **THEN** the archive fails
`

func addedWire(then string) string {
	return "## ADDED Requirements\n\n### Requirement: Version negotiation\nEvery module SHALL refuse a message of a newer major version.\n\n" +
		"#### Scenario: Newer major\n- **WHEN** a newer major version arrives\n- **THEN** " + then + "\n"
}

func TestPreviewPassesAValidChange(t *testing.T) {
	requireOpenspec(t)
	for name, f := range map[string]fixture{
		"faro":            withChange(faroLike(t), "grow", "demo", addedNotes),
		"monorepo shared": withChange(monorepo(t), "grow", "shared/wire", addedWire("it is refused")),
		"monorepo module": withChange(monorepo(t), "grow", "engine/render", addedNotes),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := f.build(t)
			if err := cliArchive(t, root, "grow"); err != nil {
				t.Fatalf("precondition: the fixture's change must archive and validate with the CLI alone: %v", err)
			}
			wantClean(t, doccheck(t, root, "preview", "grow"))
			wantClean(t, doccheck(t, root))
		})
	}
}

// The specs budget is checked on what the archive would leave, so a change
// that pushes the specs past it is reported at the proposal, before any code:
// a warning by default, a failure with specs_total_severity = "error".
func TestPreviewFailsADeltaOverTheBudget(t *testing.T) {
	requireOpenspec(t)
	f := withChange(faroLike(t), "grow", "demo", addedNotes)
	f.config = replaceOnce(t, f.config, "specs_total_bytes = 92000", "specs_total_bytes = "+strconv.Itoa(len(faroSpec)+20))
	root := f.build(t)
	if err := cliArchive(t, root, "grow"); err != nil {
		t.Fatalf("precondition: %v", err)
	}
	wantOnly(t, doccheck(t, root, "preview", "grow"), 0, want{"warning", "R8", "openspec/specs", "(preview grow)"})

	f.config = replaceOnce(t, f.config, "specs_total_bytes = ", "specs_total_severity = \"error\"\nspecs_total_bytes = ")
	root = f.build(t)
	wantError(t, doccheck(t, root, "preview", "grow"), "R8", "openspec/specs", "(preview grow)")
	wantError(t, doccheck(t, root), "R8", "openspec/specs", "(preview grow)")

	f.config = "preview_changes = false\n" + f.config
	wantClean(t, doccheck(t, f.build(t)))
}

// The gate on faro's C1 shape: a change replaces a requirement and its test
// is already deleted. The preview archives cleanly and the missing test is a
// warning naming the change until the archive drops the old scenario. (The
// CLI refuses a MODIFIED block that drops a scenario, so the change removes
// the requirement and adds its successor.)
func TestPreviewPassesAChangeThatReplacesATest(t *testing.T) {
	requireOpenspec(t)
	f := withChange(faroLike(t), "rework-static", "demo", "## ADDED Requirements\n\n### Requirement: Static build (NFR-2)\n"+
		"Faro SHALL build statically, without cgo.\n\n#### Scenario: Build (step1: TestWriter)\n- **WHEN** it is built\n- **THEN** it is static\n\n"+
		"## REMOVED Requirements\n\n### Requirement: Static binary (NFR-2)\n**Reason**: renamed to Static build.\n**Migration**: none.\n")
	f.files[faroSpecPath] = replaceOnce(t, f.files[faroSpecPath], "Build (step1: TestWriter)", "Build (step1: TestStatic)")
	root := f.build(t)
	if err := cliArchive(t, root, "rework-static"); err != nil {
		t.Fatalf("precondition: %v", err)
	}
	wantOnly(t, doccheck(t, root), 0, want{"warning", "R23", faroSpecPath + ":19", "rework-static"})
}

func TestPreviewFailsADeltaThatDropsAPreservedID(t *testing.T) {
	requireOpenspec(t)
	root := withChange(faroLike(t), "drop", "demo", removedStatic).build(t)
	if err := cliArchive(t, root, "drop"); err != nil {
		t.Fatalf("precondition: %v", err)
	}
	wantError(t, doccheck(t, root, "preview", "drop"), "R15", "openspec/specs", "NFR-2")
}

func TestPreviewFailsADeltaOverAModuleBudget(t *testing.T) {
	requireOpenspec(t)
	root := withChange(monorepo(t), "grow-engine", "engine/render", strings.Replace(addedNotes, "it is kept", "it is kept"+strings.Repeat(", kept", 7000), 1)).build(t)
	if err := cliArchive(t, root, "grow-engine"); err != nil {
		t.Fatalf("precondition: %v", err)
	}
	r := doccheck(t, root, "preview", "grow-engine")
	wantError(t, r, "R8", "openspec/specs/engine", "(preview grow-engine)")
}

func TestPreviewFailsWhenTheCLIRejectsTheChange(t *testing.T) {
	requireOpenspec(t)
	root := withChange(faroLike(t), "ghost", "demo", modifiedGhost).build(t)
	if cliArchive(t, root, "ghost") == nil {
		t.Fatal("precondition: the CLI must refuse to archive a change that modifies a missing requirement")
	}
	wantError(t, doccheck(t, root, "preview", "ghost"), "R20", "openspec/changes/ghost", "")
}

// Without arguments every open change is previewed, each on its own copy.
func TestCheckPreviewsEveryOpenChange(t *testing.T) {
	requireOpenspec(t)
	f := withChange(monorepo(t), "wire-v2", "shared/wire", addedWire("it is refused"))
	f = withChange(f, "ghost", "engine/render", modifiedGhost)
	root := f.build(t)
	if err := cliArchive(t, root, "wire-v2"); err != nil {
		t.Fatalf("precondition: the valid change archives and validates beside the broken one: %v", err)
	}
	r := doccheck(t, root)
	wantError(t, r, "R20", "openspec/changes/ghost", "(preview ghost)")
	for _, x := range r.findings {
		if strings.Contains(x.rest, "(preview wire-v2)") {
			t.Errorf("want no finding for the valid change, got %s", r)
		}
	}
}

// A preview never writes the repository: the change stays open and the specs
// unchanged.
func TestPreviewLeavesTheRepositoryAlone(t *testing.T) {
	requireOpenspec(t)
	root := withChange(faroLike(t), "grow", "demo", addedNotes).build(t)
	doccheck(t, root, "preview", "grow")
	doccheck(t, root)
	if out := git(t, root, "status", "--porcelain", "--untracked-files=all", "--ignored"); out != "" {
		t.Errorf("the preview changed the repository:\n%s", out)
	}
}

func TestPreviewOfAnUnknownChange(t *testing.T) {
	root := faroLike(t).build(t)
	wantUsage(t, doccheck(t, root, "preview", "nope"), "nope")
	wantUsage(t, doccheck(t, root, "preview"))
	wantUsage(t, doccheck(t, root, "preview", "a", "b"))
}

// The preview needs the CLI and says so; a check with no open change does not.
func TestPreviewWithoutTheCLI(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(bin, "git")); err != nil {
		t.Fatal(err)
	}
	withGrow := withChange(faroLike(t), "grow", "demo", addedNotes).build(t)
	clean := faroLike(t).build(t)
	t.Setenv("PATH", bin)
	wantUsage(t, doccheck(t, withGrow, "preview", "grow"), "openspec")
	wantUsage(t, doccheck(t, withGrow), "openspec")
	wantClean(t, doccheck(t, clean))
}
