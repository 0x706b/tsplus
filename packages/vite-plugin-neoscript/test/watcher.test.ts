import assert from "node:assert/strict";
import { EventEmitter } from "node:events";
import {
    mkdirSync,
    mkdtempSync,
    realpathSync,
    renameSync,
    rmSync,
    symlinkSync,
    unlinkSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
    describe,
    test,
} from "node:test";
import { WatchInputSet } from "../dist/watch-inputs.js";
import {
    type WatchEvent,
    WatchManager,
} from "../dist/watcher.js";

function waitForEvent(
    events: WatchEvent[],
    predicate: (e: WatchEvent) => boolean,
    timeoutMs = 5000,
): Promise<WatchEvent> {
    const existing = events.find(predicate);
    if (existing) {
        return Promise.resolve(existing);
    }
    return new Promise((resolve, reject) => {
        const started = Date.now();
        const timer = setInterval(() => {
            const found = events.find(predicate);
            if (found) {
                clearInterval(timer);
                resolve(found);
            }
            else if (Date.now() - started > timeoutMs) {
                clearInterval(timer);
                reject(new Error(`Timed out waiting for watch event. Seen: ${JSON.stringify(events)}`));
            }
        }, 25);
    });
}

describe("WatchManager supplemental watches and ownership", () => {
    test("detects external metadata, node_modules install, empty typeRoot addition/removal, symlink recreation, and atomic rename", async t => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-watch-")));
        t.after(() => rmSync(root, { recursive: true, force: true }));
        const appDir = join(root, "app");
        const sharedDir = join(root, "shared");
        const extTypesDir = join(root, "ext-types");
        const nodeModulesDir = join(appDir, "node_modules");
        mkdirSync(appDir, { recursive: true });
        mkdirSync(sharedDir, { recursive: true });
        mkdirSync(extTypesDir, { recursive: true });
        mkdirSync(nodeModulesDir, { recursive: true });

        const tsconfig = join(appDir, "tsconfig.json");
        const targetMap = join(sharedDir, "maps.data");
        const linkMap = join(appDir, "maps.data");
        const missingPkgDir = join(nodeModulesDir, "missing-pkg");
        const missingPkgJson = join(missingPkgDir, "package.json");
        const ambientDir = join(extTypesDir, "ambient");
        const ambientPkgJson = join(ambientDir, "package.json");

        writeFileSync(tsconfig, "{}");
        writeFileSync(targetMap, '{"v":1}');
        symlinkSync(targetMap, linkMap);

        const events: WatchEvent[] = [];
        const manager = new WatchManager({
            tsconfigPath: tsconfig,
            onEvent: e => events.push(e),
        });
        t.after(() => manager.close());

        const inputs = new WatchInputSet({
            tsconfigPath: tsconfig,
            watchInputs: [
                { kind: "alias", path: linkMap as any, target: targetMap as any },
                { kind: "file", path: targetMap as any, exists: true },
                { kind: "directory", path: missingPkgDir as any, exists: false },
                { kind: "membership", path: extTypesDir as any, recursive: false },
            ],
        });
        const errs = manager.reconcile(inputs);
        assert.deepEqual(errs, []);

        // Verify bounded scopes: missingPkgDir watches its existing parent NON-recursively.
        assert.ok(
            !manager.activeTargets.some(tgt => tgt.dir === nodeModulesDir && tgt.recursive),
            "must NOT recursively watch ancestor of a missing lookup",
        );

        // Atomic replacement of external metadata.
        const tmpFile = join(sharedDir, "maps.data.tmp");
        writeFileSync(tmpFile, '{"v":2}');
        renameSync(tmpFile, targetMap);
        await waitForEvent(events, e => e.path === targetMap);

        // Symlink target deletion and recreation.
        events.length = 0;
        unlinkSync(targetMap);
        await waitForEvent(events, e => e.path === targetMap && e.kind === "delete");
        writeFileSync(targetMap, '{"v":3}');
        await waitForEvent(events, e => e.path === targetMap && (e.kind === "create" || e.kind === "change"));

        // Installing a previously missing type-only dependency under node_modules.
        events.length = 0;
        mkdirSync(missingPkgDir, { recursive: true });
        writeFileSync(missingPkgJson, '{"name":"missing-pkg"}');
        await waitForEvent(events, e => e.path === missingPkgDir || e.path === missingPkgJson);

        // Adding an ambient declaration package to an initially empty external type root.
        events.length = 0;
        mkdirSync(ambientDir, { recursive: true });
        writeFileSync(ambientPkgJson, '{"name":"ambient"}');
        await waitForEvent(events, e => e.path === ambientDir || e.path === ambientPkgJson);
        rmSync(ambientDir, { recursive: true, force: true });
        await waitForEvent(events, e => e.path === ambientDir && e.kind === "delete");
    });

    test("reports coverage error, recovers on reconcile, and preserves host watcher on close", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-watch-err-")));
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");

            let shouldFail = true;
            const hostEmitter = new EventEmitter();
            let hostListenerStillWorks = false;
            const hostWatcher = {
                on: (e: string, fn: (p: string) => void) => hostEmitter.on(e, fn),
                off: (e: string, fn: (p: string) => void) => hostEmitter.off(e, fn),
                add: () => {},
                unwatch: () => {},
            };
            hostWatcher.on("change", () => {
                hostListenerStillWorks = true;
            });

            const coverageErrors: string[] = [];
            let recovered = false;
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                hostWatcher,
                watchFn: () => {
                    if (shouldFail) {
                        throw new Error("ENOSPC: watch limit reached");
                    }
                    const fake = Object.assign(new EventEmitter(), { close() {} });
                    return fake as any;
                },
                onEvent: () => {},
                onCoverageError: err => coverageErrors.push(err.reason),
                onCoverageRecovered: () => {
                    recovered = true;
                },
            });

            const inputs = new WatchInputSet({ tsconfigPath: tsconfig });
            const errs = manager.reconcile(inputs);
            assert.equal(errs.length, 1);
            assert.equal(manager.hasCoverageError, true);
            assert.ok(coverageErrors[0].includes("ENOSPC"));

            shouldFail = false;
            const errs2 = manager.reconcile(inputs);
            assert.equal(errs2.length, 0);
            assert.equal(manager.hasCoverageError, false);
            assert.equal(recovered, true);

            manager.close();
            hostEmitter.emit("change", tsconfig);
            assert.equal(hostListenerStillWorks, true, "closing WatchManager must not affect host watcher");
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("does not emit duplicate event when reconcile() runs after hostWatcher event", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-dup-")));
        try {
            const tsconfig = join(root, "tsconfig.json");
            const file = join(root, "src.ts");
            writeFileSync(tsconfig, "{}");
            writeFileSync(file, "export const x = 1;\n");

            const hostEmitter = new EventEmitter();
            const hostWatcher = {
                on: (ev: string, fn: (p: string) => void) => hostEmitter.on(ev, fn),
                off: (ev: string, fn: (p: string) => void) => hostEmitter.off(ev, fn),
                add: () => {},
                unwatch: () => {},
            };
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                hostWatcher,
                watchFn: () => Object.assign(new EventEmitter(), { close() {} }) as any,
                onEvent: e => events.push(e),
            });

            const inputs = new WatchInputSet({
                tsconfigPath: tsconfig,
                sourceFileNames: [file],
            });
            manager.reconcile(inputs);

            writeFileSync(file, "export const x = 2222;\n");
            hostEmitter.emit("change", file);
            assert.equal(events.length, 1);

            manager.reconcile(inputs);
            assert.equal(events.length, 1, "reconcile() must not emit a duplicate event for a change already seen by hostWatcher");

            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("keeps previous watches active when installing a replacement watch fails", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-keep-")));
        const dirA = join(root, "a");
        const dirB = join(root, "b");
        try {
            const tsconfig = join(root, "tsconfig.json");
            const fileA = join(dirA, "a.ts");
            const fileB = join(dirB, "b.ts");
            writeFileSync(tsconfig, "{}");
            mkdirSync(dirA, { recursive: true });
            mkdirSync(dirB, { recursive: true });
            writeFileSync(fileA, "export const a = 1;\n");
            writeFileSync(fileB, "export const b = 1;\n");

            const closedDirs: string[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: dir => {
                    if (dir === dirB) {
                        throw new Error("EACCES");
                    }
                    return Object.assign(new EventEmitter(), {
                        close() {
                            closedDirs.push(dir);
                        },
                    }) as any;
                },
                onEvent: () => {},
            });

            assert.equal(manager.reconcile(new WatchInputSet({ tsconfigPath: tsconfig, sourceFileNames: [fileA] })).length, 0);
            const errs = manager.reconcile(new WatchInputSet({ tsconfigPath: tsconfig, sourceFileNames: [fileB] }));
            assert.equal(errs.length, 1);
            assert.ok(!closedDirs.includes(dirA), "working previous watch must stay open when replacement fails");
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("emits create event when a child appears in a membership directory during reconcile", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-mem-")));
        const srcDir = join(root, "src");
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            mkdirSync(srcDir, { recursive: true });

            const events: WatchEvent[] = [];
            let created = false;
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: dir => {
                    if (dir === srcDir && !created) {
                        created = true;
                        writeFileSync(join(srcDir, "new.ts"), "export const n = 1;\n");
                    }
                    return Object.assign(new EventEmitter(), { close() {} }) as any;
                },
                onEvent: e => events.push(e),
            });

            manager.reconcile(
                new WatchInputSet({
                    tsconfigPath: tsconfig,
                    watchInputs: [{ kind: "membership", path: srcDir as any, recursive: true }],
                }),
            );
            assert.ok(events.some(e => e.kind === "create" && e.path === join(srcDir, "new.ts")), `expected create event, got: ${JSON.stringify(events)}`);
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("ambiguous fs.watch event with null filename diffs membership directories", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-null-")));
        const srcDir = join(root, "src");
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            mkdirSync(srcDir, { recursive: true });

            const listeners = new Map<string, (eventType: string, filename: string | Buffer | null) => void>();
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: (dir, _opts, listener) => {
                    listeners.set(dir, listener);
                    return Object.assign(new EventEmitter(), { close() {} }) as any;
                },
                onEvent: e => events.push(e),
            });

            manager.reconcile(
                new WatchInputSet({
                    tsconfigPath: tsconfig,
                    watchInputs: [{ kind: "membership", path: srcDir as any, recursive: true }],
                }),
            );

            writeFileSync(join(srcDir, "added.ts"), "export const a = 1;\n");
            listeners.get(srcDir)?.("rename", null);
            assert.ok(events.some(e => e.kind === "create" && e.path === join(srcDir, "added.ts")), `expected create event, got: ${JSON.stringify(events)}`);
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("never calls hostWatcher.unwatch() on reconcile() or close()", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-unwatch-")));
        try {
            const tsconfig = join(root, "tsconfig.json");
            const fileA = join(root, "a.ts");
            const fileB = join(root, "b.ts");
            writeFileSync(tsconfig, "{}");
            writeFileSync(fileA, "export const a = 1;\n");
            writeFileSync(fileB, "export const b = 1;\n");

            const hostEmitter = new EventEmitter();
            const unwatched: string[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                hostWatcher: {
                    on: (ev, fn) => hostEmitter.on(ev, fn),
                    off: (ev, fn) => hostEmitter.off(ev, fn),
                    add: () => {},
                    unwatch: p => {
                        if (typeof p === "string") {
                            unwatched.push(p);
                        }
                        else {
                            unwatched.push(...p);
                        }
                    },
                },
                watchFn: () => Object.assign(new EventEmitter(), { close() {} }) as any,
                onEvent: () => {},
            });

            manager.reconcile(new WatchInputSet({ tsconfigPath: tsconfig, sourceFileNames: [fileA] }));
            manager.reconcile(new WatchInputSet({ tsconfigPath: tsconfig, sourceFileNames: [fileB] }));
            manager.close();

            assert.deepEqual(unwatched, [], "WatchManager must not call hostWatcher.unwatch() on host-owned Chokidar");
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("recursive membership diff detects nested file added under existing subdirectory", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-nested-")));
        const srcDir = join(root, "src");
        const subDir = join(srcDir, "sub");
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            mkdirSync(subDir, { recursive: true });

            const listeners = new Map<string, (eventType: string, filename: string | Buffer | null) => void>();
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: (dir, _opts, listener) => {
                    listeners.set(dir, listener);
                    return Object.assign(new EventEmitter(), { close() {} }) as any;
                },
                onEvent: e => events.push(e),
            });

            manager.reconcile(
                new WatchInputSet({
                    tsconfigPath: tsconfig,
                    watchInputs: [{ kind: "membership", path: srcDir as any, recursive: true }],
                }),
            );

            writeFileSync(join(subDir, "new-provider.ts"), "export const p = 1;\n");
            listeners.get(srcDir)?.("rename", null);
            assert.ok(
                events.some(e => e.kind === "create" && e.path === join(subDir, "new-provider.ts")),
                `expected nested create event, got: ${JSON.stringify(events)}`,
            );
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("reconcile() does not re-emit a membership create event already observed by hostWatcher", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-mem-dedup-")));
        const srcDir = join(root, "src");
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            mkdirSync(srcDir, { recursive: true });

            const hostEmitter = new EventEmitter();
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                hostWatcher: {
                    on: (ev, fn) => hostEmitter.on(ev, fn),
                    off: (ev, fn) => hostEmitter.off(ev, fn),
                    add: () => {},
                },
                watchFn: () => Object.assign(new EventEmitter(), { close() {} }) as any,
                onEvent: e => events.push(e),
            });

            const inputs = new WatchInputSet({
                tsconfigPath: tsconfig,
                watchInputs: [{ kind: "membership", path: srcDir as any, recursive: true }],
            });
            manager.reconcile(inputs);

            const created = join(srcDir, "extra.ts");
            writeFileSync(created, "export const e = 1;\n");
            hostEmitter.emit("add", created);
            assert.equal(events.length, 1);

            manager.reconcile(inputs);
            assert.equal(events.length, 1, "reconcile() must not re-emit create event already observed by hostWatcher");
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("recursive root membership does not watch or emit events for unrelated node_modules files", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-nm-")));
        const nmDir = join(root, "node_modules");
        const unrelatedDir = join(nmDir, "unrelated");
        try {
            const tsconfig = join(root, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            mkdirSync(unrelatedDir, { recursive: true });

            const watchedDirs: string[] = [];
            const listeners = new Map<string, (eventType: string, filename: string | Buffer | null) => void>();
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: (dir, _opts, listener) => {
                    watchedDirs.push(dir);
                    listeners.set(dir, listener);
                    return Object.assign(new EventEmitter(), { close() {} }) as any;
                },
                onEvent: e => events.push(e),
            });

            const inputs = new WatchInputSet({
                tsconfigPath: tsconfig,
                watchInputs: [{ kind: "membership", path: root as any, recursive: true }],
            });
            manager.reconcile(inputs);

            assert.ok(!watchedDirs.includes(nmDir), "must not watch node_modules for recursive root membership");
            assert.ok(!watchedDirs.includes(unrelatedDir), "must not watch node_modules/unrelated");

            writeFileSync(join(unrelatedDir, "index.js"), "module.exports = 1;\n");
            manager.reconcile(inputs);
            listeners.get(root)?.("rename", null);
            assert.equal(events.length, 0, `unexpected events for unrelated node_modules file: ${JSON.stringify(events)}`);
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("detects external ancestor directory removal, recreation, and subsequent file edits", async () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-anc-")));
        const appDir = join(root, "app");
        const sharedDir = join(root, "shared");
        const mapsFile = join(sharedDir, "maps.data");
        try {
            mkdirSync(appDir, { recursive: true });
            mkdirSync(sharedDir, { recursive: true });
            const tsconfig = join(appDir, "tsconfig.json");
            writeFileSync(tsconfig, "{}");
            writeFileSync(mapsFile, "v1");

            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                onEvent: e => events.push(e),
            });

            const inputs = new WatchInputSet({
                tsconfigPath: tsconfig,
                watchInputs: [{ kind: "file", path: mapsFile as any, exists: true }],
            });
            manager.reconcile(inputs);

            // Remove the entire external ancestor directory.
            rmSync(sharedDir, { recursive: true, force: true });
            await waitForEvent(events, e => e.kind === "delete" && (e.path === sharedDir || e.path === mapsFile));
            manager.reconcile(inputs);

            // Recreate ancestor directory and restore the tracked file.
            mkdirSync(sharedDir, { recursive: true });
            writeFileSync(mapsFile, "v2");
            await waitForEvent(events, e => (e.kind === "create" || e.kind === "change") && (e.path === sharedDir || e.path === mapsFile));
            manager.reconcile(inputs);

            const countBeforeEdit = events.length;
            writeFileSync(mapsFile, "v3-updated");
            await waitForEvent(events, e => e.path === mapsFile && events.indexOf(e) >= countBeforeEdit);
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });

    test("creating a dangling symlink emits create instead of delete", () => {
        const root = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-wm-dangle-")));
        const appDir = join(root, "app");
        const linkPath = join(appDir, "maps.data");
        try {
            mkdirSync(appDir, { recursive: true });
            const tsconfig = join(appDir, "tsconfig.json");
            writeFileSync(tsconfig, "{}");

            const listeners = new Map<string, (eventType: string, filename: string | Buffer | null) => void>();
            const events: WatchEvent[] = [];
            const manager = new WatchManager({
                tsconfigPath: tsconfig,
                watchFn: (dir, _opts, listener) => {
                    listeners.set(dir, listener);
                    return Object.assign(new EventEmitter(), { close() {} }) as any;
                },
                onEvent: e => events.push(e),
            });

            manager.reconcile(
                new WatchInputSet({
                    tsconfigPath: tsconfig,
                    watchInputs: [{ kind: "file", path: linkPath as any, exists: false }],
                }),
            );

            symlinkSync(join(root, "missing-target.data"), linkPath);
            listeners.get(appDir)?.("rename", "maps.data");
            assert.ok(
                events.some(e => e.path === linkPath && e.kind === "create"),
                `expected create event for dangling symlink, got: ${JSON.stringify(events)}`,
            );
            assert.ok(
                !events.some(e => e.path === linkPath && e.kind === "delete"),
                `dangling symlink must not emit delete event: ${JSON.stringify(events)}`,
            );
            manager.close();
        }
        finally {
            rmSync(root, { recursive: true, force: true });
        }
    });
});
