# Remove Microsoft ownership branding from tsplus

Status: Proposed. This specification covers the `typescript-go` checkout. The project is not yet published.

Use `tsplus` as the project name and `0x706b` as the owner in metadata for this repository. The intended repository URL is `https://github.com/0x706b/tsplus`. Identify Microsoft TypeScript as upstream where that distinction helps readers. Do not imply that Microsoft owns, publishes, endorses, or provides support for tsplus.

## 1. Requirements

As a reader, I want to know who maintains tsplus and where to report issues. As a developer, I want Go to identify the fork under its own path. As a maintainer, I want to prepare a release without sending artifacts or repository updates to upstream systems.

### R1. Identify the fork

- WHEN a reader views project documentation, repository templates, or package metadata THEN those surfaces SHALL identify the project as tsplus without implying Microsoft ownership or endorsement.
- WHEN a project link names the fork as its destination THEN it SHALL use `https://github.com/0x706b/tsplus` or a relative path within the repository.
- IF a support, conduct, or security reporting channel is not available THEN the documentation SHALL NOT offer it or direct tsplus reports to upstream.
- WHEN local packaging generates metadata or copies documentation THEN the resulting artifacts SHALL meet the same identity requirements as the source files.

### R2. Give the Go modules their own paths

- WHEN Go loads the workspace THEN it SHALL resolve `github.com/0x706b/tsplus/tsc` and `github.com/0x706b/tsplus/tools` from the existing local module directories.
- WHEN the repository builds, generates, lints, or tests first-party Go code THEN imports and tooling SHALL use the new module paths. First-party code is code maintained as part of tsplus.
- WHEN a build sets the compiler version through the Go linker THEN `tsc --version` SHALL report the requested version.
- IF a reference points to an external Go dependency THEN the migration SHALL NOT change its module path.

### R3. Keep attribution and compatibility

- WHEN a reference records copyright, a license, an upstream source, or a third-party dependency THEN the change SHALL preserve its attribution.
- WHEN an upstream link remains in project-facing prose THEN its context SHALL make clear that it refers to upstream, not to tsplus.
- WHEN a test uses Microsoft text as example input THEN it SHALL keep that input unless the test represents the fork's own identity.
- WHEN the migration is complete THEN existing compiler behavior, command names, and public APIs SHALL remain unchanged, except for the specified Go paths and ownership metadata.

### R4. Leave publishing off until it is ready

- IF a workflow targets an upstream repository, publisher, account, or signing identity THEN it SHALL NOT run as a tsplus release or repository update.
- IF a release destination or credential is not configured for tsplus THEN publishing SHALL remain disabled. Local builds and tests SHALL NOT require release credentials.
- WHEN a maintainer prepares the first public release THEN the release instructions SHALL list the project-owned destinations and services that need setup before publishing.

## 2. Design

Treat the GitHub repository, the Go module paths, and distribution names as separate settings. Use the new owner and repository for the first two now. Choose and verify public npm names and a Marketplace publisher before first release. Do not claim that an account, package, signing identity, or endpoint is available based on its name alone.

### Project documentation and packaging

| Surface | Planned change |
| --- | --- |
| `README.md`, `CONTRIBUTING.md`, `.github/ISSUE_TEMPLATE/`, `.github/pull_request_template.md` | Update instructions for tsplus. Remove upstream badges presented as fork status. Keep upstream resources only where the text names them as such. |
| `CODE_OF_CONDUCT.md`, `SECURITY.md`, `SUPPORT.md` | Remove Microsoft contacts, reporting instructions, support commitments, and bounty claims for this fork. Do not invent replacements. Use a fork reporting channel only after the maintainer enables it. |
| `packages/{typescript,typescript-wasip1-wasm,vscode-typescript,vscode-typescript-nightly}/`, including package readmes and localized descriptions | Replace project-owned author and repository metadata. Remove Microsoft ownership keywords and stale homepage or issue links that present upstream as this project. Review displayed names and artwork, including the extension icon, for claims of official upstream status. |
| `packages/vscode-typescript/package.json` and extension consumers | Remove the upstream `TypeScriptTeam` publisher identity. Use `0x706b` as local publisher metadata if the manifest needs a value. Update local references to the resulting extension ID. This does not reserve a Marketplace publisher. |
| `Herebyfile.mjs` and generated package outputs | Update metadata at its source, including the `publishAsTypescript` overrides. Do not expose upstream publishing identities through a generated manifest. Retain existing private workspace names and local compatibility probes where they do not present the artifact as an official upstream release. Do not publish under those names without separate approval. |

Keep `LICENSE*`, `NOTICE.txt`, bundled notices, and vendored headers intact for this branding change. If notice prose needs context, identify it as inherited in surrounding documentation. Keep links that identify upstream issues, specifications, source inputs, or third-party dependencies. For example, do not rewrite `github.com/Microsoft/go-winio` or package names under `@microsoft/`.

### Go namespace migration

Preserve the two-module layout and the local directory entries in `go.work`. Replace only the first-party module prefixes:

| Current | New |
| --- | --- |
| `github.com/microsoft/TypeScript/tsc` | `github.com/0x706b/tsplus/tsc` |
| `github.com/microsoft/TypeScript/tools` | `github.com/0x706b/tsplus/tools` |

Update `tsc/go.mod` and `tools/go.mod` in the same change as their imports. Include commands, tests, generator inputs, and checked-in generated Go files. Update `.custom-gcl.yml`, `.golangci.yml`, `.dprint.jsonc`, and the `-X` linker override in `Herebyfile.mjs`. Review other build and test configuration for exact path comparisons.

Update expected output only where it describes this repository. A baseline is a file that stores expected test output. For example, stack trace baselines that show this compiler's Go paths must use the new prefix. An upstream issue URL or source excerpt in a baseline must stay unchanged. Use existing generators or baseline tools for affected files and review the diff.

### Automation and first release

Review `.github/workflows/`, `tools/pipelines/`, `tools/scripts/post-vsts-artifact-comment.mjs`, and the release and signing tasks in `Herebyfile.mjs`. Remove or disable operations that write to upstream issues, branches, tags, releases, or registries. Disable inherited publishing and signing entry points while tsplus lacks approved destinations and credentials. Do not give inherited workflows new credentials by changing only the owner field.

Keep ordinary builds, tests, and local packaging available without secrets. If ordinary CI points to an upstream-only package mirror, use the normal registry for public dependencies. Keep read-only public upstream inputs when the build still needs them. If a replacement service is not available, document the gap and leave the affected operation off.

Before first publication, the maintainer must:

1. Set up the GitHub repository and confirm which public issue, conduct, and private security reporting channels it offers.
2. Choose and verify the npm names and Marketplace publisher for the release channels that tsplus will use.
3. Configure release destinations, permissions, and signing for each enabled channel. Keep unused channels disabled.
4. Inspect a dry run of package creation and publishing configuration before enabling any upload. If tsplus will distribute the Go modules directly, verify that their versions resolve from the published repository without workspace overrides.

This change does not publish artifacts, alter compiler features, change licenses, or rewrite Git history.

## 3. Implementation and acceptance checks

- [ ] 1. Inventory and classify the references. Review `git grep -in -I microsoft`, identity strings that omit Microsoft, and the artwork used in the extension. Group the results by fork identity, Go path, automation target, and preserved attribution or test content. Requirements: R1–R4.
- [ ] 2. Migrate the Go modules and their consumers together. Run `go list -m` from the workspace root and make sure that it lists both new module identities. Run `go test ./...` from `tsc/` and `tools/`. Run the existing generator and lint checks for the affected path settings. Build the CLI with the version override and make sure that `tsc --version` prints that value. Requirements: R2, R3.
- [ ] 3. Update project-facing text and packaging inputs. Use the existing local packaging checks and inspect the resulting npm and extension manifests and included readmes. Make sure that no artifact claims Microsoft ownership and that required notices are still present. Do not run a publish task. Requirements: R1, R3.
- [ ] 4. Disable upstream write targets and release entry points. Review workflow triggers, called scripts, destinations, and credentials together. Make sure that normal CI and local packaging do not require release credentials. Record the checks that must pass before the first release. Requirements: R4.
- [ ] 5. Review the final diff and repeat the inventory. Make sure that no live first-party Go reference uses an old module path. Classify remaining Microsoft references as attribution, upstream context, external dependencies, test content, or migration documentation. Compare changed baselines against that classification. Requirements: R1–R4.

Use an absolute `GOCACHE` inside a temporary directory for all Go checks. Reuse it for the session and remove it afterward. Report any blocked check. Do not treat a check that did not run as a pass.
