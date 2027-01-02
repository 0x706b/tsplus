import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import {
    describe,
    test,
} from "node:test";
import neoscript from "../dist/index.js";
import { RevisionController } from "../dist/revision.js";
import {
    CompilerSession,
    type CompilerSnapshot,
} from "../dist/session.js";
import {
    createRevisionDiagnosticsCache,
    prepareAndCheckModule,
    transformModuleWithRetry,
    type TransformRevisionGuard,
} from "../dist/transform.js";

interface FakeProject {
    readonly version: number;
    readonly program: {
        getSourceFileNames(): Promise<readonly string[]>;
        getConfigFileNames(): Promise<readonly string[]>;
        getNeoscriptWatchInputs(): Promise<readonly any[]>;
    };
}

describe("RevisionController serialization, coalescing, and recovery", () => {
    const tsconfig = "/app/tsconfig.json";

    test("coalesces edits arriving during refresh and marks superseded results non-current", async () => {
        let version = 1;
        let updateCalls = 0;
        let releaseFirstUpdate!: () => void;
        const firstUpdateStarted = new Promise<void>(resolve => {
            releaseFirstUpdate = resolve;
        });
        let continueFirstUpdate!: () => void;
        const gate = new Promise<void>(resolve => {
            continueFirstUpdate = resolve;
        });
        const notifications: number[] = [];

        const makeSnapshot = (v: number): CompilerSnapshot<FakeProject> => {
            const snap: CompilerSnapshot<FakeProject> = {
                getConfiguredProject: () => ({
                    version: v,
                    program: {
                        getSourceFileNames: async () => ["/app/main.ts"],
                        getConfigFileNames: async () => [tsconfig],
                        getNeoscriptWatchInputs: async () => [],
                    },
                }),
                async update() {
                    updateCalls++;
                    if (updateCalls === 1) {
                        releaseFirstUpdate();
                        await gate;
                    }
                    return makeSnapshot(version);
                },
                dispose() {},
            };
            return snap;
        };

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(version),
                close: () => {},
            }),
        });
        const controller = new RevisionController({
            tsconfigPath: tsconfig,
            session,
            onRevisionChanged: info => notifications.push(info.revision),
        });

        const initial = await controller.acquireCurrent();
        const rev1 = initial.revision;
        assert.equal(controller.isCurrent(rev1), true);
        initial.lease.release();

        // Trigger first edit (blocks in gate).
        version = 2;
        const p1 = controller.notifyChange({ path: "/app/main.ts", kind: "change" });
        await firstUpdateStarted;
        assert.equal(controller.isCurrent(rev1), false, "superseded revision must immediately be non-current");

        // Second edit arrives WHILE first refresh is still running.
        version = 3;
        const p2 = controller.notifyChange({ path: "/app/main.ts", kind: "change" });
        continueFirstUpdate();
        await Promise.all([p1, p2]);

        assert.equal(updateCalls, 2, "edit arriving during refresh must trigger a follow-up pass");
        const finalLease = await controller.acquireCurrent();
        assert.equal(finalLease.lease.project.version, 3);
        assert.equal(controller.isCurrent(finalLease.revision), true);
        finalLease.lease.release();

        // Initial start fired once, and the two overlapping edits fired once after settling.
        assert.equal(notifications.length, 2);
        controller.close();
        await session.close();
    });

    test("handles failed refresh as an error revision and recovers without restart", async () => {
        let broken = false;
        const makeSnapshot = (v: number): CompilerSnapshot<FakeProject> => {
            const snap: CompilerSnapshot<FakeProject> = {
                getConfiguredProject: () => ({
                    version: v,
                    program: {
                        getSourceFileNames: async () => ["/app/main.ts"],
                        getConfigFileNames: async () => [tsconfig],
                        getNeoscriptWatchInputs: async () => [
                            { kind: "alias", path: "/app/maps.data", target: "/shared/maps.data" },
                        ],
                    },
                }),
                async update() {
                    if (broken) {
                        throw new Error("broken tsconfig");
                    }
                    return makeSnapshot(v + 1);
                },
                dispose() {},
            };
            return snap;
        };

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => {
                    if (broken) {
                        throw new Error("broken tsconfig");
                    }
                    return makeSnapshot(1);
                },
                close: () => {},
            }),
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });

        const ok1 = await controller.acquireCurrent();
        ok1.lease.release();

        broken = true;
        await controller.notifyChange({ path: tsconfig, kind: "change" });
        await assert.rejects(() => controller.acquireCurrent(), /broken tsconfig/);

        broken = false;
        await controller.notifyChange({ path: tsconfig, kind: "change" });
        const recovered = await controller.acquireCurrent();
        assert.ok(recovered.inputSet.aliases.some(a => a.path === "/app/maps.data" && a.target === "/shared/maps.data"));
        recovered.lease.release();

        controller.close();
        await session.close();
    });
});

describe("transformModuleWithRetry revision guard and retry loop", () => {
    const tsconfig = "/app/tsconfig.json";
    const filePath = "/app/consumer.ts";

    function createHarness(options: {
        diskText: () => string;
        snapshotText: () => string;
        emitOutput: (sourceText: string, attempt: number) => Promise<{ code: string; }>;
    }) {
        let rev = 1;
        let snapshotCalls = 0;
        let emitCalls = 0;
        const makeSnapshot = (r: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                revision: r,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async () => ({ text: options.snapshotText() }),
                    getJavaScriptEmit: async () => {
                        const attempt = emitCalls++;
                        const out = await options.emitOutput(options.snapshotText(), attempt);
                        return {
                            emitSkipped: false,
                            diagnostics: [],
                            outputFiles: new Map([
                                ["/app/consumer.js", { text: `${out.code}\n//# sourceMappingURL=consumer.js.map`, sourceFileName: filePath }],
                                ["/app/consumer.js.map", {
                                    text: JSON.stringify({
                                        version: 3,
                                        file: "consumer.js",
                                        sourceRoot: "",
                                        sources: ["consumer.ts"],
                                        sourcesContent: [options.snapshotText()],
                                        names: [],
                                        mappings: "AAAA",
                                    }),
                                    sourceFileName: filePath,
                                }],
                            ]),
                        };
                    },
                },
            }),
            update: async () => makeSnapshot(++rev),
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => {
                    snapshotCalls++;
                    return makeSnapshot(rev);
                },
                close: () => {},
            }),
        });

        const guard: TransformRevisionGuard<any> = {
            async acquireCurrent() {
                const lease = await session.acquire();
                return { revision: rev, lease };
            },
            isCurrent: r => r === rev,
        };

        const bumpRevision = () => {
            rev++;
        };

        const host = {
            warn: () => {},
            error: (err: any): never => {
                const error = new Error(err.message);
                (error as any).pluginCode = err.pluginCode;
                throw error;
            },
        };

        return {
            session,
            guard,
            bumpRevision,
            host,
            getEmitCalls: () => emitCalls,
            getSnapshotCalls: () => snapshotCalls,
            readDiskFile: options.diskText,
            realpath: (p: string) => p,
        };
    }

    test("retries when an unimported provider edit supersedes emit and returns newer output", async () => {
        let providerVersion = 1;
        const code = "export const value = 1;\n";
        const h = createHarness({
            diskText: () => code,
            snapshotText: () => code,
            emitOutput: async (_src, attempt) => {
                if (attempt === 0) {
                    providerVersion = 2;
                    h.bumpRevision();
                    return { code: "export const value = 'stale-v1';" };
                }
                return { code: `export const value = 'fresh-v${providerVersion}';` };
            },
        });

        const result = await transformModuleWithRetry({
            session: h.session,
            revisionGuard: h.guard,
            tsconfigPath: tsconfig,
            filePath,
            code,
            host: h.host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: h.readDiskFile,
            realpath: h.realpath,
        });

        assert.equal(h.getEmitCalls(), 2);
        assert.match(result.code, /fresh-v2/);
        assert.doesNotMatch(result.code, /stale-v1/);
        await h.session.close();
    });

    test("allows newer disk text on retry after editing the requested file itself without NEOSCRIPT_ORDERING", async () => {
        const codeV1 = "export const value = 1;\n";
        const codeV2 = "export const value = 2;\n";
        let currentText = codeV1;
        const h = createHarness({
            diskText: () => currentText,
            snapshotText: () => currentText,
            emitOutput: async (src, attempt) => {
                if (attempt === 0) {
                    currentText = codeV2;
                    h.bumpRevision();
                    return { code: "export const value = 'stale-1';" };
                }
                return { code: src.trim() };
            },
        });

        const result = await transformModuleWithRetry({
            session: h.session,
            revisionGuard: h.guard,
            tsconfigPath: tsconfig,
            filePath,
            code: codeV1,
            host: h.host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: h.readDiskFile,
            realpath: h.realpath,
        });

        assert.equal(h.getEmitCalls(), 2);
        assert.match(result.code, /export const value = 2;/);
        await h.session.close();
    });

    test("throws NEOSCRIPT_SUPERSEDED on the final attempt instead of returning stale output", async () => {
        const code = "export const value = 1;\n";
        const h = createHarness({
            diskText: () => code,
            snapshotText: () => code,
            emitOutput: async (_src, attempt) => {
                h.bumpRevision();
                return { code: `export const value = 'stale-${attempt}';` };
            },
        });

        await assert.rejects(
            () =>
                transformModuleWithRetry({
                    session: h.session,
                    revisionGuard: h.guard,
                    tsconfigPath: tsconfig,
                    filePath,
                    code,
                    host: h.host,
                    revisionCache: createRevisionDiagnosticsCache(),
                    readDiskFile: h.readDiskFile,
                    realpath: h.realpath,
                    maxAttempts: 3,
                }),
            (err: any) => err.pluginCode === "NEOSCRIPT_SUPERSEDED",
        );

        assert.equal(h.getEmitCalls(), 3);
        await h.session.close();
    });

    test("matches symlinked source file output using realpath in emitModule", async () => {
        const symlinkPath = "/app/link.ts";
        const realPath = "/real/consumer.ts";
        const code = "export const value = 1;\n";
        const compilerArgCalls: string[] = [];
        let rev = 1;
        const makeSnapshot = (): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                revision: rev,
                program: {
                    getSourceFileNames: async () => [realPath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async (file: string) => {
                        compilerArgCalls.push(`syntactic:${file}`);
                        return [];
                    },
                    getJavaScriptEmitDiagnostics: async (file: string) => {
                        compilerArgCalls.push(`jsEmitDiag:${file}`);
                        return [];
                    },
                    getSourceFile: async (file: string) => {
                        compilerArgCalls.push(`getSourceFile:${file}`);
                        return file === realPath ? { text: code } : undefined;
                    },
                    getJavaScriptEmit: async (files: readonly string[]) => {
                        compilerArgCalls.push(`getJavaScriptEmit:${files.join(",")}`);
                        return {
                            emitSkipped: false,
                            diagnostics: [],
                            outputFiles: new Map([
                                ["/real/consumer.js", { text: `${code}//# sourceMappingURL=consumer.js.map`, sourceFileName: realPath }],
                                ["/real/consumer.js.map", {
                                    text: JSON.stringify({
                                        version: 3,
                                        file: "consumer.js",
                                        sourceRoot: "",
                                        sources: ["consumer.ts"],
                                        sourcesContent: [code],
                                        names: [],
                                        mappings: "AAAA",
                                    }),
                                    sourceFileName: realPath,
                                }],
                            ]),
                        };
                    },
                },
            }),
            update: async () => makeSnapshot(),
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(),
                close: () => {},
            }),
        });
        const host = {
            warn: () => {},
            error: (err: any): never => {
                throw new Error(`${err.pluginCode}: ${err.message}`);
            },
        };

        const result = await transformModuleWithRetry({
            session,
            tsconfigPath: tsconfig,
            filePath: symlinkPath,
            code,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: () => code,
            realpath: p => (p === symlinkPath ? realPath : p),
        });

        assert.match(result.code, /export const value = 1;/);
        assert.deepEqual(result.map.sources, [symlinkPath]);
        assert.deepEqual(compilerArgCalls, [
            `getSourceFile:${realPath}`,
            `syntactic:${realPath}`,
            `jsEmitDiag:${realPath}`,
            `getJavaScriptEmit:${realPath}`,
        ]);
        await session.close();
    });

    test("routes disk refresh through revisionGuard.notifyChange instead of bypassing it", async () => {
        const codeV1 = "export const value = 1;\n";
        const codeV2 = "export const value = 2;\n";
        let snapshotText = codeV1;
        let rev = 1;
        const notified: Array<{ path: string; kind: string; }> = [];
        let directSessionUpdateCalls = 0;

        const makeSnapshot = (): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                revision: rev,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async () => ({ text: snapshotText }),
                    getJavaScriptEmit: async () => ({
                        emitSkipped: false,
                        diagnostics: [],
                        outputFiles: new Map([
                            ["/app/consumer.js", { text: `${snapshotText}//# sourceMappingURL=consumer.js.map`, sourceFileName: filePath }],
                            ["/app/consumer.js.map", {
                                text: JSON.stringify({
                                    version: 3,
                                    file: "consumer.js",
                                    sourceRoot: "",
                                    sources: ["consumer.ts"],
                                    sourcesContent: [snapshotText],
                                    names: [],
                                    mappings: "AAAA",
                                }),
                                sourceFileName: filePath,
                            }],
                        ]),
                    }),
                },
            }),
            update: async () => {
                directSessionUpdateCalls++;
                return makeSnapshot();
            },
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(),
                close: () => {},
            }),
        });
        const guard: TransformRevisionGuard<any> = {
            async acquireCurrent() {
                const lease = await session.acquire();
                return { revision: rev, lease };
            },
            isCurrent: r => r === rev,
            async notifyChange(event) {
                const list = Array.isArray(event) ? event : [event];
                notified.push(...list);
                snapshotText = codeV2;
                rev++;
            },
        };
        const host = {
            warn: () => {},
            error: (err: any): never => {
                throw new Error(`${err.pluginCode}: ${err.message}`);
            },
        };

        const result = await transformModuleWithRetry({
            session,
            revisionGuard: guard,
            tsconfigPath: tsconfig,
            filePath,
            code: codeV2,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: () => codeV2,
            realpath: p => p,
        });

        assert.equal(directSessionUpdateCalls, 0, "must not bypass revisionGuard with direct session.update()");
        assert.deepEqual(notified, [{ path: filePath, kind: "change" }]);
        assert.match(result.code, /export const value = 2;/);
        await session.close();
    });

    test("hotUpdate forwards create and delete event kinds to RevisionController", async () => {
        const events: Array<{ path: string; kind: string; }> = [];
        const origStart = RevisionController.prototype.start;
        const origNotify = RevisionController.prototype.notifyChange;
        RevisionController.prototype.start = async function () {};
        RevisionController.prototype.notifyChange = async function (ev: any) {
            events.push(ev);
        };
        const plugin = neoscript();
        try {
            (plugin as any).configResolved({ root: "/app", command: "serve", build: {} });
            const watcher = Object.assign(new EventEmitter(), { add() {}, unwatch() {} });
            (plugin as any).configureServer({
                watcher,
                ws: { send() {} },
                environments: { client: { moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} } } },
                moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} },
            });
            // tsconfig.json is always tracked in the initial WatchInputSet.
            assert.deepEqual((plugin as any).hotUpdate({ file: "/app/tsconfig.json", type: "create" }), []);
            assert.deepEqual((plugin as any).hotUpdate({ file: "/app/tsconfig.json", type: "delete" }), []);
            assert.deepEqual((plugin as any).hotUpdate({ file: "/app/tsconfig.json", type: "update" }), []);
            assert.equal((plugin as any).hotUpdate.call({ environment: { name: "ssr" } }, { file: "/app/tsconfig.json", type: "update" }), undefined);
            assert.deepEqual(events, [
                { path: "/app/tsconfig.json", kind: "create" },
                { path: "/app/tsconfig.json", kind: "delete" },
                { path: "/app/tsconfig.json", kind: "change" },
            ]);
        }
        finally {
            await (plugin as any).closeBundle();
            RevisionController.prototype.start = origStart;
            RevisionController.prototype.notifyChange = origNotify;
        }
    });

    test("allows known prior snapshot text on attempt 0 while rejecting unknown mutated code from an earlier plugin", async () => {
        const codeV1 = "export const value = 1;\n";
        const codeV2 = "export const value = 2;\n";
        const mutatedByPlugin = "export const value = 999;\n";
        const makeSnapshot = (): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                revision: 2,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async () => ({ text: codeV2 }),
                    getJavaScriptEmit: async () => ({
                        emitSkipped: false,
                        diagnostics: [],
                        outputFiles: new Map([
                            ["/app/consumer.js", { text: `${codeV2}//# sourceMappingURL=consumer.js.map`, sourceFileName: filePath }],
                            ["/app/consumer.js.map", {
                                text: JSON.stringify({
                                    version: 3,
                                    file: "consumer.js",
                                    sourceRoot: "",
                                    sources: ["consumer.ts"],
                                    sourcesContent: [codeV2],
                                    names: [],
                                    mappings: "AAAA",
                                }),
                                sourceFileName: filePath,
                            }],
                        ]),
                    }),
                },
            }),
            update: async () => makeSnapshot(),
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(),
                close: () => {},
            }),
        });
        const guard: TransformRevisionGuard<any> = {
            async acquireCurrent() {
                const lease = await session.acquire();
                return { revision: 2, lease };
            },
            isCurrent: () => true,
            isKnownPriorSourceText: (p, text) => p === filePath && text === codeV1,
        };
        const host = {
            warn: () => {},
            error: (err: any): never => {
                const e = new Error(err.message);
                (e as any).pluginCode = err.pluginCode;
                throw e;
            },
        };

        const result = await transformModuleWithRetry({
            session,
            revisionGuard: guard,
            tsconfigPath: tsconfig,
            filePath,
            code: codeV1,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: () => codeV2,
            realpath: p => p,
        });
        assert.match(result.code, /export const value = 2;/);

        // Unknown text from an earlier plugin MUST still fail with NEOSCRIPT_ORDERING.
        await assert.rejects(
            () =>
                transformModuleWithRetry({
                    session,
                    revisionGuard: guard,
                    tsconfigPath: tsconfig,
                    filePath,
                    code: mutatedByPlugin,
                    host,
                    revisionCache: createRevisionDiagnosticsCache(),
                    readDiskFile: () => codeV2,
                    realpath: p => p,
                }),
            (err: any) => err.pluginCode === "NEOSCRIPT_ORDERING",
        );
        await session.close();
    });

    test("RevisionController recovers on next acquireCurrent() after transport failure during refresh", async () => {
        let failUpdate = false;
        let apiCount = 0;
        const makeSnapshot = (v: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                version: v,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getNeoscriptWatchInputs: async () => [],
                },
            }),
            async update() {
                if (failUpdate) {
                    throw new Error("Connection got disposed");
                }
                return makeSnapshot(v + 1);
            },
            dispose() {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => {
                apiCount++;
                const n = apiCount;
                return {
                    createSnapshot: async () => makeSnapshot(n * 10),
                    close: () => {},
                };
            },
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });
        const ok1 = await controller.acquireCurrent();
        assert.equal(ok1.lease.project.version, 10);
        ok1.lease.release();

        failUpdate = true;
        await controller.notifyChange({ path: filePath, kind: "change" });
        // First acquireCurrent after crash triggers recovery reopen on fresh API.
        failUpdate = false;
        const recovered = await controller.acquireCurrent();
        assert.equal(apiCount, 2);
        assert.equal(recovered.lease.project.version, 20);
        recovered.lease.release();

        controller.close();
        await session.close();
    });

    test("RevisionController coalesces delete-then-change into created instead of both deleted and changed", async () => {
        const receivedNotifications: Array<any> = [];
        let releaseGate!: () => void;
        const gate = new Promise<void>(r => {
            releaseGate = r;
        });
        let started!: () => void;
        const startedPromise = new Promise<void>(r => {
            started = r;
        });
        let calls = 0;

        const makeSnapshot = (v: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                version: v,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getNeoscriptWatchInputs: async () => [],
                },
            }),
            async update(params) {
                calls++;
                receivedNotifications.push(params.fileNotifications);
                if (calls === 1) {
                    started();
                    await gate;
                }
                return makeSnapshot(v + 1);
            },
            dispose() {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(1),
                close: () => {},
            }),
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });
        const initial = await controller.acquireCurrent();
        initial.lease.release();

        // Start a refresh so subsequent events coalesce in the pending sets.
        const p1 = controller.notifyChange({ path: "/app/other.ts", kind: "change" });
        await startedPromise;
        const p2 = controller.notifyChange({ path: filePath, kind: "delete" });
        const p3 = controller.notifyChange({ path: filePath, kind: "change" });
        releaseGate();
        await Promise.all([p1, p2, p3]);

        assert.equal(calls, 2);
        const coalesced = receivedNotifications[1];
        assert.deepEqual(coalesced?.created, [filePath]);
        assert.equal(coalesced?.deleted, undefined);
        assert.equal(coalesced?.changed, undefined);

        controller.close();
        await session.close();
    });

    test("watch coverage error skips full-reload in Vite dev onRevisionChanged", async () => {
        const wsMessages: any[] = [];
        let onCoverageError: ((err: { path: string; reason: string; }) => void) | undefined;
        let onRevisionChanged: ((info: any) => void) | undefined;
        const origStart = RevisionController.prototype.start;
        RevisionController.prototype.start = async function (this: any) {
            onCoverageError = this.watchManager?.onCoverageError;
            onRevisionChanged = this.onRevisionChanged;
        };
        const plugin = neoscript();
        try {
            (plugin as any).configResolved({ root: "/app", command: "serve", build: {} });
            const watcher = Object.assign(new EventEmitter(), { add() {}, unwatch() {} });
            (plugin as any).configureServer({
                watcher,
                ws: { send: (msg: any) => wsMessages.push(msg) },
                environments: { client: { moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} } } },
                moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} },
            });
            assert.ok(onCoverageError && onRevisionChanged);
            // Complete initial refresh marker.
            onRevisionChanged({ revision: 1 });
            onCoverageError({ path: "/app", reason: "ENOSPC" });
            onRevisionChanged({ revision: 2, error: new Error("ENOSPC") });
            assert.equal(wsMessages.filter(m => m.type === "full-reload").length, 0);
            assert.equal(wsMessages.filter(m => m.type === "error").length, 1);
        }
        finally {
            await (plugin as any).closeBundle();
            RevisionController.prototype.start = origStart;
        }
    });

    test("watch coverage error does not block non-TS or virtual IDs in transform()", async () => {
        let onCoverageError: ((err: { path: string; reason: string; }) => void) | undefined;
        const origStart = RevisionController.prototype.start;
        RevisionController.prototype.start = async function (this: any) {
            onCoverageError = this.watchManager?.onCoverageError;
        };
        const plugin = neoscript();
        try {
            (plugin as any).configResolved({ root: "/app", command: "serve", build: {} });
            const watcher = Object.assign(new EventEmitter(), { add() {}, unwatch() {} });
            (plugin as any).configureServer({
                watcher,
                ws: { send() {} },
                environments: { client: { moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} } } },
                moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} },
            });
            assert.ok(onCoverageError);
            onCoverageError({ path: "/app", reason: "ENOSPC" });

            const ctx = {
                warn() {},
                error(err: any): never {
                    const e = new Error(err.message);
                    (e as any).pluginCode = err.pluginCode;
                    throw e;
                },
            };
            assert.equal(await (plugin as any).transform.call(ctx, "body{}", "/app/style.css"), null);
            assert.equal(await (plugin as any).transform.call(ctx, "export default 1;", "\0virtual:mod"), null);
            await assert.rejects(
                () => (plugin as any).transform.call(ctx, "export const x = 1;", "/app/src/a.ts"),
                (err: any) => err.pluginCode === "NEOSCRIPT_WATCH_COVERAGE",
            );
        }
        finally {
            await (plugin as any).closeBundle();
            RevisionController.prototype.start = origStart;
        }
    });

    test("prepareAndCheckModule throws NEOSCRIPT_STALE_SNAPSHOT when snapshot stays stale after all retries", async () => {
        const staleCode = "export const value = 1;\n";
        const diskCode = "export const value = 2;\n";
        let updates = 0;
        const makeSnapshot = (): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async () => ({ text: staleCode }),
                },
            }),
            async update() {
                updates++;
                return makeSnapshot();
            },
            dispose() {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(),
                close: () => {},
            }),
        });
        const host = {
            warn: () => {},
            error: (err: any): never => {
                const e = new Error(err.message);
                (e as any).pluginCode = err.pluginCode;
                throw e;
            },
        };

        await assert.rejects(
            () =>
                prepareAndCheckModule({
                    session,
                    tsconfigPath: tsconfig,
                    filePath,
                    code: diskCode,
                    host,
                    revisionCache: createRevisionDiagnosticsCache(),
                    readDiskFile: () => diskCode,
                    realpath: p => p,
                    maxDiskRetries: 2,
                }),
            (err: any) => err.pluginCode === "NEOSCRIPT_STALE_SNAPSHOT",
        );
        assert.equal(updates, 2);
        await session.close();
    });

    test("RevisionController.isKnownPriorSourceText matches symlink path when recorded under realpath", async () => {
        const symlinkPath = "/app/link.ts";
        const realPath = "/real/consumer.ts";
        const oldCode = "export const value = 1;\n";
        const newCode = "export const value = 2;\n";
        let currentCode = oldCode;

        const makeSnapshot = (v: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                version: v,
                program: {
                    getSourceFileNames: async () => [realPath],
                    getConfigFileNames: async () => [tsconfig],
                    getNeoscriptWatchInputs: async () => [
                        { kind: "alias", path: symlinkPath, target: realPath },
                    ],
                    getSourceFile: async (f: string) => (f === realPath ? { text: currentCode } : undefined),
                },
            }),
            async update() {
                currentCode = newCode;
                return makeSnapshot(v + 1);
            },
            dispose() {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(1),
                close: () => {},
            }),
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });
        const init = await controller.acquireCurrent();
        init.lease.release();

        await controller.notifyChange({ path: realPath, kind: "change" });
        assert.equal(controller.isKnownPriorSourceText(symlinkPath, oldCode), true);
        assert.equal(controller.isKnownPriorSourceText(symlinkPath, "export const mutated = 999;\n"), false);

        controller.close();
        await session.close();
    });

    test("RevisionController coalesces change-then-create into created only", async () => {
        const receivedNotifications: Array<any> = [];
        let releaseGate!: () => void;
        const gate = new Promise<void>(r => {
            releaseGate = r;
        });
        let started!: () => void;
        const startedPromise = new Promise<void>(r => {
            started = r;
        });
        let calls = 0;

        const makeSnapshot = (v: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                version: v,
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getNeoscriptWatchInputs: async () => [],
                },
            }),
            async update(params) {
                calls++;
                receivedNotifications.push(params.fileNotifications);
                if (calls === 1) {
                    started();
                    await gate;
                }
                return makeSnapshot(v + 1);
            },
            dispose() {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(1),
                close: () => {},
            }),
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });
        const initial = await controller.acquireCurrent();
        initial.lease.release();

        const p1 = controller.notifyChange({ path: "/app/other.ts", kind: "change" });
        await startedPromise;
        const p2 = controller.notifyChange({ path: filePath, kind: "change" });
        const p3 = controller.notifyChange({ path: filePath, kind: "create" });
        releaseGate();
        await Promise.all([p1, p2, p3]);

        assert.equal(calls, 2);
        const coalesced = receivedNotifications[1];
        assert.deepEqual(coalesced?.created, [filePath]);
        assert.equal(coalesced?.changed, undefined);
        assert.equal(coalesced?.deleted, undefined);

        controller.close();
        await session.close();
    });

    test("watch-mode disk refresh and prior-text check include realpath memberFileName for symlinked sources", async () => {
        const symlinkPath = "/app/link.ts";
        const realPath = "/real/consumer.ts";
        const codeV1 = "export const value = 1;\n";
        const codeV2 = "export const value = 2;\n";
        let snapshotText = codeV1;
        const notifiedEvents: Array<any> = [];
        const checkedPriorPaths: string[] = [];

        const makeSnapshot = (): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                program: {
                    getSourceFileNames: async () => [realPath],
                    getConfigFileNames: async () => [tsconfig],
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async (f: string) => (f === realPath ? { text: snapshotText } : undefined),
                    getJavaScriptEmit: async (files: readonly string[]) => ({
                        emitSkipped: false,
                        diagnostics: [],
                        outputFiles: new Map([
                            ["/real/consumer.js", { text: `${snapshotText}//# sourceMappingURL=consumer.js.map`, sourceFileName: files[0] }],
                            ["/real/consumer.js.map", {
                                text: JSON.stringify({
                                    version: 3,
                                    file: "consumer.js",
                                    sourceRoot: "",
                                    sources: ["consumer.ts"],
                                    sourcesContent: [snapshotText],
                                    names: [],
                                    mappings: "AAAA",
                                }),
                                sourceFileName: files[0],
                            }],
                        ]),
                    }),
                },
            }),
            update: async () => makeSnapshot(),
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnapshot(),
                close: () => {},
            }),
        });
        const guard: TransformRevisionGuard<any> = {
            async acquireCurrent() {
                const lease = await session.acquire();
                return { revision: 1, lease };
            },
            isCurrent: () => true,
            async notifyChange(ev) {
                const list = Array.isArray(ev) ? ev : [ev];
                notifiedEvents.push(...list);
                if (list.some(e => e.path === realPath)) {
                    snapshotText = codeV2;
                }
            },
            isKnownPriorSourceText(fp, text) {
                checkedPriorPaths.push(fp);
                return fp === realPath && text === codeV1;
            },
        };
        const host = {
            warn: () => {},
            error: (err: any): never => {
                throw new Error(`${err.pluginCode}: ${err.message}`);
            },
        };

        // Case 1: disk updated to codeV2 while snapshot has codeV1 -> must notify realPath too.
        const refreshed = await transformModuleWithRetry({
            session,
            revisionGuard: guard,
            tsconfigPath: tsconfig,
            filePath: symlinkPath,
            code: codeV2,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: () => codeV2,
            realpath: p => (p === symlinkPath ? realPath : p),
        });
        assert.match(refreshed.code, /export const value = 2;/);
        assert.ok(notifiedEvents.some(e => e.path === symlinkPath), `expected symlink path notification: ${JSON.stringify(notifiedEvents)}`);
        assert.ok(notifiedEvents.some(e => e.path === realPath), `expected realPath notification: ${JSON.stringify(notifiedEvents)}`);

        // Case 2: snapshot+disk have codeV2 while Vite passes prior codeV1 -> must check realPath too.
        const allowedPrior = await transformModuleWithRetry({
            session,
            revisionGuard: guard,
            tsconfigPath: tsconfig,
            filePath: symlinkPath,
            code: codeV1,
            host,
            revisionCache: createRevisionDiagnosticsCache(),
            readDiskFile: () => codeV2,
            realpath: p => (p === symlinkPath ? realPath : p),
        });
        assert.match(allowedPrior.code, /export const value = 2;/);
        assert.ok(checkedPriorPaths.includes(realPath), `expected isKnownPriorSourceText check on ${realPath}: ${JSON.stringify(checkedPriorPaths)}`);
        await session.close();
    });

    test("transport crash inside emitModule marks RevisionController for reopen and watch reconcile", async () => {
        const code = "export const value = 1;\n";
        let apiIndex = 0;
        let watchInputCalls = 0;
        const makeSnapshot = (idx: number): CompilerSnapshot<any> => ({
            getConfiguredProject: () => ({
                program: {
                    getSourceFileNames: async () => [filePath],
                    getConfigFileNames: async () => [tsconfig],
                    getNeoscriptWatchInputs: async () => {
                        watchInputCalls++;
                        return idx === 2
                            ? [{ kind: "file", path: "/shared/new-meta.data", exists: true }]
                            : [];
                    },
                    getCompilerOptions: () => ({
                        module: 99,
                        sourceMap: true,
                        inlineSourceMap: false,
                        neoscriptEnabled: true,
                    }),
                    getConfigFileParsingDiagnostics: async () => [],
                    getProgramDiagnostics: async () => [],
                    getSyntacticDiagnostics: async () => [],
                    getJavaScriptEmitDiagnostics: async () => [],
                    getSourceFile: async () => ({ text: code }),
                    getJavaScriptEmit: async () => {
                        if (idx === 1) {
                            throw new Error("Connection got disposed");
                        }
                        return {
                            emitSkipped: false,
                            diagnostics: [],
                            outputFiles: new Map([
                                ["/app/consumer.js", { text: `${code}//# sourceMappingURL=consumer.js.map`, sourceFileName: filePath }],
                                ["/app/consumer.js.map", {
                                    text: JSON.stringify({
                                        version: 3,
                                        sources: ["consumer.ts"],
                                        sourcesContent: [code],
                                        names: [],
                                        mappings: "AAAA",
                                    }),
                                    sourceFileName: filePath,
                                }],
                            ]),
                        };
                    },
                },
            }),
            update: async () => makeSnapshot(idx),
            dispose: () => {},
        });

        const session = new CompilerSession<any>({
            tsconfigPath: tsconfig,
            createApi: () => {
                apiIndex++;
                const idx = apiIndex;
                return {
                    createSnapshot: async () => makeSnapshot(idx),
                    close: () => {},
                };
            },
        });
        const controller = new RevisionController({ tsconfigPath: tsconfig, session });
        const host = {
            warn: () => {},
            error: (err: any): never => {
                throw new Error(`${err.pluginCode}: ${err.message}`);
            },
        };

        await assert.rejects(
            () =>
                transformModuleWithRetry({
                    session,
                    revisionGuard: controller,
                    tsconfigPath: tsconfig,
                    filePath,
                    code,
                    host,
                    revisionCache: createRevisionDiagnosticsCache(),
                    readDiskFile: () => code,
                    realpath: p => p,
                    maxAttempts: 1,
                }),
            /Connection got disposed/,
        );
        assert.equal(watchInputCalls, 1);

        // Next acquireCurrent() must reopen on a fresh API and reconcile watch inputs.
        const recovered = await controller.acquireCurrent();
        assert.equal(apiIndex, 2);
        assert.equal(watchInputCalls, 2);
        assert.equal(recovered.inputSet.matches("/shared/new-meta.data"), true);
        recovered.lease.release();

        controller.close();
        await session.close();
    });
});
