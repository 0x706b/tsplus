import {
    DiagnosticCategory,
    type EmitOutput,
    type EmitOutputFile,
    type RootedFilePath,
} from "@typescript/typescript/async";
import assert from "node:assert/strict";
import {
    existsSync,
    mkdtempSync,
    realpathSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
    describe,
    test,
} from "node:test";
import {
    CompilerSession,
    type DiagnosticError,
    type DiagnosticHost,
    emitModule,
} from "../dist/index.js";

class HostError extends Error {
    readonly details: DiagnosticError | string;
    constructor(details: DiagnosticError | string) {
        super(typeof details === "string" ? details : details.message);
        this.details = details;
    }
}

function makeHost(): { host: DiagnosticHost; warnings: string[]; } {
    const warnings: string[] = [];
    return {
        warnings,
        host: {
            warn(m) {
                warnings.push(m);
            },
            error(e): never {
                throw new HostError(e);
            },
        },
    };
}

function makeOutput(
    entries: Array<[string, EmitOutputFile]>,
    overrides?: Partial<EmitOutput>,
): EmitOutput {
    return {
        emitSkipped: false,
        diagnostics: [],
        outputFiles: new Map(entries as Array<[RootedFilePath, EmitOutputFile]>),
        ...overrides,
    };
}

describe("selected-file JavaScript emit and map normalization", () => {
    test("emits in memory with noEmit/noEmitOnError/outDir and writes nothing to disk", async t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-emit-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        const srcDir = join(dir, "src");
        const outDir = join(dir, "dist");
        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    strict: true,
                    module: "ESNext",
                    moduleResolution: "bundler",
                    sourceMap: true,
                    inlineSourceMap: false,
                    noEmit: true,
                    noEmitOnError: true,
                    rootDir: "./src",
                    outDir: "./dist",
                    neoscriptEnabled: true,
                },
                files: ["src/empty.ts", "src/mod.ts"],
            }),
        );
        const { mkdirSync } = await import("node:fs");
        mkdirSync(srcDir, { recursive: true });
        const emptyPath = join(srcDir, "empty.ts");
        const modPath = join(srcDir, "mod.ts");
        writeFileSync(emptyPath, "export {};\n");
        writeFileSync(modPath, "export const x: number = 1;\n");

        const session = new CompilerSession({ tsconfigPath: tsconfig, cwd: dir });
        t.after(() => session.close());
        const lease = await session.acquire();
        try {
            const { host } = makeHost();
            const emitted = await emitModule({
                filePath: modPath,
                sourceText: "export const x: number = 1;\n",
                emit: files => lease.project.program.getJavaScriptEmit(files as any),
                host,
            });
            assert.match(emitted.code, /export const x = 1/);
            assert.ok(!emitted.code.includes("sourceMappingURL="), "trailing sourceMappingURL must be stripped");
            assert.equal(emitted.map.version, 3);
            assert.deepEqual(emitted.map.sources, [modPath]);
            assert.equal(existsSync(outDir), false, "compiler must not write outputs to disk");

            // Valid empty ESM module must not be rejected.
            const emptyEmitted = await emitModule({
                filePath: emptyPath,
                sourceText: "export {};\n",
                emit: files => lease.project.program.getJavaScriptEmit(files as any),
                host,
            });
            assert.equal(emptyEmitted.map.version, 3);
            assert.deepEqual(emptyEmitted.map.sources, [emptyPath]);
        }
        finally {
            lease.release();
        }
    });

    test("matches reordered outputs by sourceFileName and map key", async () => {
        const { host } = makeHost();
        const filePath = "/app/src/target.ts";
        const emitted = await emitModule({
            filePath,
            sourceText: "export const target = 1;\n",
            emit: async () =>
                makeOutput([
                    ["/app/dist/other.js.map", { text: "{}", sourceFileName: "/app/src/other.ts" as any }],
                    ["/app/dist/target.js.map", { text: JSON.stringify({ version: 3, sources: ["../src/target.ts"], names: [], mappings: "AAAA" }), sourceFileName: filePath as any }],
                    ["/app/dist/other.js", { text: "export const other = 1;\n", sourceFileName: "/app/src/other.ts" as any }],
                    ["/app/dist/target.js", { text: "export const target = 1;\n//# sourceMappingURL=target.js.map\n", sourceFileName: filePath as any }],
                ]),
            host,
        });
        assert.equal(emitted.code, "export const target = 1;");
        assert.deepEqual(emitted.map.sources, [filePath]);
        assert.equal(emitted.map.sourcesContent?.[0], "export const target = 1;\n");
    });

    test("rejects emitSkipped, emit errors, missing/ambiguous outputs, missing/malformed maps, and CommonJS", async () => {
        const filePath = "/app/src/a.ts";
        const cases: Array<[string, () => Promise<EmitOutput>, RegExp]> = [
            [
                "emitSkipped",
                async () => makeOutput([], { emitSkipped: true }),
                /skipped/i,
            ],
            [
                "emit error diagnostic",
                async () =>
                    makeOutput([], {
                        diagnostics: [{
                            fileName: filePath as any,
                            pos: 0,
                            end: 1,
                            code: 5055,
                            category: DiagnosticCategory.Error,
                            text: "Cannot write file",
                        }],
                    }),
                /TS5055/,
            ],
            [
                "missing JS output",
                async () => makeOutput([]),
                /no JavaScript output/i,
            ],
            [
                "ambiguous JS outputs",
                async () =>
                    makeOutput([
                        ["/app/dist/a1.js", { text: "export {};", sourceFileName: filePath as any }],
                        ["/app/dist/a2.js", { text: "export {};", sourceFileName: filePath as any }],
                    ]),
                /ambiguous/i,
            ],
            [
                "missing map output",
                async () => makeOutput([["/app/dist/a.js", { text: "export {};", sourceFileName: filePath as any }]]),
                /no source map/i,
            ],
            [
                "malformed map JSON",
                async () =>
                    makeOutput([
                        ["/app/dist/a.js", { text: "export {};", sourceFileName: filePath as any }],
                        ["/app/dist/a.js.map", { text: "{not json", sourceFileName: filePath as any }],
                    ]),
                /malformed source map/i,
            ],
            [
                "invalid map structure",
                async () =>
                    makeOutput([
                        ["/app/dist/a.js", { text: "export {};", sourceFileName: filePath as any }],
                        ["/app/dist/a.js.map", { text: JSON.stringify({ version: 2, sources: [], mappings: "" }), sourceFileName: filePath as any }],
                    ]),
                /malformed source map/i,
            ],
            [
                "CommonJS output",
                async () =>
                    makeOutput([
                        ["/app/dist/a.js", { text: 'Object.defineProperty(exports, "__esModule", { value: true });\nexports.a = 1;\n', sourceFileName: filePath as any }],
                        ["/app/dist/a.js.map", { text: JSON.stringify({ version: 3, sources: ["../src/a.ts"], names: [], mappings: "AAAA" }), sourceFileName: filePath as any }],
                    ]),
                /CommonJS/i,
            ],
            [
                "empty CommonJS module",
                async () =>
                    makeOutput([
                        ["/app/dist/a.js", { text: '"use strict";\nObject.defineProperty(exports, "__esModule", { value: true });\n', sourceFileName: filePath as any }],
                        ["/app/dist/a.js.map", { text: JSON.stringify({ version: 3, sources: ["../src/a.ts"], names: [], mappings: "AAAA" }), sourceFileName: filePath as any }],
                    ]),
                /CommonJS/i,
            ],
        ];

        for (const [label, emit, pattern] of cases) {
            const { host } = makeHost();
            await assert.rejects(
                () => emitModule({ filePath, sourceText: "export const a = 1;\n", emit, host }),
                pattern,
                `case "${label}" should fail with ${pattern}`,
            );
        }
    });

    test("allows ESM containing CommonJS patterns inside strings, template literals, and comments", async () => {
        const { host } = makeHost();
        const filePath = "/app/src/snippets.ts";
        const code = [
            "/*\nmodule.exports = 1;\n*/",
            "// exports.foo = 2;",
            "export const tpl = `\nmodule.exports = 1;\nexports.bar = 2;\n`;",
            'export const str = "\nmodule.exports = 3;\n";',
        ].join("\n");
        const emitted = await emitModule({
            filePath,
            sourceText: code,
            emit: async () =>
                makeOutput([
                    ["/app/dist/snippets.js", { text: `${code}\n//# sourceMappingURL=snippets.js.map\n`, sourceFileName: filePath as any }],
                    ["/app/dist/snippets.js.map", { text: JSON.stringify({ version: 3, sources: ["../src/snippets.ts"], names: [], mappings: "AAAA" }), sourceFileName: filePath as any }],
                ]),
            host,
        });
        assert.match(emitted.code, /export const tpl =/);
    });

    test("handles Windows drive-letter paths in source maps without prefixing map directory", async () => {
        const { host } = makeHost();
        const filePath = "C:/app/src/a.ts";
        const cases = [
            { sourceRoot: "C:/app/src", sources: ["C:/app/src/a.ts"] },
            { sourceRoot: undefined, sources: ["../src/a.ts"] },
            { sourceRoot: "../src", sources: ["a.ts"] },
        ];
        for (const mapSpec of cases) {
            const emitted = await emitModule({
                filePath,
                sourceText: "export const a = 1;\n",
                emit: async () =>
                    makeOutput([
                        ["C:/app/dist/a.js", { text: "export const a = 1;\n//# sourceMappingURL=a.js.map\n", sourceFileName: filePath as any }],
                        ["C:/app/dist/a.js.map", {
                            text: JSON.stringify({
                                version: 3,
                                ...(mapSpec.sourceRoot !== undefined ? { sourceRoot: mapSpec.sourceRoot } : {}),
                                sources: mapSpec.sources,
                                names: [],
                                mappings: "AAAA",
                            }),
                            sourceFileName: filePath as any,
                        }],
                    ]),
                host,
            });
            assert.deepEqual(emitted.map.sources, [filePath]);
        }
    });
});
