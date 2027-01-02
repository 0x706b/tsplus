# neoscript compiler and JavaScript API

This package contains the neoscript compiler and its JavaScript API. neoscript is a fork of Microsoft’s native TypeScript compiler. This package is for local testing. It is not an upstream TypeScript release.

## Usage

From a local installation of the package, run `npx tsc --help` to list compiler options.

The JavaScript API requires Node.js 20.16 or later when it starts the compiler. In other environments, provide a transport that connects the API to the compiler.

The [neoscript repository](https://github.com/0x706b/neoscript) contains the source. The license and notices in this package retain upstream and third-party attribution.
