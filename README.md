# doccheck

Documentation layout checker for OpenSpec repos: one tool, configured per repository by `doccheck.toml` ([contract and examples](docs/config.md)), replacing the copies in faro and hostres (`tools/doccheck`, `scripts/openspec-preview.sh`).

## Run

v2.0.0 is a breaking release ([CHANGELOG.md](CHANGELOG.md) says how a repository migrates).

```sh
GOPRIVATE='github.com/Shiftuia/*' go run github.com/Shiftuia/doccheck/v2@<tag>                   # check, then preview every open change
GOPRIVATE='github.com/Shiftuia/*' go run github.com/Shiftuia/doccheck/v2@<tag> preview <change-id>
```

Flags: `-C <dir>` (repository root, default `.`), `-config <file>` (default `<dir>/doccheck.toml`). The files checked are those of the git index that exist on disk, so stage a new document first. Each finding is one line on stdout, `<error|warning> <rule> <location>: <message>`, where location is `path` or `path:line`; a finding from a preview ends with `(preview <change-id>)`. Exit 0: no error (warnings allowed); 1: at least one error; 2: usage, config or environment error (no `doccheck.toml`, unknown key, not a git repository, unknown change, `openspec` CLI missing when a preview is due). Previews need the `openspec` CLI on `PATH` and run in a temporary copy (`$TMPDIR`); the repository is never written.

## Rules

| Id | What | Why | Location |
|---|---|---|---|
| R1 | Required files are tracked: root `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/status.md`, `openspec/config.yaml`, `openspec/decisions.md`; per module `AGENTS.md`, `CLAUDE.md`, `docs/status.md`. | Agents load these on every task; an untracked one is missing in every other checkout. | the missing path |
| R2 | Every tracked `CLAUDE.md` contains exactly `@AGENTS.md` (R1 requires the root and module ones). | One source for agent instructions, whatever the agent CLI reads. | the `CLAUDE.md` |
| R3 | No Markdown outside the layout and `markdown_allow`. | Stray notes, plans and nested READMEs become a second, stale truth. | the file |
| R4 | No `retired` path (root or module), tracked or on disk. | Old homes (SPEC, ADR files, repo skills) restate behaviour and drift; agent tooling loads them even untracked. | the retired path |
| R5 | `openspec/config.yaml` has content other than comments. | The OpenSpec context must exist for the CLI and for agents. | `openspec/config.yaml` |
| R6 | No `openspec/changes/archive`, tracked or on disk. | An archived change is deleted when it merges; git keeps history. | `openspec/changes/archive` |
| R7 | Byte and line budgets per doc kind (`AGENTS.md`, `README.md`, status, decisions), per module and per `budgets.paths` glob; with `budgets.decisions_entry_chars` / `status_entry_chars`, characters per top-level list entry (with its indented continuation lines) of the decisions and every status file. | Agent-facing docs are read on every task; budgets keep them short. | the file; `file:line` of the entry |
| R8 | Spec byte budgets: all specs together (a warning unless `budgets.specs_total_severity = "error"`), and per module. | Specs are the one description of behaviour and must stay readable; volume is reviewed for duplication and stale text, never cut to fit. | `openspec/specs` (total), `openspec/specs/<spec_dir>` (module) |
| R9 | Capability specs and change deltas sit at the layout's paths (single repo, or module and `shared`); at least one spec exists. | One `openspec/` root the CLI can archive and validate. | the file, or `openspec/specs` |
| R10 | Spec shape: `## Purpose` (not empty) before `## Requirements`; each `### Requirement:` has SHALL or MUST text and at least one `#### Scenario:` with a `- **WHEN**` bullet before a `- **THEN**` bullet. | The shape `openspec validate --strict` and readers rely on. | `spec.md:line` |
| R11 | No `TBD` word (any case) in a spec outside code fences. | A placeholder is not behaviour; open items go to the tracker. | `spec.md:line` |
| R12 | A requirement's text (between its heading and its first scenario) is at most `requirement_chars` characters. | OpenSpec's strict limit; detail belongs in scenarios. | `spec.md:line` of the heading |
| R13 | Every status file has exactly the sections State and Not verified, in that order, and no `###` subsection; a work-list section (`Next`, a defects list) is an error. | Status describes the current state and what is not verified; work items (defects, debt, next steps) belong in the tracker. | the status file |
| R14 | A status file never names `openspec/changes/`. | Change folders vanish at archive; status names the result. | `status.md:line` |
| R15 | With `preserved_ids`: every id defined at the baseline ref appears exactly once across requirement headings and the obsolete-ids line of the decisions. | Ids of the replaced spec are cited by code and tests; none may be lost or doubled. | `openspec/specs` |
| R16 | A backticked repo path in a checked Markdown file resolves to a tracked file or directory: equal, relative to the document, or a tracked path ending in `/` + path; `references.ignore` skips. Under `warn_retired_in`, a retired target is a warning. | Docs that point at files that are gone mislead the next agent. | `file.md:line` |
| R17 | Link targets exist, fragments match a heading, and a link destination or reference definition stays on the line it opens. | Same as R16 for links. | `file.md:line` |
| R18 | Every code fence closes. | An unclosed fence hides the rest of the document from every other rule. | `file.md:line` of the opening fence |
| R19 | With `ids`: every cited id is defined (requirement or scenario heading, `**AND**` bullet, obsolete ids, `ADR NNNN` per `ids.adr`), defined once, and no retired prefix is cited in Markdown or a source. An id or `ADR NNNN` right after an `ids.sibling_qualifiers` string (`HQ ADR 0004`) is another repository's: it is not checked, and in `openspec/decisions.md` it defines nothing. With `[sources]`, each source is scanned as whole text for requirement prefixes, `ADR NNNN` and retired prefixes. | Stable ids are how code, tests and docs point at behaviour. | the citing file; `file:line` in a source |
| R20 | Preview: a change archives (`openspec archive -y <id>`) and validates (`openspec validate --all --strict --no-interactive`) in a temporary copy, and R8–R12 and R15 hold on the result. | A change that would break the specs fails at the proposal, before code. | `openspec/changes/<id>` (CLI failure), else as the rule |
| R21 | With `go_comments`: Go comments cite no doc path or forbidden string, no forbidden id, and no process id (`process_ids`, `kfix`, `round <n>`) outside tests when allowed there. | Comments explain why and point at stable ids, never at documents or process. | `file.go:line` |
| R22 | With `go_comments`: every invariant defined in the specs is cited in the doc comment or body of a runnable test. | An invariant no test proves is a wish. | `openspec/specs` |
| R23 | With `go_comments.test_names`: every `TestXxx` named in specs, change docs and status files is a test function, in the named package. Inside a requirement an open change removes or modifies, a warning naming the change. | A scenario must point at a test that exists. | `file.md:line` |
| R24 | With `[sources]`: no source (a tracked file matching `sources.globs`, not `sources.skip`) names a `retired` path, at the root or under a module (the set R4 checks), as a path token anywhere in its text: comments, strings and code alike; once per path and line. Markdown is never a source (R16, R17 and R19 own it), nor are Go files while `go_comments` is on (R21 owns Go). | A source that names a deleted document either cites it or reads it; both are wrong. | `file:line` |
| R25 | No two requirements under `openspec/specs/` (shared and every module) are near-duplicates: word 3-gram Jaccard score at least `duplicates.threshold`, unless the pair is in `duplicates.ignore` ([Near-duplicates](docs/config.md#near-duplicates)). | A behaviour written twice drifts apart; merge it instead. | `spec.md:line ~ spec.md:line (score)` |

Warnings: R16 and R17 under `references.warn_retired_in`; R8's total unless configured as an error; R7's decisions or status byte total with `budgets.decisions_bytes_severity` / `status_bytes_severity = "warning"`; R23 inside a requirement an open change removes or modifies; R25 always. Everything else is an error.

Entry budgets (`decisions_entry_chars`, `status_entry_chars`) with the file total as a warning (`*_bytes_severity`): a doc kept at its file budget makes every new entry trim other entries, rejected alternatives and guards included.
Bounding each entry keeps the doc short where it is read, and the warning still shows the total growing.

## Known defects

From the v1 review (accepted with known defects); none is reachable by today's consumers.
- K-2: R22 also requires a test for an `INV-` id that decisions list only as obsolete (inherited from faro).
- K-5: preview copies the working-tree `openspec/` including untracked files; a symlink under `openspec/` makes a preview exit 2.
- K-8: an unreadable tracked file reads as empty; an unparsable `_test.go` is skipped by R22/R23.
- K-9: with `invariant_gate_build`, a Go module not at the repo root counts as nested.
- K-11: the R15 baseline is per prefix, not per path, across several `preserved_ids.paths`.
- K-12, K-13: `-config` resolution exists twice (`config.Load`, `main.configRelPath`) and does not resolve symlinks; mixing a symlinked and a real path for one repo gives false R19 errors.

From the v1.2 review:
- K-14: a `duplicates.ignore` entry matches byte-exactly `<path>:` plus the trimmed requirement name, so an extra space after `:` or a later rename leaves the R25 warning with no hint, and a stale entry is silently unused.
- K-15: R23 is downgraded only inside a live capability-spec requirement an open change removes or modifies; a deleted test named in that change's own proposal, design, tasks or a REMOVED block's reason stays an error until the archive (name the test only in the spec scenario).
