# doccheck.toml

`doccheck` reads `doccheck.toml` from the repository root (`-C <dir>`, default the current directory), or the file named by `-config <file>` (a relative name resolves against the `-C` directory). The file is required; an empty file means every default. A key the contract below does not list, a value of the wrong type, a negative budget, a value outside its allowed set, a missing required key or an invalid module (see `[[modules]]`) stops the run with exit 2 and names the key or value: the tool fails closed and never guesses a default for a misspelled key. A `preserved_ids.ref` git cannot resolve is exit 2 too, naming the ref; so is a `preserved_ids.paths` entry git cannot show at that ref (naming the path) and a `preserved_ids.prefixes` entry that defines no id in those files (naming the prefix). The baseline is read once, when the config loads, so a check with or without open changes fails the same way. The config file itself is never scanned for citations (R19), however `-C` and `-config` name it.

Globs (`markdown_allow`, `budgets.paths.glob`, `references.*`, `ids.skip`, `sources.*`) are slash-separated repository paths. `*` matches within one path segment (as `path.Match` does), `**` as a whole segment matches zero or more segments. `?`, `[...]` and `\` keep their `path.Match` meaning; avoid them, a malformed pattern matches nothing. Regular expressions are not supported anywhere.

## Keys

| Key | Type | Default | Meaning |
|---|---|---|---|
| `retired` | list of paths | `["docs/SPEC.md", "docs/decisions", ".agents/skills", ".claude/skills"]` | R4: each path, at the root and under every module path, must not be tracked or exist on disk (file, directory or symlink). |
| `markdown_allow` | list of globs | `[]` | R3: Markdown allowed beyond the fixed layout (for example `acceptance/*/README.md`). |
| `preview_changes` | bool | `true` | R20: a run without arguments also previews every folder under `openspec/changes/`. |
| `[budgets]` | table | | R7, R8, R12. `0` means no limit. |
| `budgets.agents_bytes` | int | `6000` | Every `AGENTS.md` at the root; modules fall back to it. |
| `budgets.agents_lines` | int | `100` | As above, in lines. |
| `budgets.readme_bytes` | int | `0` | Root `README.md`. |
| `budgets.readme_lines` | int | `30` | Root `README.md`. |
| `budgets.status_bytes` | int | `0` | Root `docs/status.md`; modules fall back to it. |
| `budgets.status_lines` | int | `150` | As above, in lines. |
| `budgets.decisions_bytes` | int | `5000` | `openspec/decisions.md`. |
| `budgets.status_bytes_severity`, `decisions_bytes_severity` | `"warning"`, `"error"` | `"error"` | R7: severity of the `status_bytes` (root and modules) and `decisions_bytes` findings; `"warning"` once entries are bounded below. Line budgets stay errors. |
| `budgets.status_entry_chars` | int | `0` | R7: characters (runes) of one top-level entry of every status file (root and modules): a line opening with `- ` or `<digits>. ` at column 0 and its indented continuation lines (blank lines between them included, newlines counted). An error at `file:line` of the entry, naming its first `**bold**` title and its length. |
| `budgets.decisions_entry_chars` | int | `0` | R7: the same for `openspec/decisions.md`, whose entries open with `- ` only. |
| `budgets.specs_total_bytes` | int | `0` | R8: all `spec.md` under `openspec/specs/` together, shared and every module included. |
| `budgets.specs_total_severity` | `"warning"`, `"error"` | `"warning"` | R8: severity of the `specs_total_bytes` finding, in a check and in a preview. Its message gives the total and the budget and asks to review for duplication or stale text, not to cut context to fit. `modules.budgets.spec_bytes` stays an error. |
| `budgets.requirement_chars` | int | `500` | R12: characters (runes) of one requirement's text. |
| `[[budgets.paths]]` | array of tables | `[]` | R7: extra budgets for tracked files matching `glob`. |
| `budgets.paths.glob` | glob | required | |
| `budgets.paths.bytes` | int | `0` | |
| `budgets.paths.lines` | int | `0` | |
| `[references]` | table | | R16, R17. |
| `references.ignore` | list of globs | `[]` | A backticked path or link target matching one is never checked. |
| `references.warn_retired_in` | list of globs | `[]` | In a Markdown file matching one, a missing path or link target that lies under a `retired` path is a warning, not an error (its author fixes it later). |
| `[ids]` | table | | R19. The rule is off while `requirement_prefixes` is empty; the other keys then do nothing. |
| `ids.requirement_prefixes` | list of strings | `[]` | Id prefixes defined by `### Requirement:` headings of the specs (for example `INV-`, `FR-`, `NFR-`), once across all specs. Checked in every citing file. |
| `ids.scenario_prefixes` | list of strings | `[]` | Id prefixes defined by `#### Scenario:` headings and `- **AND**` bullets of the specs (for example `S-`, `G-`, `X-`). Checked only in Markdown and Go comments. |
| `ids.unique_scenarios` | bool | `true` | A scenario id may be defined only once across all specs. |
| `ids.letter_suffix` | bool | `true` | `true`: lowercase letters right after the digits belong to the id (`G-1a` is its own id). `false`: the id ends at the last digit (`S-8d` cites `S-8`). |
| `ids.adr` | `"off"`, `"decisions"`, `"retired"` | `"off"` | `ADR NNNN` (four digits): `decisions` resolves it against the `ADR NNNN` mentions of `openspec/decisions.md` (a sibling-qualified mention, `HQ ADR 0004`, defines nothing); `retired` makes any citation an error. |
| `ids.retired_prefixes` | list of strings | `[]` | A citation with one of these prefixes in Markdown or in a source (`[sources]`) is an error (for example `D-`, `ADR-`). |
| `ids.skip` | list of globs | `[]` | Files never scanned for citations (vendored contracts, captured test data). |
| `ids.sibling_qualifiers` | list of strings | `[]` | An id or `ADR NNNN` right after one of these strings belongs to another repository and is not checked, in every citing file, and defines nothing in `openspec/decisions.md` (`"hostres "` makes `hostres FR-7` foreign, `"HQ "` makes `HQ ADR 0004` foreign). |
| `ids.obsolete_marker` | string | `"Obsolete ids:"` | The rest of a line of `openspec/decisions.md` after this marker lists obsolete ids; they resolve (R19) and count for R15. |
| `[preserved_ids]` | table | | R15. Off while `ref` is empty. |
| `preserved_ids.ref` | string | `""` | Git ref (tag or commit) of the specification the specs replaced. |
| `preserved_ids.paths` | list of paths | required with `ref` | Files read at `ref` (`git show <ref>:<path>`). An id is defined there by a line that is a bullet (`- ` or `* `, optionally indented) opening with `**<id>**`. |
| `preserved_ids.prefixes` | list of strings | required with `ref` | Which ids of those files are preserved. |
| `preserved_ids.exclude` | list of strings | `[]` | Ids defined at `ref` that were never live (reserved), so need not be preserved. |
| `[sources]` | table | | R24, and R19 over sources (see Sources). Off while `globs` is empty. |
| `sources.globs` | list of globs | `[]` | The sources: every tracked file matching one (for example `**/*.py`, `**/*.ts`), except `sources.skip`, the config file itself, every `.md` file (Markdown has its own rules), and every `.go` file while `go_comments.enabled` is true (R21 and R19's Go-comment scan own Go). |
| `sources.skip` | list of globs | `[]` | Files that are never sources (vendored code, captured test data, a legacy checker that names the retired paths on purpose). `ids.skip` still removes a file from R19 altogether. |
| `[duplicates]` | table | | R25 (see Near-duplicates). On by default; it only warns. |
| `duplicates.threshold` | number, `0 <` t `≤ 1` | `0.6` | A pair of requirements whose Jaccard score is at least this is reported. |
| `duplicates.min_words` | int | `12` | A requirement with fewer words (after normalisation) is never compared. |
| `duplicates.ignore` | list of pairs | `[]` | Pairs accepted as intentional: `[["<path>:<requirement name>", "<path>:<requirement name>"]]`, in either order. The path is the spec's, the name the text after `### Requirement:`, trimmed; the path ends at the first `:`. An entry that is not two such strings exits 2 naming `ignore`. |
| `[go_comments]` | table | | R21, R22, R23. Go-specific, off by default. |
| `go_comments.enabled` | bool | `false` | |
| `go_comments.forbidden` | list of strings | `["docs/", "SPEC", "§", "decisions.md"]` | R21: a Go comment containing one of these substrings is an error. |
| `go_comments.forbidden_ids` | list of strings | `["D-", "FR-", "NFR-"]` | R21: a Go comment citing an id with one of these prefixes is an error. |
| `go_comments.process_ids` | list of strings | `["K-", "AC-"]` | R21: process ids, plus the `kfix` token and `round <n>`, banned in Go comments. |
| `go_comments.process_ids_in_tests` | bool | `false` | `true`: process ids are allowed in test files (`_test.go`, or any `.go` under `test_dirs`). |
| `go_comments.test_dirs` | list of paths | `[]` | Directories whose `.go` files count as test files for `process_ids_in_tests`. |
| `go_comments.invariant_prefix` | string | `"INV-"` | R22: every id with this prefix defined by a requirement heading must be cited in the doc comment or body of a runnable test. `""` turns R22 off. |
| `go_comments.invariant_gate_build` | bool | `true` | R22: only test files `go test ./...` would compile count (default build tags, `CGO_ENABLED=0`, not under `testdata`, `_` or `.` directories or a nested module). `false`: every `_test.go` counts. |
| `go_comments.test_names` | bool | `false` | R23: every `TestXxx` named in a spec, a change document or a status file must be a test function of the repository (a trailing `*` is a prefix; in a scenario heading's `(pkg: TestA; pkg2: TestB)` list the test must live in a directory ending in `pkg`). A finding inside a requirement of `openspec/specs/<path>/spec.md` that an open change removes or modifies (the same name under `## REMOVED Requirements` or `## MODIFIED Requirements` of `openspec/changes/<id>/specs/<path>/spec.md`) is a warning naming the change, since its test may already be gone. |
| `[[modules]]` | array of tables | `[]` | Present: the repository is a monorepo (see Layout). |
| `modules.path` | path | required | Module directory, relative, slash-separated, no `.` or `..` segment, unique. A module may sit inside another (`studio/ui` inside `studio`): each has its own required documents, budgets, retired paths and `spec_dir`. |
| `modules.spec_dir` | slug | last element of `path` | Directory under `openspec/specs/` holding the module's capabilities. Unique, never `shared`. |
| `[modules.budgets]` | table | | Unset keys fall back to `[budgets]`; an explicit `0` means no limit. |
| `modules.budgets.agents_bytes`, `agents_lines`, `status_bytes`, `status_lines` | int | root value | The module's `AGENTS.md` and `docs/status.md`. |
| `modules.budgets.spec_bytes` | int | `0` | R8: all `spec.md` under `openspec/specs/<spec_dir>/` together. |

## Layout

Always required at the root (R1): `AGENTS.md`, `CLAUDE.md`, `README.md`, `docs/status.md`, `openspec/config.yaml`, `openspec/decisions.md`. Required in every module: `<path>/AGENTS.md`, `<path>/CLAUDE.md`, `<path>/docs/status.md`. A required file counts only when it is in the git index and on disk.

Markdown allowed (R3): the files above, every `CLAUDE.md` next to an allowed `AGENTS.md`, the capability specs, the change documents (`openspec/changes/<id>/proposal.md`, `design.md`, `tasks.md` and delta specs) and `markdown_allow`. A `spec.md` under `openspec/specs/` or `openspec/changes/<id>/specs/` in the wrong place is an R9 error, not R3; a file under a retired path, at the root or under a module, is R4 only.

Capability specs (R9): without modules, `openspec/specs/<capability>/spec.md`. With modules, `openspec/specs/<spec_dir>/<capability>/spec.md` or `openspec/specs/shared/<capability>/spec.md`. A change's delta repeats the path under `openspec/changes/<id>/specs/`. Capability and spec dir names are slugs (`a-z`, `0-9`, `-`, not at either end). Change ids are not checked; the OpenSpec CLI creates them as slugs. At least one capability spec must exist.

## Sources

With `sources.globs` set, every source is read as whole text, comments, strings and code alike (no per-language lexer): a source that names a deleted document either cites it or reads it, and both are wrong. A Markdown file (`.md`) is never a source, whatever the globs match: R16 and R17 check its paths and links (with `references.warn_retired_in`), and R19 scans it as Markdown, scenario prefixes included, at `file` locations. Neither is a `.go` file while `go_comments.enabled` is true.

- R24: a source does not contain a retired location (each `retired` path at the root and under every module path, the set R4 checks) as a path token. A path token is the path itself, not preceded by a letter, digit, `_`, `-` or `.`, and not followed by a letter, digit, `_` or `-`, nor by a `.` that one of those follows. So `REPO / "docs/SPEC.md"`, `../.agents/skills/x`, `/srv/app/.claude/skills` and `see docs/SPEC.md.` name a retired path; `mydocs/SPEC.md`, `docs/SPEC.mdx` and `docs/decisions.md` do not. A finding is at `file:line` and names the path, once per path and line (`cp docs/SPEC.md /tmp/docs/SPEC.md` is one finding).
- R19: a source is scanned for requirement prefixes, `ADR NNNN` (per `ids.adr`) and `ids.retired_prefixes`, never for scenario prefixes (short ids such as `S-1` are common in code). A finding is at `file:line`, once per id and line, also for a source R19 already scanned as a whole file without `[sources]` (`.py`, `.sh`, ...). Without `[sources]`, R19 scans what it scanned before, at `file` locations.

## Near-duplicates

R25 compares every pair of requirements of the capability specs under `openspec/specs/` (shared and every module, one spec or two), in the work tree only; deltas and previews are not compared. A requirement is its `### Requirement:` heading line and every line after it, outside code fences, up to the next `##` or `###` heading or the end of the file: its text and its scenarios. Normalised, it is a sequence of words: the whole block lowercased, split on every rune that is not a letter or digit (`strings.FieldsFunc`), without the stop words `a an and are as at be by for from given if in is it its may must of on or shall should that the then this to when with requirement scenario`. Its shingles are the set of its runs of three consecutive words, across lines. Two requirements score the Jaccard index of their shingle sets (shared over all); a pair scoring at least `threshold` is a warning, `warning R25 <a>:<line>: ~ <b>:<line> (<score>) ...`, at the lines of the two `### Requirement:` headings, with the score rounded to two decimals. Each pair is reported once, `a` being the one whose path sorts first byte-wise (then by line). A requirement shorter than `min_words` words, or with no shingle, is never compared; a pair in `ignore` is not reported.

## Examples

The examples below are part of the contract: the tests decode them and build their fixtures with them; the real repositories run with their own tracked config, or the example when they have none.

### (1) hostres

<!-- example: hostres -->
```toml
# hostres: single repo. Budgets, ids and Go comment rules as tools/doccheck had them.
retired = ["docs/SPEC.md", "docs/decisions", ".agents/skills", ".claude/skills"]
markdown_allow = ["acceptance/*/README.md"]

[budgets]
agents_bytes = 6000
agents_lines = 100
readme_lines = 30
status_lines = 150
decisions_bytes = 5000
specs_total_bytes = 56000
requirement_chars = 500

[[budgets.paths]]
glob = "acceptance/*/README.md"
lines = 60

[ids]
requirement_prefixes = ["INV-", "FR-", "NFR-"]
scenario_prefixes = ["S-"]
unique_scenarios = false
letter_suffix = false
adr = "retired"
retired_prefixes = ["D-"]

[go_comments]
enabled = true
forbidden = ["docs/", "SPEC", "§", "decisions.md"]
forbidden_ids = ["D-", "FR-", "NFR-"]
process_ids = ["K-", "AC-"]
process_ids_in_tests = false
invariant_prefix = "INV-"
invariant_gate_build = false
test_names = false
```

### (2) faro

<!-- example: faro -->
```toml
# faro: single repo with acceptance READMEs, preserved ids of the pre-OpenSpec spec and stricter Go rules.
retired = ["docs/SPEC.md", "docs/decisions", ".agents/skills", ".claude/skills"]
markdown_allow = ["acceptance/*/README.md"]

[budgets]
agents_bytes = 6000
agents_lines = 100
readme_lines = 30
status_bytes = 17000
status_lines = 150
decisions_bytes = 5000
specs_total_bytes = 92000
requirement_chars = 500

[[budgets.paths]]
glob = "acceptance/*/README.md"
lines = 60

[references]
warn_retired_in = ["acceptance/*/README.md"]

[ids]
requirement_prefixes = ["INV-", "FR-", "NFR-"]
scenario_prefixes = ["G-", "L-", "R-", "P-", "X-"]
unique_scenarios = true
letter_suffix = true
adr = "decisions"
retired_prefixes = ["D-", "ADR-"]
skip = ["contracts/hostres/**", "**/testdata/**"]
sibling_qualifiers = ["hostres "]

[preserved_ids]
ref = "docs-pre-openspec"
paths = ["docs/SPEC.md"]
prefixes = ["INV-", "FR-", "NFR-"]
exclude = [
  "FR-4", "FR-5", "FR-6", "FR-7", "FR-8", "FR-9", "FR-10", "FR-16", "FR-17", "FR-18", "FR-24", "FR-32",
  "FR-33", "FR-35", "FR-47", "FR-48", "FR-49", "FR-50", "FR-51", "FR-52", "FR-53", "FR-54", "FR-55",
  "FR-56", "FR-57", "FR-59", "FR-60", "FR-61", "FR-62", "FR-63", "FR-64", "FR-67", "FR-69", "FR-77",
  "FR-78", "FR-79", "FR-85", "FR-86", "FR-88", "FR-89", "FR-92", "FR-94", "FR-103", "FR-111", "FR-112",
]

[go_comments]
enabled = true
forbidden = ["docs/", "SPEC", "§", "decisions.md", "ARCHITECTURE", "INVARIANTS", "exotic-failures", "specs/", "openspec/"]
forbidden_ids = ["D-", "FR-", "NFR-", "ADR-"]
process_ids = ["K-", "AC-"]
process_ids_in_tests = true
test_dirs = ["acceptance"]
invariant_prefix = "INV-"
invariant_gate_build = true
test_names = true
```

### (3) monorepo shaped like video-studio

<!-- example: monorepo -->
```toml
# video-studio: five modules (Python, TypeScript, shell), studio/ui nested in studio. Shared contracts live in
# openspec/specs/shared/<capability>/spec.md. Sources name no retired document and cite only defined ids.
# Other repositories' ADRs are qualified (HQ ADR 0004, video-engine ADR 0001); a bare ADR NNNN is this repository's.
retired = ["docs/SPEC.md", "docs/decisions", ".agents/skills", ".claude/skills"]

[budgets]
agents_bytes = 6000
agents_lines = 100
readme_lines = 30
status_bytes = 12000
status_lines = 150
decisions_bytes = 5000
specs_total_bytes = 150000
requirement_chars = 500

[references]
ignore = ["plan/**"]

[ids]
requirement_prefixes = ["INV-"]
adr = "decisions"
skip = ["registry-exports/**", "**/testdata/**"]
sibling_qualifiers = ["HQ ", "shuffler ", "video-engine "]

[sources]
globs = ["**/*.py", "**/*.sh", "**/*.mjs", "**/*.js", "**/*.ts", "**/*.tsx"]
skip = ["**/node_modules/**", "**/testdata/**"]

[[modules]]
path = "engine"
[modules.budgets]
agents_bytes = 4000
spec_bytes = 40000

[[modules]]
path = "studio"
[modules.budgets]
spec_bytes = 40000

[[modules]]
path = "studio/ui"
spec_dir = "studio-ui"

[[modules]]
path = "bridge"

[[modules]]
path = "contracts"
```
