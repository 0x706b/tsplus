import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import {
    cpSync,
    mkdtempSync,
    realpathSync,
    rmSync,
    symlinkSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
    describe,
    test,
} from "node:test";
import { startVitest } from "vitest/node";
import neoscript, { VitestWatchCoordinator } from "../dist/index.js";
import {
    BASIC_FIXTURE_DIR,
    REPO_ROOT,
} from "./helpers.ts";

function copyFixture(prefix: string): string {
    const dir = realpathSync(mkdtempSync(join(tmpdir(), prefix)));
    cpSync(BASIC_FIXTURE_DIR, dir, { recursive: true });
    symlinkSync(join(REPO_ROOT, "node_modules"), join(dir, "node_modules"));
    return dir;
}

async function waitForCondition(fn: () => boolean, timeoutMs = 10000, label = "condition"): Promise<void> {
    const start = Date.now();
    while (!fn()) {
        if (Date.now() - start > timeoutMs) {
            throw new Error(`Timed out waiting for ${label}`);
        }
        await new Promise(r => setTimeout(r, 40));
    }
}

describe("Vitest 4 watch mode selection, invalidation, and rerun coordination", () => {
    test("coordinator preserves live filenamePattern, invalidates recorded files, and serializes overlapping reruns", async () => {
        const events: string[] = [];
        let runInProgress = false;
        let releaseRun!: () => void;
        const firstRunStarted = new Promise<void>(r => {
            releaseRun = r;
        });
        let continueRun!: () => void;
        const runGate = new Promise<void>(r => {
            continueRun = r;
        });
        let rerunCount = 0;

        const coordinator = new VitestWatchCoordinator({
            getRecordedFilePaths: () => ["/app/src/consumer.ts", "/app/test/consumer.test.ts"],
            vitest: {
                filenamePattern: ["consumer.test.ts"],
                async waitForTestRunEnd() {
                    if (runInProgress) {
                        await runGate;
                    }
                },
                invalidateFile(fp) {
                    events.push(`invalidate:${fp}`);
                },
                async getRelevantTestSpecifications(filters) {
                    events.push(`select:${JSON.stringify(filters)}`);
                    return [{ moduleId: "/app/test/consumer.test.ts" }];
                },
                async rerunTestSpecifications(specs) {
                    rerunCount++;
                    events.push(`rerun:${specs.map(s => s.moduleId).join(",")}`);
                    if (rerunCount === 1) {
                        runInProgress = true;
                        releaseRun();
                        await runGate;
                        runInProgress = false;
                    }
                },
            },
        });

        const p1 = coordinator.scheduleRerun();
        await firstRunStarted;
        // Edit arrives during active rerun -> triggers one follow-up pass.
        const p2 = coordinator.scheduleRerun();
        continueRun();
        await Promise.all([p1, p2]);

        assert.equal(rerunCount, 2);
        assert.ok(events.includes('select:["consumer.test.ts"]'));
        assert.ok(events.includes("invalidate:/app/src/consumer.ts"));
        assert.ok(events.includes("invalidate:/app/test/consumer.test.ts"));
        assert.ok(!events.some(e => e.includes("other.test.ts")));
        coordinator.close();
    });

    test("coordinator does not fall back to stale specs when getRelevantTestSpecifications returns empty", async () => {
        let returnEmpty = false;
        let rerunCount = 0;
        const coordinator = new VitestWatchCoordinator({
            getRecordedFilePaths: () => ["/app/src/consumer.ts"],
            vitest: {
                filenamePattern: ["consumer.test.ts"],
                async getRelevantTestSpecifications() {
                    return returnEmpty ? [] : [{ moduleId: "/app/test/consumer.test.ts" }];
                },
                async rerunTestSpecifications() {
                    rerunCount++;
                },
            },
        });

        await coordinator.scheduleRerun();
        assert.equal(rerunCount, 1);

        returnEmpty = true;
        await coordinator.scheduleRerun();
        assert.equal(rerunCount, 1, "must not rerun stale captured specs when live filter matches nothing");
        coordinator.close();
    });

    test("watch mode reruns only selected filtered tests on unimported provider edit, metadata change, and error recovery", async t => {
        const dir = copyFixture("vite-plugin-neoscript-vitest-watch-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const providersPath = join(dir, "src", "providers.ts");
        const configMetaPath = join(dir, "neoscript.config.json");
        const markerPath = join(dir, "observed.json");

        writeFileSync(
            join(dir, "test", "consumer.test.ts"),
            `import { writeFileSync } from "node:fs";
import { expect, test } from "vitest";
import { runFixture } from "../src/consumer.js";

test("selected-case", () => {
    const res = runFixture();
    writeFileSync(${JSON.stringify(markerPath)}, JSON.stringify(res));
    expect(typeof res.fluent).toBe("number");
});

test("excluded-case", () => {
    writeFileSync(${JSON.stringify(join(dir, "excluded.marker"))}, "SHOULD_NOT_RUN");
    expect(true).toBe(true);
});
`,
        );

        writeFileSync(
            join(dir, "test", "other.test.ts"),
            `import { writeFileSync } from "node:fs";
import { expect, test } from "vitest";

test("selected-case", () => {
    writeFileSync(${JSON.stringify(join(dir, "other.marker"))}, "SHOULD_NOT_RUN");
    expect(true).toBe(true);
});
`,
        );

        const { existsSync, readFileSync } = await import("node:fs");
        const tsconfigPath = join(dir, "tsconfig.json");
        const tsconfig = JSON.parse(readFileSync(tsconfigPath, "utf8"));
        tsconfig.compilerOptions.types = ["node"];
        writeFileSync(tsconfigPath, JSON.stringify(tsconfig));
        const prevExitCode = process.exitCode;
        const vitest = await startVitest(
            "test",
            ["consumer.test.ts"],
            {
                root: dir,
                watch: true,
                config: false,
                testNamePattern: "selected-case",
                reporters: [],
            },
            {
                configFile: false,
                plugins: [neoscript()],
            },
        );
        assert.ok(vitest);
        try {
            const readObserved = () => (existsSync(markerPath) ? JSON.parse(readFileSync(markerPath, "utf8")) : undefined);
            await waitForCondition(() => readObserved()?.fluent === 5, 10000, "initial run fluent === 5");
            assert.equal(existsSync(join(dir, "other.marker")), false, "unselected test file must not run");
            assert.equal(existsSync(join(dir, "excluded.marker")), false, "unselected test name must not run");

            // 1. Edit unimported provider.
            writeFileSync(
                providersPath,
                `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add */
export function add(self: Box, n: number): Box { return { value: self.value + n * 10 }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "watch-edited" };
`,
            );
            await waitForCondition(() => readObserved()?.fluent === 32 && readObserved()?.evidence === "watch-edited", 10000, "provider edit rerun");
            assert.equal(existsSync(join(dir, "other.marker")), false, "rerun must not widen file selection");
            assert.equal(existsSync(join(dir, "excluded.marker")), false, "rerun must preserve testNamePattern");

            // 2. Break provider, then recover without restarting Vitest.
            writeFileSync(providersPath, `export const broken = ;\n`);
            await new Promise(r => setTimeout(r, 250));
            writeFileSync(
                providersPath,
                `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add */
export function add(self: Box, n: number): Box { return { value: self.value + n + 50 }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "watch-recovered" };
`,
            );
            await waitForCondition(() => readObserved()?.fluent === 55 && readObserved()?.evidence === "watch-recovered", 10000, "recovery rerun");

            // 3. Touch external neoscript metadata (neoscript.config.json) with valid updated mapping.
            // Remove marker first so waitForCondition only succeeds after Vitest actually reruns.
            rmSync(markerPath, { force: true });
            writeFileSync(
                configMetaPath,
                JSON.stringify({
                    importMap: {
                        ".*[/\\\\]src[/\\\\](.+)\\.ts$": "#app/$1",
                    },
                }),
            );
            await waitForCondition(() => readObserved()?.fluent === 55, 10000, "metadata update settled");
            assert.equal(existsSync(join(dir, "other.marker")), false);
            assert.equal(existsSync(join(dir, "excluded.marker")), false);
        }
        finally {
            await vitest.waitForTestRunEnd();
            await new Promise(r => setTimeout(r, 150));
            await vitest.waitForTestRunEnd();
            await vitest.close();
            process.exitCode = prevExitCode;
        }
    });

    test("rejects Vitest experimental.fsModuleCache during startup", async t => {
        const dir = copyFixture("vite-plugin-neoscript-vitest-cache-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        await assert.rejects(
            () =>
                startVitest(
                    "test",
                    [],
                    {
                        root: dir,
                        watch: false,
                        config: false,
                        reporters: [],
                        experimental: { fsModuleCache: true },
                    },
                    {
                        configFile: false,
                        plugins: [neoscript()],
                    },
                ),
            /fsModuleCache/i,
        );
    });

    test("configureServer before configureVitest does not start browser-dev watchers or send full-reload", async () => {
        for (const watch of [false, true]) {
            const plugin = neoscript();
            const wsMessages: unknown[] = [];
            const watcher = Object.assign(new EventEmitter(), { add() {}, unwatch() {} });
            const server = {
                config: { plugins: [{ name: "vitest" }] },
                watcher,
                ws: { send: (msg: unknown) => wsMessages.push(msg) },
                environments: { client: { moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} } } },
                moduleGraph: { getModuleById: () => undefined, getModulesByFile: () => undefined, invalidateModule() {} },
            };
            (plugin as any).configResolved({ root: "/app", command: "serve", build: {} });
            (plugin as any).configureServer(server);
            assert.equal(watcher.listenerCount("change"), 0, `configureServer must not attach browser watcher in Vitest (watch=${watch})`);

            let closeCb: (() => void | Promise<void>) | undefined;
            (plugin as any).configureVitest({
                vitest: {
                    config: { watch },
                    onClose(fn: () => void | Promise<void>) {
                        closeCb = fn;
                    },
                },
                project: { config: { watch }, vite: { watcher } },
            });
            if (!watch) {
                assert.equal(watcher.listenerCount("change"), 0, "one-shot Vitest must not leave watch listeners active");
            }
            assert.deepEqual(wsMessages, []);
            await closeCb?.();
            assert.equal(watcher.listenerCount("change"), 0, "listeners must be detached after close");
        }
    });

    test("Vitest watch coverage error invalidates recorded files and logs failure", async () => {
        const plugin = neoscript();
        const invalidated: string[] = [];
        const errors: string[] = [];
        const origConsoleError = console.error;
        const origStart = (await import("../dist/revision.js")).RevisionController.prototype.start;
        let onCoverageError: ((err: { path: string; reason: string; }) => void) | undefined;
        (await import("../dist/revision.js")).RevisionController.prototype.start = async function (this: any) {
            onCoverageError = this.watchManager?.onCoverageError;
        };
        console.error = (...args: unknown[]) => {
            errors.push(args.map(String).join(" "));
        };
        try {
            (plugin as any).configResolved({ root: "/app", command: "serve", build: {} });
            const watcher = Object.assign(new EventEmitter(), { add() {}, unwatch() {} });
            let closeCb: (() => void | Promise<void>) | undefined;
            (plugin as any).configureVitest({
                vitest: {
                    config: { watch: true },
                    invalidateFile: (fp: string) => invalidated.push(fp),
                    onClose(fn: () => void | Promise<void>) {
                        closeCb = fn;
                    },
                },
                project: { config: { watch: true }, vite: { watcher } },
            });
            // Trigger coverage error BEFORE requesting /app/src/a.ts, then verify it is still recorded and invalidated.
            assert.ok(onCoverageError);
            onCoverageError({ path: "/app/src", reason: "ENOSPC" });
            const ctx = {
                warn() {},
                error(err: any): never {
                    const e = new Error(err.message);
                    (e as any).pluginCode = err.pluginCode;
                    throw e;
                },
            };
            await assert.rejects(
                () => (plugin as any).transform.call(ctx, "export const x = 1;", "/app/src/a.ts"),
                (err: any) => err.pluginCode === "NEOSCRIPT_WATCH_COVERAGE",
            );
            onCoverageError({ path: "/app/src", reason: "ENOSPC" });
            assert.ok(invalidated.includes("/app/src/a.ts"), `expected /app/src/a.ts to be invalidated, got: ${JSON.stringify(invalidated)}`);
            assert.ok(errors.some(m => m.includes("/app/src") && m.includes("ENOSPC")), `expected logged coverage error, got: ${JSON.stringify(errors)}`);
            await closeCb?.();
        }
        finally {
            console.error = origConsoleError;
            (await import("../dist/revision.js")).RevisionController.prototype.start = origStart;
        }
    });
});
