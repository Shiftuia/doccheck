package main

// The config contract of docs/config.md and the command line of README.md:
// the tool fails closed (exit 2) on a config it does not fully understand.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigErrors(t *testing.T) {
	for _, c := range []struct {
		name    string
		fixture func(*testing.T) fixture
		edit    edit
		names   []string // stderr must name these
	}{
		{"unknown top-level key", hostresLike, func(_ *testing.T, f *fixture) { f.config = "retierd = []\n" + f.config }, []string{"retierd"}},
		{"unknown key in a table", hostresLike, cfg("letter_suffix = false", "letter_suffix = false\nletters = true"), []string{"letters"}},
		{"unknown key in a module", monorepo, cfg("spec_bytes = 40000\n\n[[modules]]\npath = \"studio\"", "spec_byte = 40000\n\n[[modules]]\npath = \"studio\""),
			[]string{"spec_byte"}},
		{"unknown key in a path budget", faroLike, cfg("lines = 60", "line = 60"), []string{"line"}},
		{"wrong type", hostresLike, cfg("agents_bytes = 6000", "agents_bytes = \"6000\""), []string{"agents_bytes"}},
		{"negative budget", hostresLike, cfg("agents_bytes = 6000", "agents_bytes = -1"), []string{"agents_bytes"}},
		{"unknown specs total severity", hostresLike, cfg("specs_total_bytes = 56000", "specs_total_bytes = 56000\nspecs_total_severity = \"fatal\""),
			[]string{"specs_total_severity"}},
		{"unknown decisions bytes severity", hostresLike, entryBudget("decisions_bytes_severity = \"warn\""), []string{"decisions_bytes_severity"}},
		{"unknown status bytes severity", faroLike, entryBudget("status_bytes_severity = 1"), []string{"status_bytes_severity"}},
		{"negative entry budget", monorepo, entryBudget("status_entry_chars = -1"), []string{"status_entry_chars"}},
		{"unknown key in duplicates", monorepo, duplicates("treshold = 0.7\n"), []string{"treshold"}},
		{"threshold above 1", hostresLike, duplicates("threshold = 1.5\n"), []string{"threshold"}},
		{"threshold of 0", hostresLike, duplicates("threshold = 0\n"), []string{"threshold"}},
		{"threshold not a number", hostresLike, duplicates("threshold = \"high\"\n"), []string{"threshold"}},
		{"negative min_words", monorepo, duplicates("min_words = -1\n"), []string{"min_words"}},
		{"ignore entry not a pair", hostresLike, duplicates("ignore = [[\"openspec/specs/sessions/spec.md:Session admission and single writer (FR-1, NFR-2, INV-1)\"]]\n"),
			[]string{"ignore"}},
		{"ignore pair not path:requirement", monorepo, duplicates("ignore = [[\"Works\", \"openspec/specs/studio/editor/spec.md:Works\"]]\n"), []string{"ignore"}},
		{"unknown ADR mode", hostresLike, cfg("adr = \"retired\"", "adr = \"maybe\""), []string{"adr"}},
		{"not TOML", hostresLike, func(_ *testing.T, f *fixture) { f.config = "[budgets\n" }, nil},
		{"module spec dir shared", monorepo, cfg("spec_dir = \"studio-ui\"", "spec_dir = \"shared\""), []string{"shared"}},
		{"unknown key in sources", monorepo, cfg("[sources]\n", "[sources]\nglob = []\n"), []string{"glob"}},
		{"sources skip not a list", monorepo, cfg("skip = [\"**/node_modules/**\", \"**/testdata/**\"]", "skip = \"**/testdata/**\""), []string{"skip"}},
		{"duplicate module", monorepo, cfg("path = \"bridge\"", "path = \"studio\""), []string{"studio"}},
		{"module path leaves the repository", monorepo, cfg("path = \"bridge\"", "path = \"../bridge\""), []string{"../bridge"}},
		{"module without a path", monorepo, cfg("path = \"bridge\"", "spec_dir = \"bridge\""), []string{"path"}},
		{"preserved ids without paths", faroLike, cfg("paths = [\"docs/SPEC.md\"]\n", ""), []string{"paths"}},
		{"preserved ids at a missing ref", faroLike, cfg("ref = \"docs-pre-openspec\"", "ref = \"no-such-tag\""), []string{"no-such-tag"}},
		// The baseline is read and checked once, when the config loads: a path
		// or prefix that yields no id would make R15 check nothing.
		{"preserved ids path missing at the ref", faroLike, cfg("paths = [\"docs/SPEC.md\"]", "paths = [\"docs/SPECS.md\"]"), []string{"docs/SPECS.md"}},
		{"one preserved ids path missing at the ref", faroLike, cfg("paths = [\"docs/SPEC.md\"]", "paths = [\"docs/SPEC.md\", \"docs/GONE.md\"]"),
			[]string{"docs/GONE.md"}},
		{"preserved ids path missing, with an open change", faroLike, all(cfg("paths = [\"docs/SPEC.md\"]", "paths = [\"docs/SPECS.md\"]"),
			set("openspec/changes/grow/proposal.md", proposal), set("openspec/changes/grow/specs/demo/spec.md", addedNotes)), []string{"docs/SPECS.md"}},
		{"preserved prefixes define no id at the ref", faroLike, cfg("\nprefixes = [\"INV-\", \"FR-\", \"NFR-\"]", "\nprefixes = [\"REQ-\"]"), []string{"REQ-"}},
		{"one preserved prefix defines no id at the ref", faroLike, cfg("\nprefixes = [\"INV-\", \"FR-\", \"NFR-\"]", "\nprefixes = [\"INV-\", \"FR-\", \"FRR-\"]"),
			[]string{"FRR-"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t).clone()
			c.edit(t, &f)
			wantUsage(t, doccheck(t, f.build(t)), c.names...)
		})
	}
}

func TestConfigIsRequired(t *testing.T) {
	root := hostresLike(t).build(t)
	git(t, root, "rm", "-q", "doccheck.toml")
	wantUsage(t, doccheck(t, root), "doccheck.toml")
}

// -config names another file; a relative name resolves against -C.
func TestConfigFlag(t *testing.T) {
	f := hostresLike(t)
	root := f.build(t)
	git(t, root, "rm", "-q", "doccheck.toml")
	writeFiles(t, root, map[string]string{"conf/dc.toml": f.config})
	wantClean(t, doccheck(t, root, "-config", "conf/dc.toml"))
	wantClean(t, doccheck(t, root, "-config", filepath.Join(root, "conf", "dc.toml")))
}

// The config file is the tool's own: however -C and -config name it, the ids
// it lists (faro's reserved ids in preserved_ids.exclude) are not citations.
func TestConfigFileIsNeverScanned(t *testing.T) {
	f := faroLike(t).clone()
	f.files["conf/copy.toml"] = f.config
	wantError(t, doccheck(t, f.build(t)), "R19", "conf/copy.toml", "FR-4") // precondition: any other TOML is scanned

	root := faroLike(t).build(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(wd, root)
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(root, "doccheck.toml")
	for _, args := range [][]string{
		{"-C", root, "-config", "./doccheck.toml"},
		{"-C", root, "-config", abs},
		{"-C", rel},
		{"-C", rel, "-config", "./doccheck.toml"},
		{"-C", rel, "-config", abs},
	} {
		if r := runArgs(t, args...); r.code != 0 || len(r.findings) != 0 {
			t.Errorf("doccheck %s: want exit 0 and no finding, got %s", strings.Join(args, " "), r)
		}
	}
}

// Defaults of docs/config.md: an otherwise empty config applies the default
// retired list and budgets, and the Go rules stay off.
func TestDefaults(t *testing.T) {
	f := fixture{config: "", files: map[string]string{
		"AGENTS.md":             "# tool\n",
		"CLAUDE.md":             "@AGENTS.md\n",
		"README.md":             "# tool\n",
		"docs/status.md":        statusOK,
		"openspec/config.yaml":  "schema: spec-driven\n",
		"openspec/decisions.md": "# Decisions in force\n",
		"openspec/specs/wire/spec.md": spec("wire", "Messages.", "Versioned messages (FR-1)",
			"Every message SHALL carry its schema version.", "Old version (TestGhost)"),
		"tool.go": "package tool\n\n// See docs/SPEC.md and FR-1, K-1.\n",
	}}
	wantClean(t, doccheck(t, f.build(t)))

	f.files["AGENTS.md"] = strings.Repeat("x\n", 101)
	wantError(t, doccheck(t, f.build(t)), "R7", "AGENTS.md", "")

	f.files["AGENTS.md"] = "# studio\n"
	f.files[".claude/skills/x/SKILL.md"] = "# x\n"
	wantError(t, doccheck(t, f.build(t)), "R4", ".claude/skills", "")
}

func TestCommandLine(t *testing.T) {
	root := hostresLike(t).build(t)
	wantUsage(t, doccheck(t, root, "frobnicate"))
	wantUsage(t, doccheck(t, root, "-no-such-flag"))
	wantUsage(t, doccheck(t, t.TempDir()))

	notGit := t.TempDir()
	writeFiles(t, notGit, map[string]string{"doccheck.toml": ""})
	wantUsage(t, doccheck(t, notGit))
}

// The report: one "<severity> <rule> <location>: <message>" line per finding
// on stdout, exit 1 on any error, exit 0 with warnings only.
func TestReportFormat(t *testing.T) {
	f := hostresLike(t).clone()
	delete(f.files, status)
	r := doccheck(t, f.build(t))
	if r.code != 1 || !strings.Contains("\n"+r.stdout, "\nerror R1 docs/status.md: ") {
		t.Errorf("want exit 1 and the line \"error R1 docs/status.md: ...\", got %s", r)
	}
}

// Every example of docs/config.md decodes: the hostres and faro examples run
// on their fixtures and the real repositories, the monorepo one here too.
func TestExamplesDecode(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("docs", "config.md"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "<!-- example: "); n != 3 {
		t.Fatalf("docs/config.md has %d examples, want 3 (hostres, faro, monorepo)", n)
	}
	for _, name := range []string{"hostres", "faro", "monorepo"} {
		if example(t, name) == "" {
			t.Errorf("example %s is empty", name)
		}
	}
}
