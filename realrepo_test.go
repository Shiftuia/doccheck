package main

// faro and hostres at their current checkout pass with their config: the
// shared tool keeps both repositories' rules as they are today. A repository
// that tracks its own doccheck.toml runs with it, as its gate does (its
// budgets move with its specs); one without runs with its example of
// docs/config.md. The checkouts are read only; the test skips when one is
// absent. v2 changed R13 (a status holds State and Not verified only), so a
// checkout still on the v1 status shape is reported, not failed: R13 findings
// are logged until the repository migrates; every other error still fails.

import (
	"os"
	"path/filepath"
	"testing"
)

// siblingRepos are the checkouts this test reads; DOCCHECK_FARO and
// DOCCHECK_HOSTRES override the defaults.
func siblingRepos() map[string]string {
	home, _ := os.UserHomeDir()
	out := map[string]string{
		"faro":    filepath.Join(home, "dev", "faro"),
		"hostres": filepath.Join(home, "dev", "hostres"),
	}
	if d := os.Getenv("DOCCHECK_FARO"); d != "" {
		out["faro"] = d
	}
	if d := os.Getenv("DOCCHECK_HOSTRES"); d != "" {
		out["hostres"] = d
	}
	return out
}

func TestRealRepositoriesPass(t *testing.T) {
	for name, dir := range siblingRepos() {
		t.Run(name, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(dir, "openspec")); err != nil {
				t.Skipf("skipped: no %s checkout with openspec/ at %s (set DOCCHECK_%s)", name, dir, map[string]string{"faro": "FARO", "hostres": "HOSTRES"}[name])
			}
			var args []string
			if _, err := os.Stat(filepath.Join(dir, "doccheck.toml")); err != nil {
				conf := filepath.Join(t.TempDir(), "doccheck.toml")
				if err := os.WriteFile(conf, []byte(example(t, name)), 0o644); err != nil {
					t.Fatal(err)
				}
				args = []string{"-config", conf}
			}
			r := doccheck(t, dir, args...)
			if r.code == 2 {
				t.Errorf("%s must run with its config, got %s", name, r)
			}
			for _, f := range r.findings {
				switch {
				case f.severity == "error" && f.rule == "R13":
					t.Logf("not migrated to the v2 status shape: %s %s", f.rule, f.rest)
				case f.severity == "error":
					t.Errorf("error finding: %s %s", f.rule, f.rest)
				}
			}
		})
	}
}
