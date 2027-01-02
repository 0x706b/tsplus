# neoscript

neoscript is a TypeScript compiler fork maintained by `0x706b`. It builds on Microsoft’s native TypeScript compiler and adds features driven by `@@` annotations.

The [neoscript reference](docs/neoscript/reference.md) explains the annotations and compiler options. The [upstream TypeScript handbook](https://www.typescriptlang.org/docs/handbook/intro.html) covers standard TypeScript.

## Build from source

Run these commands from the root of the neoscript checkout:

```sh
npm ci
npx hereby build
```

The compiler is in `built/local/tsc` (`tsc.exe` on Windows). See [CONTRIBUTING.md](CONTRIBUTING.md) for prerequisites and test commands.

## Project status

The planned repository is [0x706b/neoscript](https://github.com/0x706b/neoscript). The project does not publish npm packages or VS Code extensions yet. See [SUPPORT.md](SUPPORT.md) and [SECURITY.md](SECURITY.md) for reporting status.

The [license](LICENSE.txt) and [notices](NOTICE.txt) retain attribution from upstream and third-party projects.

## References

[ts-plus/typescript](https://github.com/ts-plus/typescript), the original fork of the typescript compiler.
