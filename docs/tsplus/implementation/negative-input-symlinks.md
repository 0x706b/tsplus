# Negative input dependencies beneath directory symlinks

The ts-plus input recorder resolves failed reads and existence probes through the nearest existing parent directory when the filesystem cannot resolve the missing path itself. It appends the unresolved suffix to that parent's real path, recording both the logical negative dependency and the physical negative dependency. A full-path `realpath` record connects the two spellings for snapshot cache invalidation.

Parent discovery uses the underlying filesystem rather than the recording wrappers. These implementation probes do not become directory dependencies: an unrelated sibling event remains irrelevant. Existing dependency matching, external watch generation, and physical-to-logical event expansion consume the new records without broader invalidation rules.

This addresses [architecture review finding #3](../architecture-review.md#3-p1-negative-input-dependencies-do-not-fully-integrate-with-symlink-identity). The new project regression failed before the change: creating the physical target left the old program in place. After the change, creation, deletion, and recreation of an initially missing nonstandard-extension map beneath a directory symlink replace the program and match a fresh session's diagnostics, hover, and emitted output. The fixture also has an initially missing intermediate directory.

Compiler unit tests cover failed reads, file probes, and directory probes; single- and multi-component missing suffixes; ordinary paths without symlinks; both filesystem case-sensitivity modes; logical aliases; physical ancestor events; and unrelated sibling exclusion.

The fallback requires a resolvable existing parent. It does not discover the target of an initially dangling leaf symlink through an unavailable readlink API. Previously observed aliases still use the existing retention mechanism.

Validation from the `typescript-go` root:

```sh
go test ./tsc/internal/compiler ./tsc/internal/project -run TsPlus -count=1
go test ./tsc/internal/compiler ./tsc/internal/project -count=1
```

Both passed with a session-specific temporary `GOCACHE`.
