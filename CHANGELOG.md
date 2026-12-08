# Changelog

## v2.0.0

Breaking: R13 changed. A status file (`docs/status.md` and every module's) holds exactly the sections `State` and `Not verified`, in that order. A `Next` or `Known defects` section is an error, because work items belong in the tracker. R11 now points at the tracker too. The module path is `github.com/Shiftuia/doccheck/v2`.

Migrating a repository that pins v1:
1. Move each entry of `Next` and `Known defects` to the tracker as a work item, then delete both sections.
2. Keep the true statements about how the system behaves now under a new `## State` section, first.
3. Keep `Not verified` as it is.
4. Change the pin to `go run github.com/Shiftuia/doccheck/v2@v2.0.0`.
