package main

// One edit away from a clean fixture per case: each rule R1..R24 of README.md
// fails at least once here (R20, the preview, in preview_test.go), and the
// valid forms beside them must keep passing.

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type edit func(t *testing.T, f *fixture)

func set(name, body string) edit {
	return func(_ *testing.T, f *fixture) { f.files[name] = body }
}

func del(name string) edit {
	return func(t *testing.T, f *fixture) {
		if _, ok := f.files[name]; !ok {
			t.Fatalf("fixture edit: no file %s", name)
		}
		delete(f.files, name)
	}
}

func add(name, text string) edit {
	return func(t *testing.T, f *fixture) {
		if _, ok := f.files[name]; !ok {
			t.Fatalf("fixture edit: no file %s", name)
		}
		f.files[name] += text
	}
}

func repl(name, old, new string) edit {
	return func(t *testing.T, f *fixture) { f.files[name] = replaceOnce(t, f.files[name], old, new) }
}

func cfg(old, new string) edit {
	return func(t *testing.T, f *fixture) { f.config = replaceOnce(t, f.config, old, new) }
}

// noPreview turns the preview of open changes off, so a case with a change
// folder needs no openspec CLI.
func noPreview() edit {
	return func(_ *testing.T, f *fixture) { f.config = "preview_changes = false\n" + f.config }
}

// withSources adds a [sources] table with these globs to an example that has
// none (hostres, faro).
func withSources(globs ...string) edit {
	return func(_ *testing.T, f *fixture) {
		f.config += "\n[sources]\nglobs = [\"" + strings.Join(globs, "\", \"") + "\"]\n"
	}
}

func all(edits ...edit) edit {
	return func(t *testing.T, f *fixture) {
		for _, e := range edits {
			e(t, f)
		}
	}
}

const (
	hostresSpecPath = "openspec/specs/sessions/spec.md"
	faroSpecPath    = "openspec/specs/demo/spec.md"
	status          = "docs/status.md"
)

// proposal is a change proposal `openspec validate --strict` accepts.
const proposal = "# Change: grow\n\n## Why\nThe capability needs one more behaviour, so the preview has a delta to archive and measure.\n\n" +
	"## What Changes\n- Adds one requirement to the capability.\n"

// statusWithLines is a valid status of n lines or more.
func statusWithLines(n int) string {
	return "# status\n\n## State\n" + strings.Repeat("- x\n", n) + "\n## Not verified\n- on a host\n"
}

// requirementOf returns a requirement text of exactly n characters, many of
// them two bytes long, so bytes and characters differ.
func requirementOf(n int) string {
	head := "The broker SHALL keep "
	return head + strings.Repeat("é", n-len([]rune(head))-1) + "."
}

// entryOf returns head padded with "é" to exactly n characters (runes), so
// bytes and characters differ; head may hold continuation lines.
func entryOf(head string, n int) string {
	return head + strings.Repeat("é", n-len([]rune(head)))
}

// entryBudget adds a key to [budgets] of any example (all set
// decisions_bytes = 5000).
func entryBudget(key string) edit {
	return cfg("decisions_bytes = 5000", "decisions_bytes = 5000\n"+key)
}

type ruleCase struct {
	name      string
	fixture   func(*testing.T) fixture
	edit      edit
	after     func(t *testing.T, root string) // work-tree changes after the commit
	rule      string
	loc, text string
	absent    []string // rules that must not report anything
}

func ruleCases() []ruleCase {
	untrack := func(name string) func(*testing.T, string) {
		return func(t *testing.T, root string) { git(t, root, "rm", "-q", "--cached", name) }
	}
	mkdir := func(name string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, filepath.FromSlash(name)), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	h, fa, m := hostresLike, faroLike, monorepo
	return []ruleCase{
		// R1 required files
		{name: "status missing", fixture: h, edit: del(status), rule: "R1", loc: status},
		{name: "untracked decisions", fixture: h, after: untrack("openspec/decisions.md"), rule: "R1", loc: "openspec/decisions.md"},
		{name: "openspec config missing", fixture: fa, edit: del("openspec/config.yaml"), rule: "R1", loc: "openspec/config.yaml"},
		{name: "module status missing", fixture: m, edit: del("engine/docs/status.md"), rule: "R1", loc: "engine/docs/status.md"},
		{name: "module CLAUDE.md missing", fixture: m, edit: del("studio/CLAUDE.md"), rule: "R1", loc: "studio/CLAUDE.md"},
		{name: "nested module AGENTS.md missing", fixture: m, edit: del("studio/ui/AGENTS.md"), rule: "R1", loc: "studio/ui/AGENTS.md"},

		// R2 CLAUDE.md imports AGENTS.md
		{name: "CLAUDE.md prose", fixture: fa, edit: set("CLAUDE.md", "Read AGENTS.md\n"), rule: "R2", loc: "CLAUDE.md"},
		{name: "module CLAUDE.md imports the root", fixture: m, edit: set("studio/CLAUDE.md", "@../AGENTS.md\n"), rule: "R2", loc: "studio/CLAUDE.md"},

		// R3 Markdown allowlist
		{name: "plan file", fixture: h, edit: set("plan/brief.md", "# brief\n"), rule: "R3", loc: "plan/brief.md"},
		{name: "nested README", fixture: fa, edit: set("contracts/README.md", "# c\n"), rule: "R3", loc: "contracts/README.md"},
		{name: "module README", fixture: m, edit: set("engine/README.md", "# engine\n"), rule: "R3", loc: "engine/README.md"},
		{name: "note in a change folder", fixture: m, edit: all(noPreview(), set("openspec/changes/grow/proposal.md", proposal),
			set("openspec/changes/grow/notes.md", "# notes\n")), rule: "R3", loc: "openspec/changes/grow/notes.md"},

		// R4 retired paths
		{name: "ADR file", fixture: fa, edit: set("docs/decisions/0001-x.md", "# x\n"), rule: "R4", loc: "docs/decisions", absent: []string{"R3"}},
		{name: "repo skill", fixture: h, edit: set(".agents/skills/x/SKILL.md", "# x\n"), rule: "R4", loc: ".agents/skills", absent: []string{"R3"}},
		{name: "untracked skills directory", fixture: h, after: mkdir(".claude/skills"), rule: "R4", loc: ".claude/skills"},
		{name: "untracked old spec", fixture: h, after: func(t *testing.T, root string) {
			writeFiles(t, root, map[string]string{"docs/SPEC.md": "# old\n"})
		}, rule: "R4", loc: "docs/SPEC.md"},
		{name: "module repo skill", fixture: m, edit: set("engine/.agents/skills/x/SKILL.md", "# x\n"), rule: "R4", loc: "engine/.agents/skills",
			absent: []string{"R3"}},
		{name: "module ADR file", fixture: m, edit: set("engine/docs/decisions/0001-x.md", "# x\n"), rule: "R4", loc: "engine/docs/decisions",
			absent: []string{"R3"}},
		{name: "module old spec", fixture: m, edit: set("studio/docs/SPEC.md", "# old\n"), rule: "R4", loc: "studio/docs/SPEC.md", absent: []string{"R3"}},

		// R5 OpenSpec config
		{name: "comment-only config", fixture: h, edit: set("openspec/config.yaml", "# comment only\n\n"), rule: "R5", loc: "openspec/config.yaml"},

		// R6 no change archive
		{name: "tracked archive", fixture: fa, edit: all(noPreview(), set("openspec/changes/archive/2026-01-01-x/proposal.md", proposal)),
			rule: "R6", loc: "openspec/changes/archive"},
		{name: "untracked archive", fixture: h, after: mkdir("openspec/changes/archive"), rule: "R6", loc: "openspec/changes/archive"},

		// R7 doc budgets
		{name: "AGENTS.md bytes", fixture: h, edit: set("AGENTS.md", "# hostres\n"+strings.Repeat("x", 5990)+"\n"), rule: "R7", loc: "AGENTS.md", text: "6001"},
		{name: "AGENTS.md lines", fixture: h, edit: set("AGENTS.md", strings.Repeat("x\n", 101)), rule: "R7", loc: "AGENTS.md", text: "101"},
		{name: "README lines", fixture: h, edit: set("README.md", strings.Repeat("x\n", 31)), rule: "R7", loc: "README.md", text: "31"},
		{name: "status lines", fixture: fa, edit: set(status, statusWithLines(150)), rule: "R7", loc: status},
		{name: "status bytes", fixture: fa, edit: repl(status, "- go\n", "- "+strings.Repeat("a", 17000)+"\n"), rule: "R7", loc: status},
		{name: "decisions bytes", fixture: fa, edit: add("openspec/decisions.md", strings.Repeat("y", 5000)), rule: "R7", loc: "openspec/decisions.md"},
		{name: "decisions entry one over", fixture: fa, edit: all(entryBudget("decisions_entry_chars = 80"),
			add("openspec/decisions.md", entryOf("- **Long.** ", 81)+"\n")), rule: "R7", loc: "openspec/decisions.md:5", text: `entry "Long" is 81 characters, budget 80`},
		{name: "decisions entry over by its continuation", fixture: fa, edit: all(entryBudget("decisions_entry_chars = 80"),
			add("openspec/decisions.md", entryOf("- **Wrapped.** first line\n  ", 81)+"\n")), rule: "R7", loc: "openspec/decisions.md:5", text: `"Wrapped" is 81`},
		{name: "numbered status item one over", fixture: fa, edit: all(entryBudget("status_entry_chars = 60"), add(status, entryOf("12. ", 61)+"\n")),
			rule: "R7", loc: status + ":11", text: "entry is 61 characters, budget 60"},
		{name: "module status entry one over", fixture: m, edit: all(entryBudget("status_entry_chars = 60"), add("engine/docs/status.md", entryOf("- ", 61)+"\n")),
			rule: "R7", loc: "engine/docs/status.md:11", text: "61 characters"},
		{name: "acceptance README lines", fixture: fa, edit: add("acceptance/step1/README.md", strings.Repeat("x\n", 60)),
			rule: "R7", loc: "acceptance/step1/README.md"},
		{name: "module AGENTS.md over its own budget", fixture: m, edit: set("engine/AGENTS.md", "# engine\n"+strings.Repeat("x", 4500)+"\n"),
			rule: "R7", loc: "engine/AGENTS.md"},
		{name: "module status over the root budget", fixture: m, edit: set("studio/docs/status.md", statusWithLines(150)),
			rule: "R7", loc: "studio/docs/status.md"},

		// R8 spec budgets (the total is a warning by default: warnings_test.go)
		{name: "specs total configured as an error", fixture: fa, edit: all(cfg("specs_total_bytes = 92000", "specs_total_bytes = 92000\nspecs_total_severity = \"error\""),
			repl(faroSpecPath, "A demo capability.", "A demo capability. "+strings.Repeat("z", 92000))), rule: "R8", loc: "openspec/specs"},
		{name: "module specs", fixture: m, edit: repl("openspec/specs/engine/render/spec.md", "What the engine module does.",
			"What the engine module does. "+strings.Repeat("z ", 21000)), rule: "R8", loc: "openspec/specs/engine"},

		// R9 spec layout
		{name: "no spec", fixture: h, edit: del(hostresSpecPath), rule: "R9", loc: "openspec/specs"},
		{name: "spec too deep", fixture: h, edit: set("openspec/specs/sessions/extra/spec.md", hostresSpec), rule: "R9",
			loc: "openspec/specs/sessions/extra/spec.md", absent: []string{"R3"}},
		{name: "spec outside a module", fixture: m, edit: set("openspec/specs/render/spec.md",
			spec("render", "Renders.", "Frames", "The engine SHALL render.", "One")), rule: "R9", loc: "openspec/specs/render/spec.md"},
		{name: "spec in the module directory", fixture: m, edit: set("openspec/specs/engine/spec.md",
			spec("engine", "Renders.", "Frames", "The engine SHALL render.", "One")), rule: "R9", loc: "openspec/specs/engine/spec.md"},
		{name: "spec of no module", fixture: m, edit: set("openspec/specs/ghost/x/spec.md",
			spec("x", "Haunts.", "Boo", "The ghost SHALL haunt.", "One")), rule: "R9", loc: "openspec/specs/ghost/x/spec.md"},
		{name: "delta outside a module", fixture: m, edit: all(noPreview(), set("openspec/changes/grow/proposal.md", proposal),
			set("openspec/changes/grow/specs/render/spec.md", "## ADDED Requirements\n\n### Requirement: Notes\nThe engine SHALL keep notes.\n\n#### Scenario: Kept\n- **WHEN** a note is written\n- **THEN** it is kept\n")),
			rule: "R9", loc: "openspec/changes/grow/specs/render/spec.md"},

		// R10 spec shape
		{name: "missing purpose", fixture: h, edit: repl(hostresSpecPath, "## Purpose\nAuthenticates tenant sessions and preserves single-writer state transitions.\n\n", ""),
			rule: "R10", loc: hostresSpecPath},
		{name: "empty purpose", fixture: h, edit: repl(hostresSpecPath, "Authenticates tenant sessions and preserves single-writer state transitions.\n", ""),
			rule: "R10", loc: hostresSpecPath},
		{name: "purpose after requirements", fixture: h, edit: set(hostresSpecPath, "# Sessions\n\n## Requirements\n\n"+
			"### Requirement: Single writer (FR-1, NFR-2, INV-1)\nThe broker SHALL serialize writes.\n\n#### Scenario: S-1 x\n- **WHEN** a\n- **THEN** b\n\n## Purpose\nLate.\n"),
			rule: "R10", loc: hostresSpecPath},
		{name: "no SHALL", fixture: h, edit: repl(hostresSpecPath, "The broker SHALL authenticate", "The broker authenticates"), rule: "R10", loc: hostresSpecPath + ":8"},
		{name: "no scenario", fixture: h, edit: add(hostresSpecPath, "\n### Requirement: Lonely\nIt SHALL stay alone.\n"), rule: "R10", loc: hostresSpecPath},
		{name: "no WHEN", fixture: h, edit: repl(hostresSpecPath, "- **WHEN** the client opens it again\n", ""), rule: "R10", loc: hostresSpecPath},
		{name: "THEN before WHEN", fixture: h, edit: repl(hostresSpecPath, "- **WHEN** the client opens it again\n- **THEN** the broker returns the same session",
			"- **THEN** the broker returns the same session\n- **WHEN** the client opens it again"), rule: "R10", loc: hostresSpecPath},
		{name: "other heading under requirements", fixture: h, edit: add(hostresSpecPath, "\n### Notes\n"), rule: "R10", loc: hostresSpecPath},

		// R11 no TBD
		{name: "TBD purpose", fixture: h, edit: repl(hostresSpecPath, "Authenticates tenant sessions and preserves single-writer state transitions.", "TBD"),
			rule: "R11", loc: hostresSpecPath + ":4"},
		{name: "TBD points at the tracker, not a status section", fixture: h, edit: repl(hostresSpecPath,
			"Authenticates tenant sessions and preserves single-writer state transitions.", "TBD"), rule: "R11", loc: hostresSpecPath + ":4", text: "tracker"},
		{name: "tbd in a scenario", fixture: fa, edit: repl(faroSpecPath, "- **THEN** it is static", "- **THEN** it is static, tbd"), rule: "R11", loc: faroSpecPath + ":21"},

		// R12 requirement length
		{name: "501 characters", fixture: h, edit: repl(hostresSpecPath, "The broker SHALL authenticate every session and serialize all mutations through one writer.", requirementOf(501)),
			rule: "R12", loc: hostresSpecPath + ":8", text: "501"},

		// R13 status sections: exactly State, Not verified; work lists belong in the tracker
		{name: "extra section", fixture: h, edit: set(status, "# s\n## State\n## Now\n## Not verified\n"), rule: "R13", loc: status},
		{name: "subsection", fixture: h, edit: set(status, "# s\n## State\n### Step 5\n## Not verified\n"), rule: "R13", loc: status},
		{name: "sections out of order", fixture: fa, edit: set(status, "# s\n## Not verified\n- on a host\n## State\n- go\n"), rule: "R13", loc: status},
		{name: "missing State", fixture: h, edit: set(status, "# s\n## Not verified\n- on a host\n"), rule: "R13", loc: status, text: "State"},
		{name: "missing Not verified", fixture: fa, edit: set(status, "# s\n## State\n- go\n"), rule: "R13", loc: status, text: "Not verified"},
		{name: "Next section", fixture: h, edit: set(status, "# s\n## State\n- go\n## Next\n- ship it\n## Not verified\n- on a host\n"),
			rule: "R13", loc: status, text: "tracker"},
		{name: "Known defects section", fixture: fa, edit: set(status, "# s\n## State\n- go\n## Known defects\n- a race\n## Not verified\n- on a host\n"),
			rule: "R13", loc: status, text: "tracker"},
		{name: "v1 status shape", fixture: h, edit: set(status, "# s\n## Next\n- go\n## Known defects\nNone.\n## Not verified\n- on a host\n"),
			rule: "R13", loc: status, text: "tracker"},
		{name: "module Next section", fixture: m, edit: set("engine/docs/status.md", "# s\n## State\n- go\n## Next\n- ship it\n## Not verified\n- on a host\n"),
			rule: "R13", loc: "engine/docs/status.md", text: "tracker"},
		{name: "nested module Known defects section", fixture: m, edit: set("studio/ui/docs/status.md", "# s\n## State\n- go\n## Known defects\n- a race\n## Not verified\n"),
			rule: "R13", loc: "studio/ui/docs/status.md", text: "tracker"},
		{name: "module missing State", fixture: m, edit: set("bridge/docs/status.md", "# s\n## Not verified\n- on a host\n"),
			rule: "R13", loc: "bridge/docs/status.md", text: "State"},
		{name: "module sections out of order", fixture: m, edit: set("engine/docs/status.md", "# s\n## Not verified\n## State\n"),
			rule: "R13", loc: "engine/docs/status.md"},
		{name: "module subsection", fixture: m, edit: set("contracts/docs/status.md", "# s\n## State\n### Schemas\n## Not verified\n"),
			rule: "R13", loc: "contracts/docs/status.md"},

		// R14 status never names a change folder
		{name: "status names a change", fixture: fa, edit: add(status, "- done in openspec/changes/grow-notes\n"), rule: "R14", loc: status + ":11"},
		{name: "module status names a change", fixture: m, edit: add("bridge/docs/status.md", "- see openspec/changes/jobs-retry\n"),
			rule: "R14", loc: "bridge/docs/status.md:11"},

		// R15 preserved ids
		{name: "preserved id lost", fixture: fa, edit: repl(faroSpecPath, "Static binary (NFR-2)", "Static binary"), rule: "R15", loc: "openspec/specs", text: "NFR-2"},
		{name: "preserved id kept and obsolete", fixture: fa, edit: repl("openspec/decisions.md", "FR-2 (gone)", "FR-2, FR-1 (gone)"),
			rule: "R15", loc: "openspec/specs", text: "FR-1"},

		// R16 backticked paths
		{name: "dangling path", fixture: h, edit: set("AGENTS.md", "Read `docs/ARCHITECTURE.md` first.\n"), rule: "R16", loc: "AGENTS.md:1"},
		{name: "dangling line reference", fixture: fa, edit: add(status, "- `engine/gone.go:12`\n"), rule: "R16", loc: status + ":11"},
		{name: "dangling module path", fixture: m, edit: add("engine/AGENTS.md", "Old: `engine/gone.py`.\n"), rule: "R16", loc: "engine/AGENTS.md:4"},
		{name: "retired path without warn_retired_in", fixture: h, edit: add("acceptance/step1/README.md", "Rules: `.agents/skills/x/SKILL.md`.\n"),
			rule: "R16", loc: "acceptance/step1/README.md:3"},

		// R17 links
		{name: "dangling link", fixture: h, edit: set("README.md", "See [arch](docs/ARCHITECTURE.md#x).\n"), rule: "R17", loc: "README.md:1"},
		{name: "local fragment", fixture: h, edit: add("README.md", "See [below](#usage).\n"), rule: "R17", loc: "README.md:3"},
		{name: "fragment in another file", fixture: m, edit: add("README.md", "See [w](openspec/specs/shared/wire/spec.md#nope).\n"), rule: "R17", loc: "README.md:3"},
		{name: "split reference definition", fixture: h, edit: add("README.md", "See [arch].\n\n[arch]:\n  docs/A.md\n"), rule: "R17", loc: "README.md:5"},

		// R18 fences
		{name: "unclosed fence", fixture: h, edit: add("README.md", "```\nnever closed\n"), rule: "R18", loc: "README.md:3"},

		// R19 ids
		{name: "undefined requirement", fixture: fa, edit: add(status, "- FR-77 on a host\n"), rule: "R19", loc: status, text: "FR-77"},
		{name: "undefined scenario", fixture: fa, edit: add(status, "- G-1b on a host\n"), rule: "R19", loc: status, text: "G-1b"},
		{name: "undefined invariant in Go", fixture: fa, edit: set("engine/x.go", "package engine\n\n// Holds the permit first (INV-9).\n"),
			rule: "R19", loc: "engine/x.go", text: "INV-9"},
		{name: "undefined ADR", fixture: fa, edit: add("README.md", "See ADR 0042.\n"), rule: "R19", loc: "README.md", text: "ADR 0042"},
		{name: "retired decision id", fixture: fa, edit: add(status, "- per D-109\n"), rule: "R19", loc: status, text: "D-109"},
		{name: "retired ADR series", fixture: fa, edit: add("README.md", "See ADR-0006.\n"), rule: "R19", loc: "README.md", text: "ADR-0006"},
		{name: "requirement defined twice", fixture: fa, edit: set("openspec/specs/other/spec.md",
			spec("other", "Another.", "Writer again (FR-1)", "It SHALL write.", "Again (step1: TestWriter)")), rule: "R19", text: "FR-1"},
		{name: "scenario defined twice", fixture: fa, edit: repl(faroSpecPath, "#### Scenario: Build", "#### Scenario: G-1a build"), rule: "R19", text: "G-1a"},
		{name: "retired ADR in hostres", fixture: h, edit: add("README.md", "See ADR 0001.\n"), rule: "R19", loc: "README.md", text: "ADR 0001"},
		{name: "retired ADR in a hostres comment", fixture: h, edit: set("daemon/x.go", "package daemon\n\n// See ADR 0001.\n"),
			rule: "R19", loc: "daemon/x.go", text: "ADR 0001"},
		{name: "undefined hostres scenario", fixture: h, edit: add(status, "- S-4 on a host\n"), rule: "R19", loc: status, text: "S-4"},
		{name: "undefined invariant in a TypeScript source", fixture: m, edit: set("studio/ui/src/api.ts", "export const retries = 3;\n// Bounded retries (INV-9).\n"),
			rule: "R19", loc: "studio/ui/src/api.ts:2", text: "INV-9"},
		{name: "undefined ADR in a Python source", fixture: m, edit: set("engine/engine/queue.py", "QUEUE = []\n# See ADR 0042.\n"),
			rule: "R19", loc: "engine/engine/queue.py:2", text: "ADR 0042"},
		{name: "retired id in a source", fixture: fa, edit: all(withSources("**/*.py"), set("engine/tool.py", "# per D-109\n")),
			rule: "R19", loc: "engine/tool.py:1", text: "D-109"},
		{name: "a foreign ADR in the decision log defines no local ADR", fixture: m, edit: all(
			add("openspec/decisions.md", "- **Uploads.** HQ ADR 0004 owns the upload queue.\n"),
			set("studio/src/upload.ts", "// Upload limits (ADR 0004).\nexport const limit = 1;\n")),
			rule: "R19", loc: "studio/src/upload.ts:1", text: "ADR 0004"},
		{name: "Markdown matched by sources.globs keeps its scenario ids", fixture: fa, edit: all(withSources("**/*.md"), add(status, "- G-1b on a host\n")),
			rule: "R19", loc: status, text: "G-1b"},

		// R21 Go comments
		{name: "comment doc path", fixture: fa, edit: set("engine/x.go", "package engine\n\n// See docs/SPEC.md.\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "comment requirement", fixture: fa, edit: set("engine/x.go", "package engine\n\n// Implements FR-1.\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "comment ADR series", fixture: fa, edit: set("engine/x.go", "package engine\n\n// Per ADR-0006.\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "comment defect id", fixture: fa, edit: set("engine/x.go", "package engine\n\n/* Guard against the race (K-87). */\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "comment kfix", fixture: fa, edit: set("engine/x.go", "package engine\n\n// Closed in kfix7.\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "comment round", fixture: fa, edit: set("engine/x.go", "package engine\n\n// Fixed in Round 3.\n"), rule: "R21", loc: "engine/x.go:3"},
		{name: "process id in a hostres test", fixture: h, edit: set("daemon/x_test.go", "package daemon\n\n// Workaround for K-23.\n"),
			rule: "R21", loc: "daemon/x_test.go:3"},

		// R22 invariants cited by runnable tests
		{name: "uncovered invariant", fixture: fa, edit: repl(faroSpecPath, "One writer (INV-1, FR-1)", "One writer (INV-1, INV-2, FR-1)"),
			rule: "R22", loc: "openspec/specs", text: "INV-2"},
		{name: "invariant only in a helper", fixture: fa, edit: set("acceptance/step1/a_test.go",
			"package step1\n\nimport \"testing\"\n\n// INV-1\nfunc helper() {}\n\nfunc TestWriter(t *testing.T) { t.Log() }\n"), rule: "R22", text: "INV-1"},
		{name: "test with an empty body", fixture: fa, edit: set("acceptance/step1/a_test.go",
			"package step1\n\nimport \"testing\"\n\n// INV-1\nfunc TestWriter(t *testing.T) {}\n"), rule: "R22", text: "INV-1"},
		{name: "test the gate never builds", fixture: fa, edit: repl("acceptance/step1/a_test.go", "package step1", "//go:build ignore\n\npackage step1"),
			rule: "R22", text: "INV-1"},
		{name: "not a runnable test", fixture: h, edit: set("acceptance/step1/a_test.go",
			"package step1\n\nimport \"testing\"\n\n// INV-1\nfunc Testimony(t *testing.T) { t.Log() }\n"), rule: "R22", text: "INV-1"},

		// R23 named tests
		{name: "scenario names a missing test", fixture: fa, edit: repl(faroSpecPath, "Build (step1: TestWriter)", "Build (step1: TestGhost)"),
			rule: "R23", loc: faroSpecPath + ":19", text: "TestGhost"},
		{name: "scenario names a test of another package", fixture: fa, edit: repl(faroSpecPath, "Build (step1: TestWriter)", "Build (step2: TestWriter)"),
			rule: "R23", loc: faroSpecPath + ":19"},
		{name: "status names a missing test", fixture: fa, edit: add(status, "- proven by TestGhost\n"), rule: "R23", loc: status + ":11"},

		// R24 sources name no retired path
		{name: "Python test reads the old spec", fixture: m, edit: set("studio/tests/test_spec.py",
			"from pathlib import Path\n\nSPEC = Path(__file__).parents[2] / \"docs/SPEC.md\"\n"), rule: "R24", loc: "studio/tests/test_spec.py:3", text: "docs/SPEC.md"},
		{name: "nested module source names repo skills", fixture: m, edit: set("studio/ui/src/skills.ts", "const dir = \"../.agents/skills/brand\";\n"),
			rule: "R24", loc: "studio/ui/src/skills.ts:1", text: ".agents/skills"},
		{name: "shell lists a module's ADR files", fixture: m, edit: set("scripts/adr.sh", "#!/bin/sh\nls engine/docs/decisions/\n"),
			rule: "R24", loc: "scripts/adr.sh:2", text: "docs/decisions"},
		{name: "absolute path to the skills link", fixture: m, edit: set("engine/tools/sync.mjs", "export const skills = '/srv/video-studio/.claude/skills';\n"),
			rule: "R24", loc: "engine/tools/sync.mjs:1", text: ".claude/skills"},
		{name: "Go source while the Go rules are off", fixture: h, edit: all(cfg("enabled = true", "enabled = false"), withSources("**/*.go")),
			rule: "R24", loc: "daemon/writer.go:4", text: "docs/SPEC.md"},
	}
}

func TestRules(t *testing.T) {
	for _, c := range ruleCases() {
		t.Run(c.rule+" "+c.name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t).clone()
			if c.edit != nil {
				c.edit(t, &f)
			}
			root := f.build(t)
			if c.after != nil {
				c.after(t, root)
			}
			r := doccheck(t, root)
			wantError(t, r, c.rule, c.loc, c.text)
			for _, rule := range c.absent {
				if r.rules()[rule] {
					t.Errorf("want no %s finding, got %s", rule, r)
				}
			}
		})
	}
}

// Every rule but the preview (preview_test.go) has a failing case above. R25
// only warns (warnings_test.go).
func TestEveryRuleHasAFailingCase(t *testing.T) {
	seen := map[string]bool{"R20": true}
	for _, c := range ruleCases() {
		seen[c.rule] = true
	}
	for i := 1; i <= 24; i++ {
		if id := "R" + strconv.Itoa(i); !seen[id] {
			t.Errorf("%s has no failing case", id)
		}
	}
}

// Valid input the rules must keep accepting.
func TestValidFormsPass(t *testing.T) {
	h, fa, m := hostresLike, faroLike, monorepo
	for _, c := range []struct {
		name    string
		fixture func(*testing.T) fixture
		edit    edit
	}{
		{"CLAUDE.md without a trailing newline", h, set("CLAUDE.md", "@AGENTS.md")},
		{"requirement of exactly 500 characters", h, repl(hostresSpecPath,
			"The broker SHALL authenticate every session and serialize all mutations through one writer.", requirementOf(500))},
		{"decisions entry of exactly the budget", fa, all(entryBudget("decisions_entry_chars = 80"), add("openspec/decisions.md", entryOf("- **Long.** ", 80)+"\n"))},
		{"continued entry of exactly the budget, then the next entry", fa, all(entryBudget("decisions_entry_chars = 80"),
			add("openspec/decisions.md", entryOf("- **Wrapped.** first line\n\n  ", 80)+"\n\n- **Next.** Short.\n"))},
		{"numbered status item of exactly the budget", fa, all(entryBudget("status_entry_chars = 60"), add(status, entryOf("12. ", 60)+"\n"))},
		{"long entries without entry budgets", fa, all(add("openspec/decisions.md", entryOf("- **Long.** ", 2000)+"\n"), add(status, entryOf("1. ", 2000)+"\n"))},
		{"status of State and Not verified only, in prose", h, set(status, "# status\n\nThe broker as it runs today.\n\n## State\nOne writer serves every tenant.\n\n## Not verified\nNothing yet.\n")},
		{"work-list headings inside a fence in a status", fa, repl(status, "- go\n", "- go\n\n```\n## Next\n## Known defects\n### Step 5\n```\n")},
		{"State and Not verified in every module status", m, func(t *testing.T, f *fixture) {
			for _, mod := range monorepoModules {
				f.files[mod.path+"/docs/status.md"] = "# " + mod.path + "\n\n## State\n- " + mod.path + " works.\n\n## Not verified\n- on a host\n"
			}
		}},
		{"MUST instead of SHALL", h, repl(hostresSpecPath, "The broker SHALL authenticate", "The broker MUST authenticate")},
		{"TBD inside a fence", h, add(hostresSpecPath, "\n```\nTBD\n```\n")},
		{"letter after a hostres id", h, add(status, "- S-1a on a host\n")},
		{"test names unchecked in hostres", h, add(status, "- proven by TestGhost\n")},
		{"build-tagged test proves an invariant in hostres", h, repl("acceptance/step1/a_test.go", "package step1", "//go:build realproc\n\npackage step1")},
		{"path resolved by its tail", fa, all(set("ui/static/x.js", "x\n"), add(faroSpecPath, "\nServed from `static/x.js`.\n"))},
		{"sibling id", fa, add(status, "- needs hostres FR-77 and hostres S-3\n")},
		{"captured test data is not scanned", fa, set("engine/testdata/result.json", "{\"text\": \"FR-61 and FR-63\"}\n")},
		{"vendored contract is not scanned", fa, set("contracts/hostres/wire.json", "{\"text\": \"INV-40\"}\n")},
		{"obsolete id cited", fa, add(status, "- FR-2 stays retired\n")},
		{"allowed comment ids", fa, set("engine/x.go", "package engine\n\n// Enforces INV-1 and ADR 0001 (G-1a, X-1) in around 2 ms (round-trip).\n")},
		{"process ids in a test file", fa, set("engine/x_test.go", "package engine\n\n// Regression for K-87, kfix7 round 2, AC-3.\n")},
		{"process ids under a test directory", fa, set("acceptance/step1/helper.go", "package step1\n\n// Regression for K-87.\n")},
		{"wildcard and subtest names", fa, add(status, "- TestWri* and `TestWriter/fast` on a host\n")},
		{"aliased testing import", fa, set("acceptance/step1/a_test.go", "package step1\n\nimport tt \"testing\"\n\n// INV-1\nfunc TestWriter(t *tt.T) { t.Log() }\n")},
		{"open change delta defines its ids", fa, all(noPreview(), set("openspec/changes/grow/proposal.md", proposal),
			set("openspec/changes/grow/specs/demo/spec.md", "## ADDED Requirements\n\n### Requirement: Notes (FR-200)\nFaro SHALL keep notes.\n\n"+
				"#### Scenario: Notes (step1: TestWriter)\n- **WHEN** a note is written\n- **THEN** it is kept\n"),
			add(status, "- FR-200 next\n"))},
		{"module without a spec budget", m, repl("openspec/specs/bridge/jobs/spec.md", "What the bridge module does.",
			"What the bridge module does. "+strings.Repeat("z ", 22000))},
		{"ignored path", m, add("AGENTS.md", "Scratch plans live in `plan/next.md`, never tracked.\n")},
		{"Go rules off and Go not a source", m, set("bridge/tool.go", "package tool\n\n// See docs/SPEC.md, FR-77, K-1.\n")},
		{"foreign ADRs in Markdown and sources", m, all(add(status, "- HQ ADR 0004 limits uploads\n"),
			set("studio/ui/src/upload.ts", "// shuffler ADR 0006 and HQ ADR 0004 decide; video-engine ADR 0009 sized it.\nexport const limit = 1;\n"))},
		{"foreign ADR in faro", fa, add(status, "- per hostres ADR 0007\n")},
		{"names that only resemble a retired path", m, set("engine/engine/paths.py",
			"A = \"mydocs/SPEC.md\"\nB = \"docs/SPEC.mdx\"\nC = \"docs/decisions.md\"\nD = \"docs/status.md\"\n")},
		{"skipped source", m, set("engine/tests/testdata/legacy.py", "SPEC = 'docs/SPEC.md'  # INV-99\n")},
		{"scenario ids are not checked in sources", fa, all(withSources("**/*.py"), set("engine/tool.py", "# G-9 and X-4 are row labels.\n"))},
		{"Go belongs to R21 and the config is never a source", h, withSources("**/*.go", "**/*.toml")},
		{"module path with a parent: spec dir is its last element", m, func(t *testing.T, f *fixture) {
			f.config = replaceOnce(t, f.config, "path = \"bridge\"", "path = \"libs/bridge\"")
			for name, body := range f.files {
				if strings.HasPrefix(name, "bridge/") {
					delete(f.files, name)
					f.files["libs/"+name] = body
				}
			}
			f.files["AGENTS.md"] = replaceOnce(t, f.files["AGENTS.md"], "`bridge/`", "`libs/bridge/`")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t).clone()
			c.edit(t, &f)
			wantClean(t, doccheck(t, f.build(t)))
		})
	}
}

// Under references.warn_retired_in, a pointer to a retired document is a
// warning for that document's author, not a failure of this run. Markdown is
// never a source, so sources.globs matching it changes nothing (no R24).
func TestRetiredPointersInAcceptanceReadmesWarn(t *testing.T) {
	for name, globs := range map[string][]string{"without sources": nil, "with Markdown globs": {"**/*.md", "**/*"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := faroLike(t).clone()
			if globs != nil {
				withSources(globs...)(t, &f)
			}
			f.files["acceptance/step1/README.md"] += "Rules: `.agents/skills/acceptance-tests/references/step1.md`, [spec](../../docs/SPEC.md).\n"
			r := doccheck(t, f.build(t))
			if r.code != 0 || len(r.findings) != 2 ||
				!r.has("warning", "R16", "acceptance/step1/README.md:3", "") || !r.has("warning", "R17", "acceptance/step1/README.md:3", "") {
				t.Errorf("want exit 0 with an R16 and an R17 warning, got %s", r)
			}
		})
	}
}

// A module's retired paths are retired paths too: R3 leaves them to R4, and
// under warn_retired_in a pointer to one is a warning like a root one.
func TestRetiredPointersInModuleDocsWarn(t *testing.T) {
	f := monorepo(t).clone()
	f.config = replaceOnce(t, f.config, "ignore = [\"plan/**\"]", "ignore = [\"plan/**\"]\nwarn_retired_in = [\"*/AGENTS.md\"]")
	f.files["engine/AGENTS.md"] += "Old: `engine/.agents/skills/render/SKILL.md`, [spec](../engine/docs/SPEC.md).\n"
	r := doccheck(t, f.build(t))
	if r.code != 0 || len(r.findings) != 2 ||
		!r.has("warning", "R16", "engine/AGENTS.md:4", "") || !r.has("warning", "R17", "engine/AGENTS.md:4", "") {
		t.Errorf("want exit 0 with an R16 and an R17 warning, got %s", r)
	}
}

// A source's findings point at their lines, once per path or id and line: a
// Python file, which R19 scanned as a whole file before [sources], is not
// reported twice, and neither is a path or id named twice on one line.
func TestSourceFindingsAreLinesOnce(t *testing.T) {
	f := monorepo(t).clone()
	f.files["bridge/bridge/legacy.py"] = "SPEC = ROOT / \"docs/SPEC.md\"  # INV-404; was /old/docs/SPEC.md, INV-404 too\n\n" +
		"SKILLS = ROOT / \".claude/skills\"  # ADR 0042\n"
	r := doccheck(t, f.build(t))
	const src = "bridge/bridge/legacy.py"
	if r.code != 1 || len(r.findings) != 4 ||
		!r.has("error", "R24", src+":1", "docs/SPEC.md") || !r.has("error", "R19", src+":1", "INV-404") ||
		!r.has("error", "R24", src+":3", ".claude/skills") || !r.has("error", "R19", src+":3", "ADR 0042") {
		t.Errorf("want exit 1 with exactly R24 and R19 at %s:1 and at %s:3, got %s", src, src, r)
	}
}

// A file deleted from the work tree but still in the index is not part of the
// tree being checked.
func TestDeletedFileIsNotChecked(t *testing.T) {
	root := hostresLike(t).build(t)
	if err := os.Remove(filepath.Join(root, "docs", "status.md")); err != nil {
		t.Fatal(err)
	}
	wantError(t, doccheck(t, root), "R1", status, "")
}

// R13: a status's Next or Known defects section is a work list, which v2
// refuses: the error names the section and says work items belong in the
// tracker, for the root status and every module's alike.
func TestStatusWorkListsBelongInTheTracker(t *testing.T) {
	for _, section := range []string{"Next", "Known defects"} {
		for _, file := range []string{status, "engine/docs/status.md", "studio/ui/docs/status.md"} {
			t.Run(section+" in "+file, func(t *testing.T) {
				t.Parallel()
				f := monorepo(t).clone()
				f.files[file] = "# status\n\n## State\n- go\n\n## " + section + "\n- ship the importer\n\n## Not verified\n- on a host\n"
				r := doccheck(t, f.build(t))
				found := false
				for _, x := range r.findings {
					if x.match("error", "R13", file, "tracker") && strings.Contains(x.rest, section) {
						found = true
					}
					if x.rule != "R13" || !strings.HasPrefix(x.rest, file+":") {
						t.Errorf("want only R13 at %s, got %s %s %s", file, x.severity, x.rule, x.rest)
					}
				}
				if r.code != 1 || !found {
					t.Errorf("want exit 1 with an R13 error at %s naming %q and the tracker, got %s", file, section, r)
				}
			})
		}
	}
}
