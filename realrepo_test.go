package main

// faro and hostres at their current checkout pass with their example config
// of docs/config.md: the shared tool keeps both repositories' rules as they
// are today. The checkouts are read only; the test skips when one is absent.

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
			conf := filepath.Join(t.TempDir(), "doccheck.toml")
			if err := os.WriteFile(conf, []byte(example(t, name)), 0o644); err != nil {
				t.Fatal(err)
			}
			r := doccheck(t, dir, "-config", conf)
			if r.code != 0 {
				t.Errorf("%s must pass with its example config, got %s", name, r)
			}
			for _, f := range r.findings {
				if f.severity == "error" {
					t.Errorf("error finding: %s %s", f.rule, f.rest)
				}
			}
		})
	}
}
