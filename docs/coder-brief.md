# Coder brief: doccheck v1

You write the production code of `github.com/Shiftuia/doccheck` (branch `v1`) so that plain `make check` is green. The tests, the config contract and the rule list are written and fixed; your job is the implementation behind them.

## Round 2: fix exactly these
Round 1 is reviewed; the code is a faithful port with three defects. Fix these and nothing else. New and changed tests pin each fix; `make check` must be green again. Known defects the review recorded but did not ask to fix (inline-table modules, obsolete `INV-` ids under R22, change-id slugs, glob metacharacters, the faro wording of the R16/R17 warnings, `CLAUDE.md` siblings of allowed `AGENTS.md`, swallowed read errors, nested Go modules) stay as they are this round.

1. **R15 fails open on a bad baseline (blocks).** `check.go` drops a `git show <ref>:<path>` error with `continue`, the preview returns it as exit 2, and a wrong `prefixes` value silently yields an empty baseline. Fix at the root, in two parts:
   - `config.Load` reads every `preserved_ids.paths` entry at `ref` once and stores the resulting baseline ids in the returned config. Exit 2 naming the path when git cannot show it; exit 2 naming the prefix when a `prefixes` entry defines no id in those files. Nothing reads the baseline from git after the config is loaded.
   - One shared function runs R8, R10, R11, R12 and R15 over a spec set (the capability specs, the obsolete ids of `openspec/decisions.md`, the loaded baseline). It lives outside the root package and outside `internal/preview` (for example `spec.CheckSet` in `internal/spec`); the work-tree check (root package) and `preview.Run` both call it and call nothing else that produces those rules. The work-tree check's layout (R9) and the preview's walk of the archived copy only build the spec set. No function in the root package or in `internal/preview` spells `"R8"`, `"R10"`, `"R11"`, `"R12"` or `"R15"`.
   - Tests: `TestConfigErrors` (the five `preserved ids path` / `preserved prefix` cases, one of them with an open change) and `TestSpecRulesHaveOneEntryPoint` (`structure_test.go`: builds a call graph of the production source and requires exactly one function, called from both packages, through which they reach those rules).
2. **R3 also fires under a module's retired path.** `checkAllowlist` and `stale` use the root retired paths only; R4 already expands them under every module. Write one helper that returns the retired locations (each `retired` path at the root and under every module path) and use it for R3, R4 and `stale` (the `warn_retired_in` softening of R16 and R17). Tests: `TestRules` cases `R4 module repo skill`, `R4 module ADR file`, `R4 module old spec` (`absent: R3`) and `TestRetiredPointersInModuleDocsWarn`.
3. **`-config ./doccheck.toml`, or an absolute `-config` with a relative `-C`, scans the config for citations.** `configRelPath` compares uncleaned or mixed relative/absolute names. Resolve the config file once (clean absolute path of the file actually read, then its path relative to the clean absolute `-C` root) and exclude exactly that tracked file from R19. Test: `TestConfigFileIsNeverScanned`.

Must not, this round as before (see the full list below): touch `acceptance/`, `tools/`, `testdata/`, `contracts/`, any `*_test.go`, `docs/` or `README.md`; use `regexp` or SQL `LIKE`; run any agent CLI. If a pinned test looks wrong, stop and report it with the failing output.

## Read first
1. `README.md`: the run line, the report format, exit codes and the rule table R1–R23 (what, why, location of each finding).
2. `docs/config.md`: every `doccheck.toml` key, its default, the layout, the glob syntax, and the three examples (hostres, faro, a five-module monorepo). The examples are part of the contract: the tests build their fixtures with them and run them against the real repositories.
3. The tests: `fixture_test.go` (shared temp-git-repo builder and the three fixtures), `rules_test.go` (one failing case per rule plus valid forms), `preview_test.go` (R20, real `openspec` CLI), `config_test.go` (config and command line), `realrepo_test.go` (faro and hostres at their current checkout pass with their example config).
4. The two implementations this tool replaces, as reference for porting (read only): `/home/shiftuia/dev/faro/tools/doccheck/*.go`, `/home/shiftuia/dev/hostres/tools/doccheck/*.go`, and both `scripts/openspec-preview.sh`. Port the rules, keep their semantics; where they differ, the config key named in `docs/config.md` selects the behaviour (faro's or hostres's), and the example configs select each repository's own.

## Entry point (fixed by the tests)
`main.go` at the module root, package `main`, keeps `func run(args []string, stdout, stderr io.Writer) int` (args are `os.Args[1:]`). The tests call `run` in-process, in parallel, with `-C <dir>`: it must not change the process's working directory or other global state, and it reads the environment only for `PATH` and `TMPDIR` (through `exec.LookPath` and `os.MkdirTemp`). Command line: `doccheck [-C dir] [-config file] [preview <change-id>]`; anything else is exit 2.

## Packages (suggested; keep them small and stdlib-only)
- `internal/config`: decode with `BurntSushi/toml`, reject undecoded keys (`MetaData.Undecoded`), apply defaults, validate (module paths, spec dirs, ADR mode, negative budgets, `preserved_ids` requirements, and the preserved baseline read once at `ref`). Module budgets: an unset key falls back to `[budgets]`, an explicit `0` means no limit (`MetaData.IsDefined` or pointer fields).
- `internal/glob`: the glob of `docs/config.md` (`*` within a segment via `path.Match`, `**` as a whole segment for zero or more segments).
- `internal/repo`: `git -C <root> ls-files -z` (skip files missing on disk), file reads with a cache, tracked dirs, suffix index (faro's `newRepo`), `git show <ref>:<path>`.
- `internal/markdown`: fences (faro's `fenceScan`, blockquotes included), code spans, links and reference definitions (faro's split-definition errors), GitHub anchors, headings.
- `internal/spec`: layout (single repo vs modules and `shared`), Purpose and Requirements shape, requirement text, TBD.
- `internal/ids`: citations with the `letter_suffix` switch, definitions, obsolete ids, ADR modes, preserved ids at the baseline ref.
- `internal/gocheck`: Go comments (`go/scanner`), `isTestFunc` and `testingName`, gate build (`go/build` `MatchFile`, `CGO_ENABLED=0`), test names.
- `internal/preview`: copy `openspec/` (`os.CopyFS`) into `os.MkdirTemp("", "doccheck-preview-*")`, run `openspec archive -y <id>` then `openspec validate --all --strict --no-interactive` there with `OPENSPEC_TELEMETRY=0 NO_COLOR=1`, rerun R8–R12 and R15 on the copy through the shared spec-set function (round 2, item 1), delete the copy. Never write the repository.
- `internal/report` or `main.go`: collect findings, sort them (location, then rule, then message), print `<error|warning> <rule> <location>: <message>`, a preview finding ending in ` (preview <id>)`, then a one-line summary.

## Behaviour the tests pin beyond the tables
- Exit 0 with warnings only; 1 with any error; 2 for usage, config and environment errors (message on stderr naming the key, value, ref, change or `openspec`). A missing `openspec` CLI is exit 2 only when a preview is due (`preview <id>`, or a run without arguments while `preview_changes` is on and a change folder exists); check it before running anything. An unknown change id is exit 2 even without the CLI.
- Change folders are the directories under `openspec/changes/` other than `archive` that hold tracked files; each is previewed on its own copy.
- R1 reports missing required files (module `CLAUDE.md` included); R2 only the content of an existing `CLAUDE.md` (exactly `@AGENTS.md`, one trailing newline allowed). R3 is not reported for a file under a retired path (R4 owns it) or for a misplaced `spec.md` (R9 owns it).
- R4 checks each retired path at the root and under every module path, in the index and on disk (`os.Lstat`).
- R7 and R12 messages include the measured number (the tests look for `6001`, `101`, `31`, `501`). R15, R19, R22 and R23 messages include the id or test name.
- R10–R12 port faro's `checkCapabilitySpec` and `checkRequirements`; R11 is faro's (a `TBD` word, any case, anywhere outside fences).
- R16–R18 port faro's `checkReferences`, `repoPath`, `resolves`, `links`, `anchors`, `fenceScan`; `references.ignore` skips a target, and `warn_retired_in` generalizes faro's `stale`. They run on every allowed Markdown file.
- R19 ports faro's `definitions`, `citingTexts` and `checkCitations` with the `[ids]` keys: requirement prefixes are checked in Go comments and in `.md` (allowed only), `.json`, `.sql`, `.py`, `.sh`, `.yml`, `.yaml`, `.toml` and `Makefile` files; scenario prefixes in Markdown and Go comments only. Change deltas define ids without the once-only check. `letter_suffix = false` is hostres's `citations` (the id ends at the last digit, so `S-8d` cites `S-8`).
- R21 merges both `checkGoComments`; `kfix` is a token not preceded by a letter, digit or `_` and not followed by an ASCII letter; `round` is a word followed by one or more spaces or tabs and digits that end a word; both case-insensitive.
- R22 ports faro's `checkInvariantCoverage` (a test with an empty body proves nothing); `invariant_gate_build = false` counts every `_test.go`.
- R23 ports faro's `checkTestNames` over capability specs, change documents and every status file.

## Must not
- Edit or add tests (`*_test.go`), `acceptance/`, `tools/`, `testdata/`, `contracts/`, `docs/` or `README.md` (round 2: not even the rule table). If a test or an example config looks wrong, stop and report it with the failing output instead of working around it.
- Use `regexp` anywhere (lint fails on it), SQL `LIKE`, `time.Sleep`, or any dependency other than the standard library and `github.com/BurntSushi/toml`.
- Run claude, codex, gemini, agy or any other agent CLI (the `openspec` CLI is fine). Open `.env`, `~/dev/services/_secrets` or `~/.config/faro/*`. Write to `/home/shiftuia/dev/faro`, `/home/shiftuia/dev/hostres` or `/home/shiftuia/dev/video/video-studio`.

## Done when
`make check` (gofmt, vet, golangci-lint, `go test -count=1 ./...`) is green on this host, with `openspec` on `PATH` and the faro and hostres checkouts present, so no preview or real-repository test skips. Production size is about the size of the tests (the brief caps tests at twice production). Commit in small steps with clear messages and push to `origin/v1`.
