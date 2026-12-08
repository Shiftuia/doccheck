package main

// The shared fixture builder: every behaviour test lays out a temporary git
// repository shaped like hostres (single repo), faro (single repo with
// acceptance READMEs and preserved ids) or a five-module monorepo shaped like
// video-studio, configures it with the matching example of docs/config.md,
// and runs doccheck on it through run, as the binary would.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// fixture is a repository to build: files are tracked at HEAD; baseline,
// when set, is committed first and tagged baselineTag, then replaced by files.
type fixture struct {
	config   string
	files    map[string]string
	baseline map[string]string
}

const baselineTag = "docs-pre-openspec"

// gitEnv isolates fixture git commands from the user's and system's git
// configuration (hooks, signing, templates).
func gitEnv() []string {
	return append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
		"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid",
	)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// build writes the fixture into a new git repository, commits it (after the
// tagged baseline, if any) and returns its root. doccheck.toml is written and
// tracked too.
func (f fixture) build(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main")
	if f.baseline != nil {
		writeFiles(t, root, f.baseline)
		git(t, root, "add", "-A")
		git(t, root, "commit", "-q", "-m", "baseline")
		git(t, root, "tag", baselineTag)
		for name := range f.baseline {
			if err := os.Remove(filepath.Join(root, filepath.FromSlash(name))); err != nil {
				t.Fatal(err)
			}
		}
	}
	files := map[string]string{"doccheck.toml": f.config}
	for k, v := range f.files {
		files[k] = v
	}
	writeFiles(t, root, files)
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "--allow-empty", "-m", "tree")
	return root
}

// clone returns a deep copy, so a test can mutate it.
func (f fixture) clone() fixture {
	c := fixture{config: f.config, files: map[string]string{}}
	for k, v := range f.files {
		c.files[k] = v
	}
	if f.baseline != nil {
		c.baseline = map[string]string{}
		for k, v := range f.baseline {
			c.baseline[k] = v
		}
	}
	return c
}

// replaceOnce replaces the single occurrence of old in s and fails the test
// when old is missing, so a fixture edit can never silently do nothing.
func replaceOnce(t *testing.T, s, old, new string) string {
	t.Helper()
	if strings.Count(s, old) != 1 {
		t.Fatalf("fixture edit: %q occurs %d times, want once in:\n%s", old, strings.Count(s, old), s)
	}
	return strings.Replace(s, old, new, 1)
}

// finding is one line of doccheck's report: "<severity> <rule> <rest>".
type finding struct {
	severity, rule, rest string
}

type result struct {
	code           int
	findings       []finding
	stdout, stderr string
}

func (r result) String() string {
	return "exit " + strconv.Itoa(r.code) + "\nstdout:\n" + r.stdout + "stderr:\n" + r.stderr
}

// doccheck runs doccheck in-process with -C dir and the given arguments.
func doccheck(t *testing.T, dir string, args ...string) result {
	t.Helper()
	return runArgs(t, append([]string{"-C", dir}, args...)...)
}

// runArgs runs doccheck in-process with exactly these arguments.
func runArgs(t *testing.T, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	r := result{code: code, stdout: out.String(), stderr: errOut.String()}
	for _, l := range strings.Split(r.stdout, "\n") {
		f := strings.SplitN(l, " ", 3)
		if len(f) == 3 && (f[0] == "error" || f[0] == "warning") {
			r.findings = append(r.findings, finding{f[0], f[1], f[2]})
		}
	}
	return r
}

// match reports whether a finding has the severity and rule, its location
// starts with loc (followed by ":"), and its text contains text ("" matches
// anything).
func (f finding) match(severity, rule, loc, text string) bool {
	return f.severity == severity && f.rule == rule &&
		(loc == "" || strings.HasPrefix(f.rest, loc+":")) &&
		strings.Contains(f.rest, text)
}

func (r result) has(severity, rule, loc, text string) bool {
	for _, f := range r.findings {
		if f.match(severity, rule, loc, text) {
			return true
		}
	}
	return false
}

func (r result) rules() map[string]bool {
	out := map[string]bool{}
	for _, f := range r.findings {
		out[f.rule] = true
	}
	return out
}

// wantError requires exit 1 and an error finding of rule at loc containing text.
func wantError(t *testing.T, r result, rule, loc, text string) {
	t.Helper()
	if r.code != 1 || !r.has("error", rule, loc, text) {
		t.Errorf("want exit 1 with an error %s at %q containing %q, got %s", rule, loc, text, r)
	}
}

// wantClean requires exit 0 and no finding at all.
func wantClean(t *testing.T, r result) {
	t.Helper()
	if r.code != 0 || len(r.findings) != 0 {
		t.Errorf("want exit 0 and no finding, got %s", r)
	}
}

// wantUsage requires exit 2 with stderr naming every text.
func wantUsage(t *testing.T, r result, texts ...string) {
	t.Helper()
	if r.code != 2 {
		t.Errorf("want exit 2, got %s", r)
		return
	}
	for _, s := range texts {
		if !strings.Contains(r.stderr, s) {
			t.Errorf("want stderr to name %q, got %s", s, r)
		}
	}
}

// example returns the TOML block marked "<!-- example: name -->" in
// docs/config.md: the fixtures and the real-repository test use the
// documented examples, so the documentation cannot drift from the tool.
func example(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("docs", "config.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, ok := strings.Cut(string(b), "<!-- example: "+name+" -->\n```toml\n")
	if !ok {
		t.Fatalf("docs/config.md has no example %q", name)
	}
	block, _, ok := strings.Cut(after, "```\n")
	if !ok {
		t.Fatalf("docs/config.md example %q never closes", name)
	}
	return block
}

// spec renders a capability spec with one requirement and one scenario.
func spec(title, purpose, reqName, reqText, scenario string) string {
	return "# " + title + "\n\n## Purpose\n" + purpose + "\n\n## Requirements\n\n### Requirement: " + reqName + "\n" +
		reqText + "\n\n#### Scenario: " + scenario + "\n- **WHEN** it is asked\n- **THEN** it answers\n"
}

// statusOK is a status of the v2 shape (State, Not verified), ten lines long
// like the other fixtures' status, so a line added to it is line 11.
const statusOK = "# status\n\n## State\n- go\n- One writer owns every write.\n- Builds as a static binary.\n- Runs on Linux.\n\n## Not verified\n- on a host\n"

const hostresSpec = `# Sessions

## Purpose
Authenticates tenant sessions and preserves single-writer state transitions.

## Requirements

### Requirement: Session admission and single writer (FR-1, NFR-2, INV-1)
The broker SHALL authenticate every session and serialize all mutations through one writer.

#### Scenario: S-1 Session open succeeds
- **WHEN** a client opens a session with a valid tenant token
- **THEN** the broker records the session and returns its TTL

#### Scenario: S-1 Session open repeats
- **WHEN** the client opens it again
- **THEN** the broker returns the same session
`

// hostresLike is a single repository shaped like hostres; it passes every rule.
func hostresLike(t *testing.T) fixture {
	return fixture{config: example(t, "hostres"), files: map[string]string{
		"AGENTS.md":                       "# hostres\nRun `make check`. Decisions live in `openspec/decisions.md`.\n",
		"CLAUDE.md":                       "@AGENTS.md\n",
		"README.md":                       "# hostres\nSee [sessions](openspec/specs/sessions/spec.md).\n",
		"docs/status.md":                  "# status\n\n## State\n- go\n- One writer owns every write.\n- Builds as a static binary.\n- Runs on Linux.\n\n## Not verified\n- FR-1 on a host (S-1)\n",
		"openspec/config.yaml":            "schema: spec-driven\ncontext: |\n  hostres is a single-host Linux resource broker.\n",
		"openspec/decisions.md":           "# Decisions in force\n\n- **One writer (INV-1).** One serialized SQLite writer.\n",
		"openspec/specs/sessions/spec.md": hostresSpec,
		"acceptance/step1/README.md":      "# step 1\nRun `go test ./acceptance/step1/`.\n",
		"acceptance/step1/a_test.go":      "package step1\n\nimport \"testing\"\n\n// TestWriter: the writer is single (S-1).\n// INV-1\nfunc TestWriter(t *testing.T) { t.Log() }\n",
		"daemon/writer.go":                "package daemon\n\n// Why: single writer owns commits (INV-1).\nvar s = \"docs/SPEC.md FR-1\"\n",
		"go.mod":                          "module example.com/hostres\n\ngo 1.26\n",
		"Makefile":                        "check:\n\tgo test ./...\n",
	}}
}

const faroSpec = `# demo

## Purpose
A demo capability. One writer owns every write and the binary builds statically.

## Requirements

### Requirement: One writer (INV-1, FR-1)
The engine SHALL be the only writer.

#### Scenario: G-1a single writer (step1: TestWriter)
- **WHEN** two writers start
- **THEN** one fails
- **AND** X-1 residual: a rare one

### Requirement: Static binary (NFR-2)
Faro SHALL build statically.

#### Scenario: Build (step1: TestWriter)
- **WHEN** it is built
- **THEN** it is static
`

// faroLike is a single repository shaped like faro, with the pre-OpenSpec
// specification tagged docs-pre-openspec; it passes every rule.
func faroLike(t *testing.T) fixture {
	return fixture{
		config: example(t, "faro"),
		baseline: map[string]string{
			"docs/SPEC.md": "# Specification\n\n## Invariants\n- **INV-1** One writer.\n\n## Requirements\n" +
				"- **FR-1** Writes.\n- **FR-2** Gone since.\n  - **NFR-2** Static.\n\nReserved:\n- **FR-4** Later.\n",
		},
		files: map[string]string{
			"AGENTS.md":                   "# faro\nRun `make check`; behaviour is in `openspec/specs/demo/spec.md`.\n",
			"CLAUDE.md":                   "@AGENTS.md\n",
			"README.md":                   "# faro\nSee [the specs](openspec/specs/) and [decisions](openspec/decisions.md).\n",
			"docs/status.md":              "# status\n\n## State\n- go\n- One writer owns every write.\n- Builds as a static binary.\n- Runs on Linux.\n\n## Not verified\n- FR-1 on a host (TestWriter)\n",
			"openspec/config.yaml":        "schema: spec-driven\n",
			"openspec/decisions.md":       "# Decisions in force\n\n- **One writer (ADR 0001).** One writer.\n- **Ids.** Obsolete ids: FR-2 (gone).\n",
			"openspec/specs/demo/spec.md": faroSpec,
			"acceptance/step1/README.md":  "# step 1\nRun `go test ./acceptance/step1/`.\n",
			"acceptance/step1/a_test.go":  "package step1\n\nimport \"testing\"\n\n// TestWriter: the writer is single (G-1a).\n// INV-1\nfunc TestWriter(t *testing.T) { t.Log() }\n",
			"engine/writer.go":            "package engine\n\n// Why: one writer; ADR 0001 explains (X-1).\nvar s = \"FR-1\"\n",
			"go.mod":                      "module example.com/faro\n\ngo 1.26\n",
			"Makefile":                    "check:\n\tgo test ./...\n",
		},
	}
}

// monorepoModules are the five modules of the monorepo example (studio/ui
// nested in studio) and the spec directory and capability each keeps its
// specs in.
var monorepoModules = []struct{ path, specDir, capability string }{
	{"engine", "engine", "render"},
	{"studio", "studio", "editor"},
	{"studio/ui", "studio-ui", "screens"},
	{"bridge", "bridge", "jobs"},
	{"contracts", "contracts", "schemas"},
}

// monorepo is a five-module repository shaped like video-studio (Python,
// TypeScript and shell sources, registry exports as data), with one shared
// capability; it passes every rule. Its sources cite a defined invariant, a
// decision's ADR, other repositories' ADRs and a document that is not
// retired.
func monorepo(t *testing.T) fixture {
	files := map[string]string{
		"AGENTS.md": "# studio monorepo\nModules: `engine/`, `studio/`, `studio/ui/`, `bridge/`, `contracts/`. Data: `registry-exports/`.\n" +
			"Cross-module contracts: `openspec/specs/shared/wire/spec.md`. Change flow: delta, preview, tests, code.\n",
		"CLAUDE.md":             "@AGENTS.md\n",
		"README.md":             "# studio\nSee [AGENTS.md](AGENTS.md) and [the wire contract](openspec/specs/shared/wire/spec.md#purpose).\n",
		"docs/status.md":        statusOK,
		"openspec/config.yaml":  "schema: spec-driven\ncontext: |\n  A video studio in five modules.\n",
		"openspec/decisions.md": "# Decisions in force\n\n- **One spec root (ADR 0001).** Every module keeps its specs under `openspec/specs/`.\n",
		"openspec/specs/shared/wire/spec.md": spec("wire", "Messages the modules exchange. Each carries the schema version it was written against.", "Versioned messages (INV-1)",
			"Every message SHALL carry its schema version.", "Old version"),
		"engine/engine/render.py":                 "# Frames carry their schema version (INV-1); HQ ADR 0004 owns the upload queue.\ndef render(frame):\n    return frame\n",
		"engine/pyproject.toml":                   "[project]\nname = \"engine\"\n",
		"studio/src/app.ts":                       "// One spec root (ADR 0001).\nexport const app = 1;\n",
		"studio/package.json":                     "{\"name\": \"studio\"}\n",
		"studio/ui/src/main.tsx":                  "const decisions = \"openspec/decisions.md\";\nexport const Main = () => decisions;\n",
		"bridge/bridge/jobs.py":                   "JOBS = []  # shuffler ADR 0006 sets their order\n",
		"contracts/schemas/job.json":              "{\"type\": \"object\"}\n",
		"scripts/check.sh":                        "#!/bin/sh\nmake -C engine check && cat docs/status.md\n",
		"registry-exports/pipelines/short/1.json": "{\"note\": \"INV-77 per docs/SPEC.md\"}\n",
	}
	code := map[string]string{
		"engine": "`engine/render.py`", "studio": "`src/app.ts`", "studio/ui": "`src/main.tsx`", "bridge": "`bridge/jobs.py`",
		"contracts": "`schemas/job.json`",
	}
	for _, m := range monorepoModules {
		files[m.path+"/AGENTS.md"] = "# " + m.path + "\nPackage map: " + code[m.path] + ".\nChecks: the module's tests.\n"
		files[m.path+"/CLAUDE.md"] = "@AGENTS.md\n"
		files[m.path+"/docs/status.md"] = statusOK
		files["openspec/specs/"+m.specDir+"/"+m.capability+"/spec.md"] = spec(m.capability,
			"What the "+m.path+" module does. It is described here as its tests prove it today.", "Works", "The "+m.path+" module SHALL do its work.", "Asked")
	}
	return fixture{config: example(t, "monorepo"), files: files}
}

// Each fixture passes every rule as built: the failing cases are one edit
// away from a clean tree.
func TestFixturesPass(t *testing.T) {
	for name, f := range map[string]func(*testing.T) fixture{"hostres": hostresLike, "faro": faroLike, "monorepo": monorepo} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			wantClean(t, doccheck(t, f(t).build(t)))
		})
	}
}
