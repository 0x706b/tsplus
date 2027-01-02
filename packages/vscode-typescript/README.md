# neoscript for VS Code

This extension provides TypeScript and JavaScript editing features through the neoscript language server. It supports features such as completion and go to definition. It is not an upstream TypeScript extension.

## Use a local build

1. Install a locally built `.vsix` file through the VS Code command `Extensions: Install from VSIX...`.
2. Open a TypeScript or JavaScript file.
3. Run `TypeScript: Enable neoscript Language Server` from the command palette.

You can also set `js/ts.experimental.useTsgo` to `true`. If you use a local compiler package, set `js/ts.tsdk.path` to its directory.
