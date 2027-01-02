import {
    type Diagnostic,
    DiagnosticCategory,
    ModuleKind,
} from "@typescript/typescript/async";
import assert from "node:assert/strict";
import {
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
    createRevisionDiagnosticsCache,
    type DiagnosticError,
    type DiagnosticHost,
    prepareAndCheckModule,
    reportDiagnostics,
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
            warn(message) {
                warnings.push(message);
            },
            error(err): never {
                throw new HostError(err);
            },
        },
    };
}

describe("source comparison and diagnostics reporting", () => {
    test("refreshes snapshot when disk changed and incoming code matches disk", async t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-diag-disk-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        const mainPath = join(dir, "main.ts");
        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    strict: true,
                    module: "ESNext",
                    moduleResolution: "bundler",
                    sourceMap: true,
                    noEmit: true,
                    neoscriptEnabled: true,
                },
                files: ["main.ts"],
            }),
        );
        writeFileSync(mainPath, "export const v: number = 1;\n");

        const session = new CompilerSession({ tsconfigPath: tsconfig, cwd: dir });
        t.after(() => session.close());

        // Prime initial snapshot with v = 1.
        const initial = await session.acquire();
        initial.release();

        // Update file on disk to v = 2 before transform arrives.
        const updatedText = "export const v: number = 2;\n";
        writeFileSync(mainPath, updatedText);

        const { host, warnings } = makeHost();
        const prepared = await prepareAndCheckModule({
            session,
            tsconfigPath: tsconfig,
            filePath: mainPath,
            code: updatedText,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
        });
        try {
            assert.equal(prepared.sourceText, updatedText);
            assert.deepEqual(warnings, []);
        }
        finally {
            prepared.lease.release();
        }
    });

    test("reports ordering error when earlier transform modified source text", async t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-diag-order-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        const mainPath = join(dir, "main.ts");
        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    strict: true,
                    module: "ESNext",
                    moduleResolution: "bundler",
                    sourceMap: true,
                    noEmit: true,
                    neoscriptEnabled: true,
                },
                files: ["main.ts"],
            }),
        );
        writeFileSync(mainPath, "export const v: number = 1;\n");

        const session = new CompilerSession({ tsconfigPath: tsconfig, cwd: dir });
        t.after(() => session.close());

        const { host } = makeHost();
        await assert.rejects(
            () =>
                prepareAndCheckModule({
                    session,
                    tsconfigPath: tsconfig,
                    filePath: mainPath,
                    code: "export const modifiedByEarlierPlugin = 1;\n",
                    host,
                    revisionCache: createRevisionDiagnosticsCache(),
                }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /ordering error/i);
                assert.equal(typeof err.details === "object" ? err.details.pluginCode : undefined, "NEOSCRIPT_ORDERING");
                return true;
            },
        );
    });

    test("reports requested-file errors (syntax, binding, semantic, TS18027 under noEmit) and ignores unrelated file error", async t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-diag-files-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        const goodPath = join(dir, "good.ts");
        const badPath = join(dir, "bad.ts");
        const collisionPath = join(dir, "collision.ts");
        const syntaxPath = join(dir, "syntax.ts");
        const bindPath = join(dir, "bind.ts");

        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    target: "ES2015",
                    strict: false,
                    module: "ESNext",
                    moduleResolution: "bundler",
                    sourceMap: true,
                    noEmit: true,
                    neoscriptEnabled: true,
                },
                files: ["good.ts", "bad.ts", "collision.ts", "syntax.ts", "bind.ts"],
            }),
        );
        const goodText = "export const ok: number = 1;\n";
        const badText = 'export const bad: number = "nope";\n';
        const collisionText = `function test() {\n    let WeakMap;\n    let WeakSet;\n    class C {\n        #x;\n    }\n}\n`;
        const syntaxText = "export const broken = ;\n";
        const bindText = "export function f(x: number, x: number) { return x; }\n";
        writeFileSync(goodPath, goodText);
        writeFileSync(badPath, badText);
        writeFileSync(collisionPath, collisionText);
        writeFileSync(syntaxPath, syntaxText);
        writeFileSync(bindPath, bindText);

        const session = new CompilerSession({ tsconfigPath: tsconfig, cwd: dir });
        t.after(() => session.close());
        const cache = createRevisionDiagnosticsCache();

        // Valid good.ts succeeds despite unrelated error in bad.ts.
        const { host: goodHost } = makeHost();
        const prepared = await prepareAndCheckModule({
            session,
            tsconfigPath: tsconfig,
            filePath: goodPath,
            code: goodText,
            host: goodHost,
            revisionCache: cache,
        });
        prepared.lease.release();

        // TS18027 reported under noEmit: true.
        const { host: collHost } = makeHost();
        await assert.rejects(
            () => prepareAndCheckModule({ session, tsconfigPath: tsconfig, filePath: collisionPath, code: collisionText, host: collHost, revisionCache: cache }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /TS18027/);
                assert.equal(typeof err.details === "object" ? err.details.loc?.file : undefined, collisionPath);
                return true;
            },
        );

        // Syntax error with 1-based line location.
        const { host: synHost } = makeHost();
        await assert.rejects(
            () => prepareAndCheckModule({ session, tsconfigPath: tsconfig, filePath: syntaxPath, code: syntaxText, host: synHost, revisionCache: cache }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /TS1109/);
                assert.equal(typeof err.details === "object" ? err.details.loc?.line : undefined, 1);
                return true;
            },
        );

        // Binding error TS2300.
        const { host: bindHost } = makeHost();
        await assert.rejects(
            () => prepareAndCheckModule({ session, tsconfigPath: tsconfig, filePath: bindPath, code: bindText, host: bindHost, revisionCache: cache }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /TS2300/);
                return true;
            },
        );

        // Semantic error TS2322.
        const { host: badHost } = makeHost();
        await assert.rejects(
            () => prepareAndCheckModule({ session, tsconfigPath: tsconfig, filePath: badPath, code: badText, host: badHost, revisionCache: cache }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /TS2322/);
                assert.equal(typeof err.details === "object" ? err.details.loc?.line : undefined, 1);
                return true;
            },
        );
    });

    test("warnings do not block output and other-file positions are not attached to requested module", () => {
        const { host, warnings } = makeHost();
        const warning: Diagnostic = {
            fileName: "/app/src/a.ts" as any,
            pos: 0,
            end: 5,
            startPosition: { line: 0, character: 0 },
            code: 9001,
            category: DiagnosticCategory.Warning,
            text: "A harmless warning",
        };
        reportDiagnostics([warning], "/app/src/a.ts", true, host);
        assert.equal(warnings.length, 1);
        assert.match(warnings[0], /TS9001: A harmless warning/);

        const otherFileError: Diagnostic = {
            fileName: "/app/src/other.ts" as any,
            pos: 10,
            end: 15,
            startPosition: { line: 4, character: 2 },
            code: 5000,
            category: DiagnosticCategory.Error,
            text: "Failure in other file",
        };
        assert.throws(
            () => reportDiagnostics([otherFileError], "/app/src/a.ts", true, host),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /\/app\/src\/other\.ts:5:2: TS5000: Failure in other file/);
                assert.equal(typeof err.details === "object" ? err.details.loc : undefined, undefined);
                return true;
            },
        );
    });

    test("reports incompatible tsconfig options via revision diagnostics", async t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-diag-opt-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        const mainPath = join(dir, "main.ts");
        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    module: "CommonJS",
                    sourceMap: false,
                    neoscriptEnabled: false,
                },
                files: ["main.ts"],
            }),
        );
        const text = "export const x = 1;\n";
        writeFileSync(mainPath, text);

        const session = new CompilerSession({ tsconfigPath: tsconfig, cwd: dir });
        t.after(() => session.close());
        const { host } = makeHost();

        await assert.rejects(
            () =>
                prepareAndCheckModule({
                    session,
                    tsconfigPath: tsconfig,
                    filePath: mainPath,
                    code: text,
                    host,
                    revisionCache: createRevisionDiagnosticsCache(),
                }),
            (err: unknown) => {
                assert.ok(err instanceof HostError);
                assert.match(err.message, /neoscriptEnabled/);
                assert.match(err.message, /module/);
                assert.match(err.message, /sourceMap/);
                return true;
            },
        );
    });

    test("revision cache runs once per revision", async () => {
        let configCalls = 0;
        let programCalls = 0;
        const program = {
            getCompilerOptions: () => ({ neoscriptEnabled: true, module: ModuleKind.ESNext, sourceMap: true }),
            getConfigFileParsingDiagnostics: async () => {
                configCalls++;
                return [];
            },
            getProgramDiagnostics: async () => {
                programCalls++;
                return [];
            },
            getSyntacticDiagnostics: async () => [],
            getJavaScriptEmitDiagnostics: async () => [],
        };
        const cache = createRevisionDiagnosticsCache();
        await cache.get(1, program, "/app/tsconfig.json");
        await cache.get(1, program, "/app/tsconfig.json");
        assert.equal(configCalls, 1);
        assert.equal(programCalls, 1);
        await cache.get(2, program, "/app/tsconfig.json");
        assert.equal(configCalls, 2);
        assert.equal(programCalls, 2);
    });
});
