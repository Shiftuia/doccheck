package main

// Findings that inform without failing the gate (v1.2): the total spec budget
// (R8) is a warning unless configured as an error, near-duplicate
// requirements (R25) are warnings, and a missing test named by a requirement
// an open change removes or modifies (R23) is a warning naming the change.
// Each behaviour runs on a single repository and on the monorepo.

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"
)

// want is one expected finding: severity, rule, location and a text the rest
// of the line contains.
type want struct{ severity, rule, loc, text string }

// wantOnly requires exit code and exactly the findings of ws, one each.
func wantOnly(t *testing.T, r result, code int, ws ...want) {
	t.Helper()
	ok := r.code == code && len(r.findings) == len(ws)
	for _, w := range ws {
		ok = ok && r.has(w.severity, w.rule, w.loc, w.text)
	}
	if !ok {
		t.Errorf("want exit %d with exactly %v, got %s", code, ws, r)
	}
}

// R8: the total budget warns by default; specs_total_severity = "error" makes
// it fail. The message asks for a review, not for cutting.
func TestSpecsTotalBudget(t *testing.T) {
	for name, c := range map[string]struct {
		fixture func(*testing.T) fixture
		budget  string
	}{
		"single repo": {faroLike, "specs_total_bytes = 92000"},
		"monorepo":    {monorepo, "specs_total_bytes = 150000"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t).clone()
			cfg(c.budget, "specs_total_bytes = 100")(t, &f)
			r := doccheck(t, f.build(t))
			wantOnly(t, r, 0, want{"warning", "R8", "openspec/specs", "budget 100"})
			for _, s := range []string{"review for duplication or stale text", "do not cut context to fit"} {
				if !strings.Contains(r.stdout, s) {
					t.Errorf("want the R8 message to say %q, got %s", s, r)
				}
			}

			cfg("specs_total_bytes = 100", "specs_total_bytes = 100\nspecs_total_severity = \"error\"")(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 1, want{"error", "R8", "openspec/specs", "budget 100"})

			cfg("specs_total_severity = \"error\"", "specs_total_severity = \"warning\"")(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 0, want{"warning", "R8", "openspec/specs", "budget 100"})
		})
	}
}

// R7: decisions_bytes_severity and status_bytes_severity make a file total a
// warning (entries are bounded instead); the default and "error" fail.
func TestFileBytesSeverity(t *testing.T) {
	for name, c := range map[string]struct {
		fixture func(*testing.T) fixture
		key     string
		over    edit
		loc     string
	}{
		"decisions":     {faroLike, "decisions_bytes_severity", add("openspec/decisions.md", strings.Repeat("y", 5000)+"\n"), "openspec/decisions.md"},
		"status":        {faroLike, "status_bytes_severity", repl(status, "- go\n", "- "+strings.Repeat("a", 17000)+"\n"), status},
		"module status": {monorepo, "status_bytes_severity", repl("engine/docs/status.md", "- go\n", "- "+strings.Repeat("a", 12000)+"\n"), "engine/docs/status.md"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := c.fixture(t).clone()
			c.over(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 1, want{"error", "R7", c.loc, "bytes, budget"})

			entryBudget(c.key+" = \"warning\"")(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 0, want{"warning", "R7", c.loc, "bytes, budget"})

			cfg(c.key+" = \"warning\"", c.key+" = \"error\"")(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 1, want{"error", "R7", c.loc, "bytes, budget"})
		})
	}
}

// cacheEviction and previewEviction are one requirement written twice: after
// normalisation each block is 37 words (33 distinct shingles); they share 26
// shingles of 40, a Jaccard of 0.65.
const cacheEviction = `### Requirement: Frame cache eviction
The engine SHALL evict the least recently used frame from the cache when the cache exceeds its byte limit, and SHALL log every eviction with the frame key.

#### Scenario: Cache over limit
- **WHEN** a rendered frame pushes the cache past its byte limit
- **THEN** the least recently used frame is evicted and the eviction is logged with its key
`

const previewEviction = `### Requirement: Preview cache eviction
The studio MUST evict the least recently used frame from the cache when the cache exceeds its byte limit, and MUST log each eviction with the frame key.

#### Scenario: Cache over limit
- **WHEN** a rendered frame pushes the cache past its byte limit
- **THEN** the least recently used frame is evicted and the eviction is logged with its key
`

// jobRetry shares no three-word run with the eviction requirements.
const jobRetry = `### Requirement: Job retry
The bridge SHALL retry a failed job three times with exponential backoff before it marks the job as failed and notifies the operator.

#### Scenario: Third failure
- **WHEN** a job fails for the third time
- **THEN** the bridge marks it failed and sends the operator one notice
`

// shortRule is below the default min_words (9 words after normalisation).
const shortRule = "### Requirement: Quiet\nIt SHALL stay quiet at night.\n\n#### Scenario: Night\n- **WHEN** night falls\n- **THEN** it stays quiet\n"

// capSpec is a capability spec whose first requirement heading is on line 8.
func capSpec(title string, requirements ...string) string {
	return "# " + title + "\n\n## Purpose\nWhat " + title + " does.\n\n## Requirements\n\n" + strings.Join(requirements, "\n")
}

const (
	engineSpec = "openspec/specs/engine/render/spec.md"
	studioSpec = "openspec/specs/studio/editor/spec.md"
	uiSpec     = "openspec/specs/studio-ui/screens/spec.md"
)

// duplicates appends a [duplicates] table to the config.
func duplicates(body string) edit {
	return func(_ *testing.T, f *fixture) { f.config += "\n[duplicates]\n" + body }
}

// R25 on a single repository: two capabilities, a pair reported once at the
// earlier path with its score; the ignore list takes the pair in either order;
// threshold and min_words bound what is compared.
func TestNearDuplicatesSingleRepo(t *testing.T) {
	const a, b = "openspec/specs/cache/spec.md", "openspec/specs/preview/spec.md"
	pair := want{"warning", "R25", a + ":8", "~ " + b + ":8 (0.65)"}
	for _, c := range []struct {
		name string
		edit edit
		code int
		ws   []want
	}{
		{"paraphrase", nil, 0, []want{pair}},
		{"ignored pair", duplicates(`ignore = [["` + a + `:Frame cache eviction", "` + b + `:Preview cache eviction"]]` + "\n"), 0, nil},
		{"ignored pair, other order", duplicates(`ignore = [["` + b + `:Preview cache eviction", "` + a + `:Frame cache eviction"]]` + "\n"), 0, nil},
		{"ignore names another pair", duplicates(`ignore = [["` + a + `:Frame cache eviction", "` + b + `:Job retry"]]` + "\n"), 0, []want{pair}},
		{"threshold above the score", duplicates("threshold = 0.66\n"), 0, nil},
		{"blocks as long as min_words", duplicates("min_words = 37\n"), 0, []want{pair}},
		{"blocks shorter than min_words", duplicates("min_words = 38\n"), 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := hostresLike(t).clone()
			f.files[a] = capSpec("cache", cacheEviction)
			f.files[b] = capSpec("preview", previewEviction, jobRetry)
			if c.edit != nil {
				c.edit(t, &f)
			}
			wantOnly(t, doccheck(t, f.build(t)), c.code, c.ws...)
		})
	}
}

// R25 on the monorepo: requirements of different modules are compared, each
// pair once.
func TestNearDuplicatesAcrossModules(t *testing.T) {
	ab := want{"warning", "R25", engineSpec + ":15", "~ " + studioSpec + ":15 (0.65)"}
	for _, c := range []struct {
		name string
		edit edit
		ws   []want
	}{
		{"paraphrase in two modules", all(add(engineSpec, "\n"+cacheEviction), add(studioSpec, "\n"+previewEviction)), []want{ab}},
		{"three copies, three pairs", all(add(engineSpec, "\n"+cacheEviction), add(studioSpec, "\n"+previewEviction), add(uiSpec, "\n"+cacheEviction)),
			// A pair's first block is the one whose path sorts first, byte-wise: studio-ui before studio/.
			[]want{ab, {"warning", "R25", engineSpec + ":15", "~ " + uiSpec + ":15 (1.00)"}, {"warning", "R25", uiSpec + ":15", "~ " + studioSpec + ":15 (0.65)"}}},
		{"ignored pair", all(add(engineSpec, "\n"+cacheEviction), add(studioSpec, "\n"+previewEviction),
			duplicates(`ignore = [["`+engineSpec+`:Frame cache eviction", "`+studioSpec+`:Preview cache eviction"]]`+"\n")), nil},
		{"unrelated requirements", all(add(engineSpec, "\n"+cacheEviction), add("openspec/specs/bridge/jobs/spec.md", "\n"+jobRetry)), nil},
		{"identical short requirements", all(add(engineSpec, "\n"+shortRule), add(studioSpec, "\n"+shortRule)), nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := monorepo(t).clone()
			c.edit(t, &f)
			wantOnly(t, doccheck(t, f.build(t)), 0, c.ws...)
		})
	}
}

// R25 compares every pair: on 1,000 requirements the whole run stays under
// a second (the best of three runs, so a busy host does not fail it) and
// reports exactly the planted copies.
func TestNearDuplicatesScale(t *testing.T) {
	const caps, perCap, copies = 50, 20, 5
	f := hostresLike(t).clone()
	cfg("specs_total_bytes = 56000", "specs_total_bytes = 0")(t, &f)
	rng := rand.New(rand.NewPCG(25, 1000))
	word := func() string {
		const cons, vows = "bdfgklmnprstvz", "aeiou"
		var b []byte
		for range 3 {
			b = append(b, cons[rng.IntN(len(cons))], vows[rng.IntN(len(vows))])
		}
		return string(b)
	}
	words := func(n int) string {
		ws := make([]string, n)
		for i := range ws {
			ws[i] = word()
		}
		return strings.Join(ws, " ")
	}
	block := func() string {
		return "### Requirement: " + words(2) + "\nThe service SHALL " + words(30) + ".\n\n#### Scenario: Case\n- **WHEN** " + words(8) + "\n- **THEN** " + words(8) + "\n"
	}
	blocks := make([][]string, caps)
	for c := range blocks {
		for range perCap {
			blocks[c] = append(blocks[c], block())
		}
	}
	var ws []want
	last := caps - 1
	for p := range copies { // the last capability's first requirements copy the first requirement of others
		blocks[last][p] = blocks[p][0]
		// Each block is six lines, plus the blank line capSpec puts between blocks.
		ws = append(ws, want{"warning", "R25", capPath(p) + ":8", "~ " + capPath(last) + ":" + strconv.Itoa(8+7*p) + " (1.00)"})
	}
	for c, bs := range blocks {
		f.files[capPath(c)] = capSpec("cap", bs...)
	}
	root := f.build(t)

	best := time.Duration(1<<63 - 1)
	for range 3 {
		start := time.Now()
		r := doccheck(t, root)
		best = min(best, time.Since(start))
		wantOnly(t, r, 0, ws...)
	}
	if best > time.Second {
		t.Errorf("doccheck on %d requirements took %v at best, want under 1s", caps*perCap, best)
	}
}

func capPath(c int) string { return "openspec/specs/cap-" + strconv.Itoa(100+c) + "/spec.md" }

// faroStatic is faro's static-binary requirement as a change modifies it.
const faroStatic = "## MODIFIED Requirements\n\n### Requirement: Static binary (NFR-2)\nFaro SHALL build statically, without cgo.\n\n" +
	"#### Scenario: Build (step1: TestWriter)\n- **WHEN** it is built\n- **THEN** it is static\n"

// change adds an open change folder with the standard proposal and one delta.
func change(id, deltaPath, delta string) edit {
	return all(set("openspec/changes/"+id+"/proposal.md", proposal), set("openspec/changes/"+id+"/specs/"+deltaPath+"/spec.md", delta))
}

// R23 on a single repository: a test named inside a requirement an open change
// removes or modifies may be gone already (a warning naming the change); one
// named by an untouched requirement may not.
func TestMissingTestOfAChangedRequirement(t *testing.T) {
	gone := repl(faroSpecPath, "Build (step1: TestWriter)", "Build (step1: TestStatic)")
	warn := func(id string) want { return want{"warning", "R23", faroSpecPath + ":19", id} }
	for _, c := range []struct {
		name string
		edit edit
		code int
		ws   []want
	}{
		{"removed", all(gone, change("drop-static", "demo", removedStatic)), 0, []want{warn("drop-static")}},
		{"modified", all(gone, change("rework-static", "demo", faroStatic)), 0, []want{warn("rework-static")}},
		{"another requirement modified", all(gone, change("rework-writer", "demo", strings.Replace(faroStatic,
			"Static binary (NFR-2)\nFaro SHALL build statically, without cgo.", "One writer (INV-1, FR-1)\nThe engine SHALL be the only writer, always.", 1))),
			1, []want{{"error", "R23", faroSpecPath + ":19", "TestStatic"}}},
		{"touched and untouched requirements", all(gone, repl(faroSpecPath, "single writer (step1: TestWriter)", "single writer (step1: TestGhost)"),
			change("drop-static", "demo", removedStatic)),
			1, []want{{"error", "R23", faroSpecPath + ":11", "TestGhost"}, warn("drop-static")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			f := faroLike(t).clone()
			all(noPreview(), c.edit)(t, &f)
			r := doccheck(t, f.build(t))
			wantOnly(t, r, c.code, c.ws...)
			if c.code == 0 && !strings.Contains(r.stdout, "TestStatic") {
				t.Errorf("want the warning to name the missing test, got %s", r)
			}
		})
	}
}

// R23 on the monorepo: the change touches the engine's requirement "Works";
// the studio's requirement of the same name is another capability's and
// stays an error.
func TestMissingTestOfAChangedRequirementInAModule(t *testing.T) {
	f := monorepo(t).clone()
	f.config += "\n[go_comments]\nenabled = true\ninvariant_prefix = \"\"\ntest_names = true\n"
	all(noPreview(),
		repl(engineSpec, "#### Scenario: Asked", "#### Scenario: Asked (TestGone)"),
		repl(studioSpec, "#### Scenario: Asked", "#### Scenario: Asked (TestGone)"),
		change("rework-render", "engine/render", "## MODIFIED Requirements\n\n### Requirement: Works\nThe engine module SHALL do its work, faster.\n\n"+
			"#### Scenario: Asked\n- **WHEN** it is asked\n- **THEN** it answers\n"))(t, &f)
	wantOnly(t, doccheck(t, f.build(t)), 1,
		want{"warning", "R23", engineSpec + ":11", "rework-render"}, want{"error", "R23", studioSpec + ":11", "TestGone"})
}
