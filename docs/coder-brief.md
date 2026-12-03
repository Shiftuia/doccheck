# Coder brief: doccheck v1.1

You write the production code of `github.com/Shiftuia/doccheck` (branch `v1.1`) so that plain `make check` is green. The tests, the config contract (`docs/config.md`) and the rule list (`README.md`) are written and fixed. Your job is the implementation behind them. v1.0 (R1–R23) is done and reviewed. Change it only where a v1.1 item below needs a change.

## What v1.1 adds (all off by default; a v1.0 config behaves exactly as before)
1. **`[sources]`** (`docs/config.md`, keys and the Sources section): `sources.globs` and `sources.skip`. The sources are the tracked files that match `globs`, minus `skip`, minus the config file itself (the one `run` resolved, as for R19), minus every `.md` file (round 2, item 7), minus every `.go` file while `go_comments.enabled` is true. Unknown keys and wrong types exit 2 like every other table.
2. **R24: sources name no retired path.** Scan each source's whole text (no per-language lexer) for every retired location: each `retired` path at the root and under every module path. Use the existing `retiredLocations` helper, which R3, R4 and `stale` already share. Report a hit only when it is a path token, as `docs/config.md` defines it. Report `error R24 <file>:<line>: ...`, and name the path in the message.
3. **R19 over sources.** Scan each source's whole text for requirement prefixes, `ADR NNNN` (per `ids.adr`) and `ids.retired_prefixes`, but never for scenario prefixes. Report each finding at `<file>:<line>`, once per id and line. Today a `.py`, `.sh`, `.json`, ... file is already scanned as a whole file, with `<file>` locations. When such a file is a source, it is scanned once, as a source, so no file-level duplicate remains. A file that is not a source keeps its v1.0 scan and location exactly. `ids.skip` still removes a file from R19 altogether.
4. **Foreign ADRs.** `ids.sibling_qualifiers` also applies to `ADR NNNN`, in every citing file (Markdown, Go comments, whole-text files, sources) and in both `adr` modes: with `"HQ "`, `HQ ADR 0004` is not checked. Today only `ids.CitationsOf` filters qualifiers. `ids.ADRCitations` has no offsets, so it cannot.

## Round 2 (review fixes; v1.1 above is implemented, change only what these need)
5. **A qualified ADR in the decision log defines nothing.** `gatherDefinitions` (`check.go`, the `ids.ADRCitations(text, nil)` call on `openspec/decisions.md`) passes `cfg.IDs.SiblingQualifiers`: a decision line naming only `HQ ADR 0004` does not define a local `ADR 0004`, so a bare `ADR 0004` elsewhere is an R19 error. Pinned by `TestRules` "a foreign ADR in the decision log defines no local ADR".
6. **R24 reports once per path and line.** A line naming `docs/SPEC.md` twice is one finding (deduplicate on line and path, in `checkSourcePaths` or `sources.Hits`). R19 over sources already reports once per id and line. Pinned by `TestSourceFindingsAreLinesOnce` (line 1 now names `docs/SPEC.md` and `INV-404` twice each; still exactly four findings).
7. **Markdown is never a source.** `sourceSet` drops every `.md` file whatever `sources.globs` matches, as it drops `.go` under `go_comments`. Markdown keeps its v1.0 R19 scan (scenario prefixes, the R3 `allowed` filter, `file` locations) and gets no R24; retired pointers stay R16/R17's, warnings under `references.warn_retired_in`. Pinned by `TestRules` "Markdown matched by sources.globs keeps its scenario ids" and `TestRetiredPointersInAcceptanceReadmesWarn/with_Markdown_globs` (`**/*.md` and `**/*`).
Docs-only in round 2 (no code needed): example (3) gains the `"video-engine "` qualifier (the valid form "foreign ADRs in Markdown and sources" cites `video-engine ADR 0009`), and the Examples sentence of `docs/config.md` now says the real repositories run with their own tracked config.

## Tests that pin it
- `fixture_test.go`: the `monorepo` fixture is built from the new example (3). It has five modules with `studio/ui` nested in `studio` (the current code already accepts nested modules; keep it that way), `[ids]` with `INV-`, `adr = "decisions"` and qualifiers, and `[sources]`. Its sources cite a defined invariant, a decision's ADR, `HQ` and `shuffler` ADRs, and `openspec/decisions.md`. `TestFixturesPass/monorepo` is the passing monorepo case. Every monorepo-based test is red today only because `[sources]` is an unknown key.
- `rules_test.go` `TestRules`: the R24 cases (Python, nested-module TypeScript, a shell script naming a module's retired path, an absolute path in `.mjs`, a Go source while `go_comments` is off) and the R19 source cases (TypeScript invariant, Python ADR at its line, a retired id in a faro source). `TestEveryRuleHasAFailingCase` now covers R1–R24.
- `rules_test.go` `TestValidFormsPass`: foreign ADRs in Markdown and sources (monorepo, faro). Names that only resemble a retired path (`mydocs/SPEC.md`, `docs/SPEC.mdx`, `docs/decisions.md`). A source under `sources.skip`. Scenario ids in a source. hostres with `globs = ["**/*.go", "**/*.toml"]` while `go_comments` is on (Go is R21's, and the config is never a source).
- `rules_test.go` `TestSourceFindingsAreLinesOnce`: exactly four findings for a two-line Python source, R24 and R19 on each line, with no file-level duplicate.
- `config_test.go` `TestConfigErrors`: an unknown key in `[sources]`, and `sources.skip` that is not a list.
- `realrepo_test.go`: faro and hostres run with their own tracked `doccheck.toml` (faro now has one, with a larger spec budget than the example), or with their example when they have none.

## Packages (suggested; keep them small and stdlib-only)
- `internal/config`: `Sources{Globs, Skip []string}` and `parseSources`, same style as `parseReferences`.
- `internal/ids`: `ADR NNNN` citations with offsets, so `FilterSibling` can drop qualified ones. Use one function for every caller, so Markdown, Go comments and sources cannot disagree. A per-line view of citations (line numbers from offsets) serves R19 over sources.
- A small path-token scanner, for example `internal/sources` (`Hits(text string, paths []string) []Hit{Line, Path}`), used by R24. Pure string scanning: `strings.Index`, byte checks.
- Root package: the source set is computed once per run and used by R24 and R19, for example in `check_sources.go`. `Check` calls R24 when `sources.globs` is non-empty, and R19's citation scan takes the source set.

## Behaviour beyond the tables
- Messages: R24 names the retired path, and R19 names the id (`INV-9`, `ADR 0042`, `D-109`), as before.
- R24 and R19 over sources run on the work tree only. The preview (R20) is unchanged.
- Without `[sources]`, the output for hostres, faro and the v1.0 fixtures is identical to v1.0's. The one exception is item 4: an `ADR NNNN` right after a configured qualifier is no longer reported.

## Must not
- Edit or add tests (`*_test.go`), `testdata/`, `docs/config.md`, `docs/coder-brief.md`, or `README.md` outside the rule table. If a pinned test or the contract looks wrong, stop and report it with the failing output instead of working around it.
- Use `regexp` anywhere (lint fails on it), `time.Sleep`, or any dependency other than the standard library and `github.com/BurntSushi/toml`.
- Run claude, codex, gemini, agy or any other agent CLI (the `openspec` CLI is fine). Open `.env`, `~/dev/services/_secrets` or any secrets file. Write to `/home/shiftuia/dev/faro`, `/home/shiftuia/dev/hostres` or `/home/shiftuia/dev/video/video-studio`.

## Done when
Plain `make check` (gofmt, vet, golangci-lint, `go test -count=1 ./...`) is green on this host, with `openspec` on `PATH` and the faro and hostres checkouts present, so no preview or real-repository test skips. The gate runs it three times. Production size stays about the size of the tests (tests are capped at twice production). Commit in small steps with clear messages and push to `origin/v1.1`.
