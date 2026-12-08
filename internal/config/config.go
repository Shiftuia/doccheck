// Package config decodes and validates doccheck.toml, the contract of
// docs/config.md: every key is known, every value is of the right type and
// within its allowed set, and every default is applied. A problem with the
// file fails closed: the tool never guesses a default for a misspelled key.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/Shiftuia/doccheck/v2/internal/repo"
	"github.com/Shiftuia/doccheck/v2/internal/spec"
)

// PathBudget is one entry of [[budgets.paths]] (R7).
type PathBudget struct {
	Glob  string
	Bytes int
	Lines int
}

// Budgets is [budgets] (R7, R8, R12).
type Budgets struct {
	AgentsBytes            int
	AgentsLines            int
	ReadmeBytes            int
	ReadmeLines            int
	StatusBytes            int
	StatusLines            int
	DecisionsBytes         int
	StatusBytesSeverity    string // "warning" or "error"
	DecisionsBytesSeverity string // "warning" or "error"
	StatusEntryChars       int
	DecisionsEntryChars    int
	SpecsTotalBytes        int
	SpecsTotalSeverity     string // "warning" or "error"
	RequirementChars       int
	Paths                  []PathBudget
}

// Duplicates is [duplicates] (R25): near-duplicate requirements.
type Duplicates struct {
	Threshold float64
	MinWords  int
	Ignore    [][2]string
}

// References is [references] (R16, R17).
type References struct {
	Ignore        []string
	WarnRetiredIn []string
}

// Sources is [sources] (R24, and R19 over sources). Off while Globs is empty.
type Sources struct {
	Globs []string
	Skip  []string
}

// IDs is [ids] (R19).
type IDs struct {
	RequirementPrefixes []string
	ScenarioPrefixes    []string
	UniqueScenarios     bool
	LetterSuffix        bool
	ADR                 string // "off", "decisions" or "retired"
	RetiredPrefixes     []string
	Skip                []string
	SiblingQualifiers   []string
	ObsoleteMarker      string
}

// PreservedIDs is [preserved_ids] (R15). Baseline is read once, in Load, at
// Ref: every id Paths define at Ref, with one of Prefixes.
type PreservedIDs struct {
	Ref      string
	Paths    []string
	Prefixes []string
	Exclude  []string
	Baseline []string
}

// GoComments is [go_comments] (R21, R22, R23).
type GoComments struct {
	Enabled            bool
	Forbidden          []string
	ForbiddenIDs       []string
	ProcessIDs         []string
	ProcessIDsInTests  bool
	TestDirs           []string
	InvariantPrefix    string
	InvariantGateBuild bool
	TestNames          bool
}

// ModuleBudgets is [modules.budgets]: a nil pointer falls back to [budgets].
type ModuleBudgets struct {
	AgentsBytes *int
	AgentsLines *int
	StatusBytes *int
	StatusLines *int
	SpecBytes   int
}

// Module is one [[modules]] entry.
type Module struct {
	Path    string
	SpecDir string
	Budgets ModuleBudgets
}

// Config is the decoded, defaulted and validated contract of
// doccheck.toml.
type Config struct {
	Retired        []string
	MarkdownAllow  []string
	PreviewChanges bool

	Budgets      Budgets
	References   References
	IDs          IDs
	Sources      Sources
	PreservedIDs PreservedIDs
	GoComments   GoComments
	Duplicates   Duplicates
	Modules      []Module
}

// HasModules reports whether the repository is a monorepo.
func (c *Config) HasModules() bool { return len(c.Modules) > 0 }

// ValidSpecDirs returns every spec_dir a capability spec may sit under:
// "shared" plus every module's spec_dir.
func (c *Config) ValidSpecDirs() map[string]bool {
	out := map[string]bool{"shared": true}
	for _, m := range c.Modules {
		out[m.SpecDir] = true
	}
	return out
}

// ModuleOf returns the module owning a repository path (p == path, or p
// under path+"/"), if any.
func (c *Config) ModuleOf(p string) (Module, bool) {
	for _, m := range c.Modules {
		if p == m.Path || strings.HasPrefix(p, m.Path+"/") {
			return m, true
		}
	}
	return Module{}, false
}

// AgentsBudget returns the effective byte and line budgets for a module's
// AGENTS.md, falling back to the root budget.
func (c *Config) AgentsBudget(m Module) (bytes, lines int) {
	bytes, lines = c.Budgets.AgentsBytes, c.Budgets.AgentsLines
	if m.Budgets.AgentsBytes != nil {
		bytes = *m.Budgets.AgentsBytes
	}
	if m.Budgets.AgentsLines != nil {
		lines = *m.Budgets.AgentsLines
	}
	return bytes, lines
}

// StatusBudget returns the effective byte and line budgets for a module's
// docs/status.md, falling back to the root budget.
func (c *Config) StatusBudget(m Module) (bytes, lines int) {
	bytes, lines = c.Budgets.StatusBytes, c.Budgets.StatusLines
	if m.Budgets.StatusBytes != nil {
		bytes = *m.Budgets.StatusBytes
	}
	if m.Budgets.StatusLines != nil {
		lines = *m.Budgets.StatusLines
	}
	return bytes, lines
}

func defaultConfig() *Config {
	return &Config{
		Retired:        []string{"docs/SPEC.md", "docs/decisions", ".agents/skills", ".claude/skills"},
		MarkdownAllow:  nil,
		PreviewChanges: true,
		Budgets: Budgets{
			AgentsBytes:            6000,
			AgentsLines:            100,
			ReadmeBytes:            0,
			ReadmeLines:            30,
			StatusBytes:            0,
			StatusLines:            150,
			DecisionsBytes:         5000,
			StatusBytesSeverity:    "error",
			DecisionsBytesSeverity: "error",
			SpecsTotalBytes:        0,
			SpecsTotalSeverity:     "warning",
			RequirementChars:       500,
		},
		Duplicates: Duplicates{
			Threshold: 0.6,
			MinWords:  12,
		},
		IDs: IDs{
			UniqueScenarios: true,
			LetterSuffix:    true,
			ADR:             "off",
			ObsoleteMarker:  "Obsolete ids:",
		},
		GoComments: GoComments{
			Forbidden:          []string{"docs/", "SPEC", "§", "decisions.md"},
			ForbiddenIDs:       []string{"D-", "FR-", "NFR-"},
			ProcessIDs:         []string{"K-", "AC-"},
			InvariantPrefix:    "INV-",
			InvariantGateBuild: true,
		},
	}
}

// table is one decoded TOML table: a generic map doccheck walks key by key,
// so every value the contract does not consume shows up as a leftover key
// (an unknown or misspelled key) once a table's known keys are popped.
type table map[string]interface{}

func (t table) pop(key string) (interface{}, bool) {
	v, ok := t[key]
	delete(t, key)
	return v, ok
}

// unknown returns an error naming the first leftover key of t, if any.
func (t table) unknown() error {
	if len(t) == 0 {
		return nil
	}
	keys := make([]string, 0, len(t))
	for k := range t {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return fmt.Errorf("%s: unknown key", keys[0])
}

func popTable(t table, key string) (table, error) {
	v, ok := t.pop(key)
	if !ok {
		return table{}, nil
	}
	sub, ok := v.(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("%s: must be a table", key)
	}
	return table(sub), nil
}

func popTableArray(t table, key string) ([]table, error) {
	v, ok := t.pop(key)
	if !ok {
		return nil, nil
	}
	notTables := fmt.Errorf("%s: must be an array of tables", key)
	switch arr := v.(type) {
	case []map[string]interface{}: // [[key]] tables
		out := make([]table, len(arr))
		for i, m := range arr {
			out[i] = table(m)
		}
		return out, nil
	case []interface{}: // inline array, e.g. key = [{ path = "x" }]
		out := make([]table, len(arr))
		for i, e := range arr {
			m, ok := e.(map[string]interface{})
			if !ok {
				return nil, notTables
			}
			out[i] = table(m)
		}
		return out, nil
	}
	return nil, notTables
}

func popBool(t table, key string, def bool) (bool, error) {
	v, ok := t.pop(key)
	if !ok {
		return def, nil
	}
	b, ok := v.(bool)
	if !ok {
		return def, fmt.Errorf("%s: must be a bool", key)
	}
	return b, nil
}

func popString(t table, key, def string) (string, error) {
	v, ok := t.pop(key)
	if !ok {
		return def, nil
	}
	s, ok := v.(string)
	if !ok {
		return def, fmt.Errorf("%s: must be a string", key)
	}
	return s, nil
}

func popRequiredString(t table, key string) (string, error) {
	v, ok := t.pop(key)
	if !ok {
		return "", fmt.Errorf("%s: required", key)
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s: must be a string", key)
	}
	return s, nil
}

func popStringList(t table, key string) ([]string, error) {
	v, ok := t.pop(key)
	if !ok {
		return nil, nil
	}
	arr, ok := v.([]interface{})
	if !ok {
		return nil, fmt.Errorf("%s: must be a list of strings", key)
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		s, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("%s: must be a list of strings", key)
		}
		out = append(out, s)
	}
	return out, nil
}

// popInt pops an integer key, defaulting when absent and rejecting a
// negative value.
func popInt(t table, key string, def int) (int, error) {
	v, ok := t.pop(key)
	if !ok {
		return def, nil
	}
	n, ok := v.(int64)
	if !ok {
		return def, fmt.Errorf("%s: must be an integer", key)
	}
	if n < 0 {
		return def, fmt.Errorf("%s: must not be negative", key)
	}
	return int(n), nil
}

// popIntPtr is popInt for a module override: nil when the key is absent, so
// the caller can fall back to the root budget.
func popIntPtr(t table, key string) (*int, error) {
	v, ok := t.pop(key)
	if !ok {
		return nil, nil
	}
	n, ok := v.(int64)
	if !ok {
		return nil, fmt.Errorf("%s: must be an integer", key)
	}
	if n < 0 {
		return nil, fmt.Errorf("%s: must not be negative", key)
	}
	i := int(n)
	return &i, nil
}

// Parse decodes and validates doccheck.toml's content (data), without
// checking preserved_ids.ref against a repository.
func Parse(data []byte) (*Config, error) {
	var raw map[string]interface{}
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, err
	}
	root := table(raw)
	cfg := defaultConfig()

	if v, err := popStringList(root, "retired"); err != nil {
		return nil, err
	} else if v != nil {
		cfg.Retired = v
	}
	if v, err := popStringList(root, "markdown_allow"); err != nil {
		return nil, err
	} else {
		cfg.MarkdownAllow = v
	}
	if v, err := popBool(root, "preview_changes", cfg.PreviewChanges); err != nil {
		return nil, err
	} else {
		cfg.PreviewChanges = v
	}

	if err := parseBudgets(root, cfg); err != nil {
		return nil, err
	}
	if err := parseReferences(root, cfg); err != nil {
		return nil, err
	}
	if err := parseIDs(root, cfg); err != nil {
		return nil, err
	}
	if err := parseSources(root, cfg); err != nil {
		return nil, err
	}
	if err := parsePreservedIDs(root, cfg); err != nil {
		return nil, err
	}
	if err := parseGoComments(root, cfg); err != nil {
		return nil, err
	}
	if err := parseDuplicates(root, cfg); err != nil {
		return nil, err
	}
	if err := parseModules(root, cfg); err != nil {
		return nil, err
	}

	if err := root.unknown(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func parseBudgets(root table, cfg *Config) error {
	t, err := popTable(root, "budgets")
	if err != nil {
		return err
	}
	b := &cfg.Budgets
	for _, f := range []struct {
		key string
		cur *int
	}{
		{"agents_bytes", &b.AgentsBytes}, {"agents_lines", &b.AgentsLines},
		{"readme_bytes", &b.ReadmeBytes}, {"readme_lines", &b.ReadmeLines},
		{"status_bytes", &b.StatusBytes}, {"status_lines", &b.StatusLines},
		{"decisions_bytes", &b.DecisionsBytes}, {"specs_total_bytes", &b.SpecsTotalBytes},
		{"requirement_chars", &b.RequirementChars},
		{"status_entry_chars", &b.StatusEntryChars}, {"decisions_entry_chars", &b.DecisionsEntryChars},
	} {
		n, err := popInt(t, f.key, *f.cur)
		if err != nil {
			return err
		}
		*f.cur = n
	}
	for _, f := range []struct {
		key string
		cur *string
	}{
		{"specs_total_severity", &b.SpecsTotalSeverity},
		{"status_bytes_severity", &b.StatusBytesSeverity}, {"decisions_bytes_severity", &b.DecisionsBytesSeverity},
	} {
		v, err := popString(t, f.key, *f.cur)
		if err != nil {
			return err
		}
		if v != "warning" && v != "error" {
			return fmt.Errorf("%s: must be \"warning\" or \"error\", got %q", f.key, v)
		}
		*f.cur = v
	}
	paths, err := popTableArray(t, "paths")
	if err != nil {
		return err
	}
	for _, pt := range paths {
		glob, err := popRequiredString(pt, "glob")
		if err != nil {
			return err
		}
		bytes, err := popInt(pt, "bytes", 0)
		if err != nil {
			return err
		}
		lines, err := popInt(pt, "lines", 0)
		if err != nil {
			return err
		}
		if err := pt.unknown(); err != nil {
			return err
		}
		b.Paths = append(b.Paths, PathBudget{Glob: glob, Bytes: bytes, Lines: lines})
	}
	return t.unknown()
}

func parseReferences(root table, cfg *Config) error {
	t, err := popTable(root, "references")
	if err != nil {
		return err
	}
	if v, err := popStringList(t, "ignore"); err != nil {
		return err
	} else {
		cfg.References.Ignore = v
	}
	if v, err := popStringList(t, "warn_retired_in"); err != nil {
		return err
	} else {
		cfg.References.WarnRetiredIn = v
	}
	return t.unknown()
}

func parseSources(root table, cfg *Config) error {
	t, err := popTable(root, "sources")
	if err != nil {
		return err
	}
	if v, err := popStringList(t, "globs"); err != nil {
		return err
	} else {
		cfg.Sources.Globs = v
	}
	if v, err := popStringList(t, "skip"); err != nil {
		return err
	} else {
		cfg.Sources.Skip = v
	}
	return t.unknown()
}

func parseIDs(root table, cfg *Config) error {
	t, err := popTable(root, "ids")
	if err != nil {
		return err
	}
	ids := &cfg.IDs
	if v, err := popStringList(t, "requirement_prefixes"); err != nil {
		return err
	} else {
		ids.RequirementPrefixes = v
	}
	if v, err := popStringList(t, "scenario_prefixes"); err != nil {
		return err
	} else {
		ids.ScenarioPrefixes = v
	}
	if v, err := popBool(t, "unique_scenarios", ids.UniqueScenarios); err != nil {
		return err
	} else {
		ids.UniqueScenarios = v
	}
	if v, err := popBool(t, "letter_suffix", ids.LetterSuffix); err != nil {
		return err
	} else {
		ids.LetterSuffix = v
	}
	if v, err := popString(t, "adr", ids.ADR); err != nil {
		return err
	} else {
		ids.ADR = v
	}
	switch ids.ADR {
	case "off", "decisions", "retired":
	default:
		return fmt.Errorf("adr: must be \"off\", \"decisions\" or \"retired\", got %q", ids.ADR)
	}
	if v, err := popStringList(t, "retired_prefixes"); err != nil {
		return err
	} else {
		ids.RetiredPrefixes = v
	}
	if v, err := popStringList(t, "skip"); err != nil {
		return err
	} else {
		ids.Skip = v
	}
	if v, err := popStringList(t, "sibling_qualifiers"); err != nil {
		return err
	} else {
		ids.SiblingQualifiers = v
	}
	if v, err := popString(t, "obsolete_marker", ids.ObsoleteMarker); err != nil {
		return err
	} else {
		ids.ObsoleteMarker = v
	}
	return t.unknown()
}

func parsePreservedIDs(root table, cfg *Config) error {
	t, err := popTable(root, "preserved_ids")
	if err != nil {
		return err
	}
	p := &cfg.PreservedIDs
	if v, err := popString(t, "ref", ""); err != nil {
		return err
	} else {
		p.Ref = v
	}
	paths, pathsErr := popStringList(t, "paths")
	if pathsErr != nil {
		return pathsErr
	}
	prefixes, prefixesErr := popStringList(t, "prefixes")
	if prefixesErr != nil {
		return prefixesErr
	}
	if v, err := popStringList(t, "exclude"); err != nil {
		return err
	} else {
		p.Exclude = v
	}
	if err := t.unknown(); err != nil {
		return err
	}
	if p.Ref == "" {
		return nil
	}
	if len(paths) == 0 {
		return fmt.Errorf("paths: required with preserved_ids.ref")
	}
	if len(prefixes) == 0 {
		return fmt.Errorf("prefixes: required with preserved_ids.ref")
	}
	p.Paths, p.Prefixes = paths, prefixes
	return nil
}

func parseGoComments(root table, cfg *Config) error {
	t, err := popTable(root, "go_comments")
	if err != nil {
		return err
	}
	g := &cfg.GoComments
	if v, err := popBool(t, "enabled", g.Enabled); err != nil {
		return err
	} else {
		g.Enabled = v
	}
	if v, err := popStringList(t, "forbidden"); err != nil {
		return err
	} else if v != nil {
		g.Forbidden = v
	}
	if v, err := popStringList(t, "forbidden_ids"); err != nil {
		return err
	} else if v != nil {
		g.ForbiddenIDs = v
	}
	if v, err := popStringList(t, "process_ids"); err != nil {
		return err
	} else if v != nil {
		g.ProcessIDs = v
	}
	if v, err := popBool(t, "process_ids_in_tests", g.ProcessIDsInTests); err != nil {
		return err
	} else {
		g.ProcessIDsInTests = v
	}
	if v, err := popStringList(t, "test_dirs"); err != nil {
		return err
	} else {
		g.TestDirs = v
	}
	if v, err := popString(t, "invariant_prefix", g.InvariantPrefix); err != nil {
		return err
	} else {
		g.InvariantPrefix = v
	}
	if v, err := popBool(t, "invariant_gate_build", g.InvariantGateBuild); err != nil {
		return err
	} else {
		g.InvariantGateBuild = v
	}
	if v, err := popBool(t, "test_names", g.TestNames); err != nil {
		return err
	} else {
		g.TestNames = v
	}
	return t.unknown()
}

func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

// validIgnoreEntry reports whether s is "<path>:<name>" with a non-empty
// path before the first ":" and a non-empty name.
func validIgnoreEntry(s string) bool {
	p, name, ok := strings.Cut(s, ":")
	return ok && p != "" && name != ""
}

func parseDuplicates(root table, cfg *Config) error {
	t, err := popTable(root, "duplicates")
	if err != nil {
		return err
	}
	d := &cfg.Duplicates
	if v, ok := t.pop("threshold"); ok {
		f, ok := toFloat(v)
		if !ok {
			return fmt.Errorf("threshold: must be a number")
		}
		if !(f > 0 && f <= 1) {
			return fmt.Errorf("threshold: must be greater than 0 and at most 1, got %v", f)
		}
		d.Threshold = f
	}
	if v, err := popInt(t, "min_words", d.MinWords); err != nil {
		return err
	} else {
		d.MinWords = v
	}
	if v, ok := t.pop("ignore"); ok {
		arr, ok := v.([]interface{})
		if !ok {
			return fmt.Errorf("ignore: must be a list of two-string lists")
		}
		for _, e := range arr {
			pair, ok := e.([]interface{})
			if !ok || len(pair) != 2 {
				return fmt.Errorf("ignore: must be a list of two-string lists")
			}
			s0, ok0 := pair[0].(string)
			s1, ok1 := pair[1].(string)
			if !ok0 || !ok1 || !validIgnoreEntry(s0) || !validIgnoreEntry(s1) {
				return fmt.Errorf("ignore: entry must be two \"<path>:<requirement name>\" strings")
			}
			d.Ignore = append(d.Ignore, [2]string{s0, s1})
		}
	}
	return t.unknown()
}

func isValidModulePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func parseModules(root table, cfg *Config) error {
	tables, err := popTableArray(root, "modules")
	if err != nil {
		return err
	}
	seenPath := map[string]bool{}
	seenSpecDir := map[string]bool{}
	for _, mt := range tables {
		p, err := popRequiredString(mt, "path")
		if err != nil {
			return err
		}
		if !isValidModulePath(p) {
			return fmt.Errorf("path: %q leaves the repository", p)
		}
		if seenPath[p] {
			return fmt.Errorf("path: %q is not unique", p)
		}
		seenPath[p] = true

		parts := strings.Split(p, "/")
		specDir, err := popString(mt, "spec_dir", parts[len(parts)-1])
		if err != nil {
			return err
		}
		if specDir == "shared" {
			return fmt.Errorf("spec_dir: %q is reserved for shared capabilities", specDir)
		}
		if !isSlug(specDir) {
			return fmt.Errorf("spec_dir: %q is not a valid slug", specDir)
		}
		if seenSpecDir[specDir] {
			return fmt.Errorf("spec_dir: %q is not unique", specDir)
		}
		seenSpecDir[specDir] = true

		var mb ModuleBudgets
		bt, err := popTable(mt, "budgets")
		if err != nil {
			return err
		}
		if mb.AgentsBytes, err = popIntPtr(bt, "agents_bytes"); err != nil {
			return err
		}
		if mb.AgentsLines, err = popIntPtr(bt, "agents_lines"); err != nil {
			return err
		}
		if mb.StatusBytes, err = popIntPtr(bt, "status_bytes"); err != nil {
			return err
		}
		if mb.StatusLines, err = popIntPtr(bt, "status_lines"); err != nil {
			return err
		}
		if mb.SpecBytes, err = popInt(bt, "spec_bytes", 0); err != nil {
			return err
		}
		if err := bt.unknown(); err != nil {
			return err
		}
		if err := mt.unknown(); err != nil {
			return err
		}
		cfg.Modules = append(cfg.Modules, Module{Path: p, SpecDir: specDir, Budgets: mb})
	}
	return nil
}

func isSlug(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return s[0] != '-' && s[len(s)-1] != '-'
}

// Load reads and validates the config at root (configFile, resolved against
// root when relative; else "<root>/doccheck.toml"), including the
// preserved_ids.ref check against the repository at root.
func Load(root, configFile string) (*Config, error) {
	name := configFile
	if name == "" {
		name = "doccheck.toml"
	}
	full := name
	if !filepath.IsAbs(full) {
		full = filepath.Join(root, full)
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, fmt.Errorf("%s: %v", name, err)
	}
	cfg, err := Parse(data)
	if err != nil {
		return nil, err
	}
	if cfg.PreservedIDs.Ref != "" {
		if err := repo.ResolveRef(root, cfg.PreservedIDs.Ref); err != nil {
			return nil, err
		}
		if err := loadPreservedBaseline(root, cfg); err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

// loadPreservedBaseline reads every preserved_ids.paths entry at
// preserved_ids.ref once and stores the ids they define, with one of
// preserved_ids.prefixes, in cfg.PreservedIDs.Baseline. It fails closed: a
// path git cannot show at ref, or a prefix that defines no id across those
// paths, is a config error (R15 would otherwise check nothing for it).
func loadPreservedBaseline(root string, cfg *Config) error {
	p := &cfg.PreservedIDs
	var baseline []string
	for _, path := range p.Paths {
		text, err := repo.Show(root, p.Ref, path)
		if err != nil {
			return err
		}
		baseline = append(baseline, spec.BaselineIDs(text, p.Prefixes)...)
	}
	for _, prefix := range p.Prefixes {
		found := false
		for _, id := range baseline {
			if strings.HasPrefix(id, prefix) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%s: preserved_ids.prefixes entry defines no id in preserved_ids.paths at %s", prefix, p.Ref)
		}
	}
	p.Baseline = baseline
	return nil
}
