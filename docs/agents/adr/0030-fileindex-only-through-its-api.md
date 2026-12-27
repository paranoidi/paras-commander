# pc reads the file index only through fileindex's API

Status: accepted. Builds on ADR 0024 (fileindex as a built-in feature).

`internal/fileindex` is the adapter between pc and the `github.com/paranoidi/fileindex` library. It runs no SQL and holds no schema knowledge: every query is a method on `*db.DB`, and fileindex owns the tables behind it.

## Context

- `db.DB` used to embed `*sql.DB`, so the adapter ran its own SQL on fileindex's tables: column listings, find, the tag-view match set, disk-usage totals, dedup scopes. Such a query compiles against any schema and fails only at run time when the schema moves. A hand-written `CAST(mtime AS TEXT)` in the tag view broke that way when the mtime column changed.
- Directory ids were fetched with `db.DirByPath` only to be passed to the next call, which tied pc to how the index numbers directories.
- Tests seeded the index with raw `INSERT`s, which tied them to the schema too.

## Decision

- **The compiler enforces it.** `db.DB` keeps its connection pool private and fileindex exports no `database/sql` type, so pc cannot reach a table. `depguard` (`.golangci.yml`) also rejects `database/sql` and `modernc.org/sqlite` in non-test files, with a message pointing at the API.
- **Paths in, opaque ids out.** Per-directory calls take a host path (`IsDir`, `ListDir`, `FilesUnder`, `CopyCounts`, `Subdirs`, `SubtreeTotals`, `TreeTarget`, `Duplicates` / `PotentialDuplicates` with a scope list where nil is the whole index). An id appears only in a tree-shaped result, as `db.DirID`, which is comparable and means nothing outside the call that returned it (`TagMatches`).
- **pc keeps the user-facing grammar, fileindex the matching.** `findterms.go` parses the Terms and Pattern grammar into `db.NameTerm` groups; `db.DB.Search` compiles them (LIKE, trigram pre-filter, FTS5), builds the scope tree, orders and cuts. The depth and hidden filter of Find, which depends on the panel directory, is `SearchQuery.Keep`.
- **A missing query is a fileindex method.** pc never works around a gap with SQL; the method is added to fileindex and released, then pc's `go.mod` moves to it.
- **Test fixtures are public.** `fileindex/indextest` seeds (`AddFile`, `AddFiles`, `AddUnhashed`, `AddTag`), breaks (`FailOn`, `SetSchemaVersion`, `MarkUnhashed`, `MarkSampled`) and inspects (`IsHashed`) an index, so a schema change is fixed there once.

## Consequences

- A fileindex schema change cannot break pc silently; at worst pc fails to compile against the new API.
- Adding a query costs a fileindex release before pc can use it.
- Times come back as `time.Time` (UTC for first/last seen, zero when unknown); pc only formats them.
