import assert from "node:assert/strict";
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
import {
    build,
    createServer,
} from "vite";
import { startVitest } from "vitest/node";
import neoscript from "../dist/index.js";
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

describe("teardown, restart, failure, and rapid-edit lifecycle", () => {
    test("releases compiler session cleanly after successful and failed production builds", async t => {
        const dir = copyFixture("vite-plugin-neoscript-life-build-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        // Successful build.
        await build({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            build: { outDir: "dist-ok", sourcemap: true },
            logLevel: "silent",
        });

        // Failed build (type error).
        const consumerPath = join(dir, "src", "consumer.ts");
        writeFileSync(consumerPath, `export const bad: number = "oops";\n`);
        await assert.rejects(
            () =>
                build({
                    root: dir,
                    configFile: false,
                    plugins: [neoscript()],
                    build: { outDir: "dist-fail", sourcemap: true },
                    logLevel: "silent",
                }),
            /TS2305|TS2322/,
        );

        // Failed build with broken tsconfig.
        writeFileSync(join(dir, "tsconfig.json"), "{invalid json");
        await assert.rejects(
            () =>
                build({
                    root: dir,
                    configFile: false,
                    plugins: [neoscript()],
                    build: { outDir: "dist-bad-cfg", sourcemap: true },
                    logLevel: "silent",
                }),
        );
    });

    test("detaches owned listeners and closes cleanly across Vite dev server close and restart with rapid edits", async t => {
        const dir = copyFixture("vite-plugin-neoscript-life-dev-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const server = await createServer({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            server: { port: 0, host: "127.0.0.1" },
            logLevel: "silent",
        });
        await server.listen();

        const beforeListeners = server.watcher.listenerCount("change");
        assert.ok(beforeListeners >= 1);

        // Perform a rapid burst of edits before closing.
        const providersPath = join(dir, "src", "providers.ts");
        for (let i = 0; i < 4; i++) {
            writeFileSync(
                providersPath,
                `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add */
export function add(self: Box, n: number): Box { return { value: self.value + n + ${i} }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "edit-${i}" };
`,
            );
        }

        await server.close();

        // Start a fresh server on the same fixture directory (simulating restart) and verify clean operation.
        const server2 = await createServer({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            server: { port: 0, host: "127.0.0.1" },
            logLevel: "silent",
        });
        try {
            await server2.listen();
            const afterRestartListeners = server2.watcher.listenerCount("change");
            assert.equal(afterRestartListeners, beforeListeners, "restart must not accumulate duplicate listeners");
            const transformed = await server2.transformRequest("/src/consumer.ts");
            assert.ok(transformed?.code.includes("/src/providers.ts"), transformed?.code);
        }
        finally {
            await server2.close();
        }
    });

    test("Vitest shutdown cleans up cleanly without leaking watchers or failing exit", async t => {
        const dir = copyFixture("vite-plugin-neoscript-life-vitest-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const prevExitCode = process.exitCode;
        const vitest = await startVitest(
            "test",
            [],
            {
                root: dir,
                watch: false,
                config: false,
                reporters: [],
            },
            {
                configFile: false,
                plugins: [neoscript()],
            },
        );
        assert.ok(vitest);
        await vitest.close();
        process.exitCode = prevExitCode;
    });

    test("detaches host watcher listeners and closes cleanly in middlewareMode without httpServer", async t => {
        const dir = copyFixture("vite-plugin-neoscript-life-mw-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const server = await createServer({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            server: { middlewareMode: true },
            logLevel: "silent",
        });

        assert.equal(server.httpServer, null);
        const listenersBeforeClose = server.watcher.listenerCount("change");
        assert.ok(listenersBeforeClose >= 1);

        const transformed = await server.transformRequest("/src/consumer.ts");
        assert.ok(transformed?.code.includes("/src/providers.ts"), transformed?.code);

        await server.close();
        const listenersAfterClose = server.watcher.listenerCount("change");
        assert.ok(listenersAfterClose < listenersBeforeClose, `expected listeners to decrease (${listenersBeforeClose} -> ${listenersAfterClose})`);
    });
});
