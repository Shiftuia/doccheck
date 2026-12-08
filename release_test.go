package main

// v2 is a breaking release (R13: a status holds State and Not verified only),
// so it ships as Go major version 2: `go run github.com/Shiftuia/doccheck@v2.x`
// only resolves when the module path ends in /v2. The README runs that path,
// states the new R13 and tells a pinned repository how to migrate.

import (
	"os"
	"strings"
	"testing"
)

const modulePathV2 = "github.com/Shiftuia/doccheck/v2"

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestModuleIsMajorVersionTwo(t *testing.T) {
	for _, l := range strings.Split(readFile(t, "go.mod"), "\n") {
		if p, ok := strings.CutPrefix(strings.TrimSpace(l), "module "); ok {
			if strings.TrimSpace(p) != modulePathV2 {
				t.Errorf("go.mod module %q, want %q (a v2.0.0 tag needs the /v2 path)", strings.TrimSpace(p), modulePathV2)
			}
			return
		}
	}
	t.Fatal("go.mod has no module line")
}

func TestReadmeRunsAndDocumentsV2(t *testing.T) {
	readme := readFile(t, "README.md")
	if !strings.Contains(readme, modulePathV2+"@") {
		t.Errorf("README runs no %s@<tag>", modulePathV2)
	}
	if strings.Contains(readme, "github.com/Shiftuia/doccheck@") {
		t.Errorf("README still runs the v1 module path github.com/Shiftuia/doccheck@")
	}
	row := ""
	for _, l := range strings.Split(readme, "\n") {
		if strings.HasPrefix(l, "| R13 |") {
			row = l
		}
	}
	if !strings.Contains(row, "State") || !strings.Contains(row, "Not verified") || strings.Contains(row, "Known defects") ||
		!strings.Contains(row, "tracker") {
		t.Errorf("README R13 row must state the sections State and Not verified and send work items to the tracker, got %q", row)
	}
	// The migration note may live in the README or a CHANGELOG.md beside it.
	notes := readme
	if b, err := os.ReadFile("CHANGELOG.md"); err == nil {
		notes += string(b)
	}
	for _, want := range []string{"v2.0.0", "migrat", "tracker", "State"} {
		if !strings.Contains(notes, want) {
			t.Errorf("README/CHANGELOG.md: no v2 migration note naming %q", want)
		}
	}
}
