import assert from "node:assert/strict";
import {
    describe,
    test,
} from "node:test";
import {
    type CompilerApi,
    CompilerSession,
    type CompilerSnapshot,
} from "../dist/index.js";

interface FakeProject {
    readonly id: string;
}

function makeFakeSnapshot(
    id: string,
    tsconfigPath: string,
    events: string[],
    options?: {
        missingProject?: boolean;
        onUpdate?: (params: unknown) => Promise<CompilerSnapshot<FakeProject>>;
    },
): CompilerSnapshot<FakeProject> {
    const snapshot: CompilerSnapshot<FakeProject> = {
        getConfiguredProject(configFile: string) {
            if (options?.missingProject || configFile !== tsconfigPath) {
                return undefined;
            }
            return { id };
        },
        async update(params) {
            if (options?.onUpdate) {
                return options.onUpdate(params);
            }
            events.push(`update:${id}`);
            return snapshot;
        },
        dispose() {
            events.push(`dispose:${id}`);
        },
    };
    return snapshot;
}

describe("CompilerSession lifecycle", () => {
    const tsconfig = "/app/tsconfig.json";

    test("reuses one compiler process and shares concurrent initialization", async () => {
        let createApiCalls = 0;
        let createSnapshotCalls = 0;
        const events: string[] = [];

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi() {
                createApiCalls++;
                const api: CompilerApi<FakeProject> = {
                    async createSnapshot() {
                        createSnapshotCalls++;
                        await new Promise(r => setTimeout(r, 15));
                        return makeFakeSnapshot("s1", tsconfig, events);
                    },
                    close() {
                        events.push("close:api1");
                    },
                };
                return api;
            },
        });

        const [a, b, c] = await Promise.all([session.acquire(), session.acquire(), session.acquire()]);
        assert.equal(createApiCalls, 1);
        assert.equal(createSnapshotCalls, 1);
        assert.equal(a.project.id, "s1");
        assert.equal(b.snapshot, a.snapshot);
        assert.equal(c.snapshot, a.snapshot);
        a.release();
        b.release();
        c.release();

        const d = await session.acquire();
        assert.equal(createApiCalls, 1);
        assert.equal(createSnapshotCalls, 1);
        d.release();

        await session.close();
        assert.deepEqual(events, ["dispose:s1", "close:api1"]);
    });

    test("no-op same-object update never disposes live snapshot; replaced snapshot waits for last lease", async () => {
        const events: string[] = [];
        let s1!: CompilerSnapshot<FakeProject>;
        let s2!: CompilerSnapshot<FakeProject>;
        let updateMode: "noop" | "replace" = "noop";

        s1 = makeFakeSnapshot("s1", tsconfig, events, {
            async onUpdate() {
                if (updateMode === "noop") {
                    events.push("update:noop");
                    return s1;
                }
                events.push("update:replace");
                return s2;
            },
        });
        s2 = makeFakeSnapshot("s2", tsconfig, events);

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => s1,
                close: () => {
                    events.push("close");
                },
            }),
        });

        const lease1 = await session.acquire();
        const noopLease = await session.update({});
        assert.equal(noopLease.snapshot, s1);
        assert.ok(!events.includes("dispose:s1"), "same-object update must never dispose live snapshot");
        noopLease.release();
        assert.ok(!events.includes("dispose:s1"));

        updateMode = "replace";
        const lease2 = await session.update({});
        assert.equal(lease2.snapshot, s2);
        // lease1 still holds s1, so s1 must NOT be disposed yet.
        assert.ok(!events.includes("dispose:s1"), "old snapshot must stay alive while leased");
        lease1.release();
        assert.ok(events.includes("dispose:s1"), "old snapshot must dispose once last lease releases");

        lease2.release();
        await session.close();
        assert.ok(events.includes("dispose:s2"));
        assert.ok(events.includes("close"));
    });

    test("partial initialization failure cleans up resources and allows retry", async () => {
        const events: string[] = [];
        let attempt = 0;

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi() {
                attempt++;
                const n = attempt;
                return {
                    async createSnapshot() {
                        if (n === 1) {
                            return makeFakeSnapshot("bad", tsconfig, events, { missingProject: true });
                        }
                        return makeFakeSnapshot("good", tsconfig, events);
                    },
                    close() {
                        events.push(`close:api${n}`);
                    },
                };
            },
        });

        await assert.rejects(() => session.acquire(), /could not be opened/);
        assert.deepEqual(events, ["dispose:bad", "close:api1"]);

        const lease = await session.acquire();
        assert.equal(lease.project.id, "good");
        lease.release();
        await session.close();
        assert.deepEqual(events, ["dispose:bad", "close:api1", "dispose:good", "close:api2"]);
    });

    test("transport failure resets session and succeeds on fresh retry", async () => {
        const events: string[] = [];
        let apiIndex = 0;

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi() {
                apiIndex++;
                const n = apiIndex;
                return {
                    async createSnapshot() {
                        return makeFakeSnapshot(`s${n}`, tsconfig, events, {
                            async onUpdate() {
                                if (n === 1) {
                                    throw new Error("Connection got disposed");
                                }
                                return makeFakeSnapshot(`s${n}-updated`, tsconfig, events);
                            },
                        });
                    },
                    close() {
                        events.push(`close:api${n}`);
                    },
                };
            },
        });

        const first = await session.acquire();
        first.release();

        await assert.rejects(() => session.update({}), /Connection got disposed/);
        assert.ok(events.includes("dispose:s1"));
        assert.ok(events.includes("close:api1"));

        const recovered = await session.acquire();
        assert.equal(recovered.project.id, "s2");
        recovered.release();

        const updated = await session.update({});
        assert.equal(updated.project.id, "s2-updated");
        updated.release();

        // Close is idempotent.
        await Promise.all([session.close(), session.close()]);
        assert.equal(events.filter(e => e === "close:api2").length, 1);
        await assert.rejects(() => session.acquire(), /closed/);
    });

    test("serializes concurrent update() calls so the second sees the first snapshot", async () => {
        const events: string[] = [];
        let releaseFirst!: () => void;
        const firstGate = new Promise<void>(resolve => {
            releaseFirst = resolve;
        });
        let firstStarted!: () => void;
        const firstStartedPromise = new Promise<void>(resolve => {
            firstStarted = resolve;
        });

        const makeSnap = (id: string): CompilerSnapshot<FakeProject> => ({
            getConfiguredProject: () => ({ id }),
            async update() {
                events.push(`start:${id}`);
                if (id === "s0") {
                    firstStarted();
                    await firstGate;
                    events.push(`end:${id}`);
                    return makeSnap("s1");
                }
                events.push(`end:${id}`);
                return makeSnap("s2");
            },
            dispose() {
                events.push(`dispose:${id}`);
            },
        });

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                createSnapshot: async () => makeSnap("s0"),
                getCanonicalFileName: f => f.toLowerCase(),
                close: () => {},
            }),
        });

        const initial = await session.acquire();
        assert.equal(initial.caseSensitive, false);
        initial.release();

        const p1 = session.update({ fileNotifications: { changed: ["/app/a.ts" as any] } });
        const p2 = session.update({ fileNotifications: { changed: ["/app/b.ts" as any] } });

        await firstStartedPromise;
        assert.deepEqual(events, ["start:s0"], "second update must wait until first update finishes");

        releaseFirst();
        const [l1, l2] = await Promise.all([p1, p2]);
        assert.equal(l1.project.id, "s1");
        assert.equal(l2.project.id, "s2");
        assert.deepEqual(events, ["start:s0", "end:s0", "dispose:s0", "start:s1", "end:s1"]);
        l1.release();
        assert.ok(events.includes("dispose:s1"), "s1 disposes once l1 releases");
        l2.release();
        await session.close();
    });

    test("close() waits for an in-flight createApi startup to finish and close", async () => {
        const events: string[] = [];
        let releaseApi!: () => void;
        const apiGate = new Promise<void>(resolve => {
            releaseApi = resolve;
        });

        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            async createApi() {
                events.push("createApi:start");
                await apiGate;
                events.push("createApi:end");
                return {
                    createSnapshot: async () => makeFakeSnapshot("s1", tsconfig, events),
                    close() {
                        events.push("api:close");
                    },
                };
            },
        });

        const acquirePromise = session.acquire().catch(() => undefined);
        const closePromise = session.close();
        let closeResolved = false;
        void closePromise.then(() => {
            closeResolved = true;
        });

        await Promise.resolve();
        await Promise.resolve();
        assert.equal(closeResolved, false, "close() must not resolve while startup is still in flight");

        releaseApi();
        await Promise.all([acquirePromise, closePromise]);
        assert.equal(closeResolved, true);
        assert.deepEqual(events, ["createApi:start", "createApi:end", "api:close"]);
    });

    test("update({ reopen: true }) after failed startup creates only one snapshot", async () => {
        const events: string[] = [];
        let createSnapshotCalls = 0;
        let failInit = true;
        const session = new CompilerSession<FakeProject>({
            tsconfigPath: tsconfig,
            createApi: () => ({
                async createSnapshot() {
                    createSnapshotCalls++;
                    if (failInit) {
                        throw new Error("broken tsconfig");
                    }
                    return makeFakeSnapshot("recovered", tsconfig, events);
                },
                close() {},
            }),
        });

        await assert.rejects(() => session.acquire(), /broken tsconfig/);
        assert.equal(createSnapshotCalls, 1);

        failInit = false;
        const lease = await session.update({ reopen: true });
        assert.equal(lease.project.id, "recovered");
        assert.equal(createSnapshotCalls, 2, "recovery reopen must not create a duplicate snapshot");
        lease.release();
        await session.close();
    });
});
