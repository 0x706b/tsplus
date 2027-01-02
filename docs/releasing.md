# First public release

neoscript can build packages locally. It does not publish or sign releases. The names in local packages do not reserve npm names or a Marketplace publisher. Do not publish local packages under those names without separate approval.

Before you enable a release channel:

1. Set up `https://github.com/0x706b/neoscript` and decide who can publish GitHub releases and create tags.
2. Decide which public issue, private security, and conduct reporting channels the repository will offer. Update the documentation after you enable them.
3. Choose npm names for the compiler, its platform packages, and the WebAssembly package. Make sure that neoscript controls those names.
4. If you release VS Code extensions, make sure that neoscript controls the Marketplace publisher and extension names.
5. Configure upload permissions and credentials for each channel you enable. Set up neoscript signing identities and a signing service if the channel needs them.
6. Build and test local packages with the commands below. Inspect the package metadata and contents. Review the planned upload destinations.
7. If you distribute the Go modules directly, make sure that their versions resolve from the public repository without `go.work`.

Keep unused channels off. Do not reuse upstream signing, localization, or repository automation credentials. Coverage uploads and upstream repository update jobs are also off.

From the root of the checkout, run the local package tests. Then build the npm archives and VS Code extension files:

```sh
npx hereby typescript:test-package
npx hereby native-preview
```

The commands do not need release credentials. The archives are in `built/npm` and `built/vsix`.
