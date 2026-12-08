// Command doccheck checks the documentation layout of an OpenSpec repository
// against the rules in README.md, configured by doccheck.toml (docs/config.md).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Shiftuia/doccheck/v2/internal/config"
	"github.com/Shiftuia/doccheck/v2/internal/preview"
	"github.com/Shiftuia/doccheck/v2/internal/repo"
	"github.com/Shiftuia/doccheck/v2/internal/report"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes one doccheck invocation with args (os.Args[1:]), writes the
// findings to stdout and usage or config errors to stderr, and returns the
// exit code: 0 no error, 1 at least one error, 2 usage, config or
// environment error. It must not change the process's working directory.
func run(args []string, stdout, stderr io.Writer) int {
	fset := flag.NewFlagSet("doccheck", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	dir := fset.String("C", ".", "repository root")
	configFile := fset.String("config", "", "config file")
	if err := fset.Parse(args); err != nil {
		return fail(stderr, "doccheck: %v\n", err)
	}

	changeID, isPreview, ok := parseCommand(fset.Args())
	if !ok {
		return fail(stderr, "doccheck: usage: doccheck [-C dir] [-config file] [preview <change-id>]\n")
	}

	cfg, err := config.Load(*dir, *configFile)
	if err != nil {
		return fail(stderr, "doccheck: %v\n", err)
	}

	files, err := repo.ListFiles(*dir)
	if err != nil {
		return fail(stderr, "doccheck: %v\n", err)
	}
	r := repo.New(*dir, files)

	if isPreview {
		if !changeExists(files, changeID) {
			return fail(stderr, "doccheck: preview: no change %q under openspec/changes/\n", changeID)
		}
		if err := openspecOnPath(); err != nil {
			return fail(stderr, "doccheck: %v\n", err)
		}
		findings, err := preview.Run(*dir, changeID, cfg)
		if err != nil {
			return fail(stderr, "doccheck: %v\n", err)
		}
		return printAndExit(stdout, findings)
	}

	open := preview.OpenChanges(files)
	previewDue := cfg.PreviewChanges && len(open) > 0
	if previewDue {
		if err := openspecOnPath(); err != nil {
			return fail(stderr, "doccheck: %v\n", err)
		}
	}

	findings := Check(r, cfg, configRelPath(*dir, *configFile))
	if previewDue {
		for _, id := range open {
			f, err := preview.Run(*dir, id, cfg)
			if err != nil {
				return fail(stderr, "doccheck: %v\n", err)
			}
			findings = append(findings, f...)
		}
	}
	return printAndExit(stdout, findings)
}

// fail writes a usage, config or environment error message to stderr and
// returns exit code 2.
func fail(stderr io.Writer, format string, args ...any) int {
	_, _ = fmt.Fprintf(stderr, format, args...)
	return 2
}

func printAndExit(stdout io.Writer, findings []report.Finding) int {
	report.Print(stdout, findings)
	if report.HasError(findings) {
		return 1
	}
	return 0
}

// parseCommand validates the trailing, non-flag arguments: none (check), or
// "preview <change-id>".
func parseCommand(rest []string) (changeID string, isPreview, ok bool) {
	if len(rest) == 0 {
		return "", false, true
	}
	if len(rest) == 2 && rest[0] == "preview" {
		return rest[1], true, true
	}
	return "", false, false
}

// configRelPath is the config file's path relative to dir, slash-separated,
// the same file config.Load read: it is the tool's own configuration, never
// a document to scan for citations. However dir and configFile mix relative
// and absolute, or leave an uncleaned "./" on the name, it is resolved once
// to the clean absolute path of the file actually read, then made relative
// to the clean absolute dir, so it matches a tracked path exactly.
func configRelPath(dir, configFile string) string {
	name := configFile
	if name == "" {
		name = "doccheck.toml"
	}
	full := name
	if !filepath.IsAbs(full) {
		full = filepath.Join(dir, full)
	}
	full, err := filepath.Abs(full)
	if err != nil {
		return filepath.ToSlash(name)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return filepath.ToSlash(name)
	}
	rel, err := filepath.Rel(absDir, full)
	if err != nil {
		return filepath.ToSlash(name)
	}
	return filepath.ToSlash(rel)
}

func changeExists(files []string, id string) bool {
	prefix := "openspec/changes/" + id + "/"
	for _, f := range files {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

func openspecOnPath() error {
	if _, err := exec.LookPath("openspec"); err != nil {
		return fmt.Errorf("the openspec CLI is required on PATH for a preview (npm i -g @fission-ai/openspec)")
	}
	return nil
}
