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
import { startVitest } from "vitest/node";
import neoscript, { validateVitestConfig } from "../dist/index.js";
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

describe("Vitest 4 Node mode integration", () => {
    test("runs one-shot Node tests transforming both source and test files with neoscript syntax", async t => {
        const dir = copyFixture("vite-plugin-neoscript-vitest-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        // Also use neoscript fluent/operator syntax directly inside the test file.
        writeFileSync(
            join(dir, "test", "consumer.test.ts"),
            `import { expect, test } from "vitest";
import type { Box } from "../src/model.js";
import { runFixture } from "../src/consumer.js";

test("transforms application and test modules with generated imports", () => {
    expect(runFixture()).toEqual({
        fluent: 5,
        operator: 7,
        macro: 12,
        evidence: "implicit-ok",
    });
    const box: Box = { value: 10 };
    expect(box.add(5).value).toBe(15);
    expect((box + { value: 4 }).value).toBe(14);
});
`,
        );

        const vitest = await startVitest(
            "test",
            [],
            {
                root: dir,
                watch: false,
                config: false,
                reporters: [],
                allowOnly: false,
            },
            {
                configFile: false,
                plugins: [neoscript()],
            },
        );
        assert.ok(vitest, "expected Vitest instance");
        try {
            const modules = vitest.state.getTestModules();
            assert.equal(modules.length, 1);
            assert.equal(modules[0].state(), "passed", JSON.stringify(modules[0].errors()));
        }
        finally {
            await vitest.close();
        }
    });

    test("fails Vitest test module with TS diagnostic code and mapped location on type error", async t => {
        const dir = copyFixture("vite-plugin-neoscript-vitest-err-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        writeFileSync(
            join(dir, "test", "consumer.test.ts"),
            `import { test } from "vitest";
export const bad: number = "not-a-number";
test("unreachable", () => {});
`,
        );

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
        try {
            const modules = vitest.state.getTestModules();
            assert.equal(modules.length, 1);
            assert.equal(modules[0].state(), "failed");
            const errors = modules[0].errors();
            const errorText = JSON.stringify(errors);
            assert.match(errorText, /TS2322/);
            assert.equal((errors[0] as { loc?: { line?: number; }; })?.loc?.line, 2);
        }
        finally {
            await vitest.close();
            process.exitCode = prevExitCode;
        }
    });

    test("rejects Vitest Browser Mode and experimental.fsModuleCache and excludes application SSR", async () => {
        assert.throws(
            () => validateVitestConfig({ project: { config: { browser: { enabled: true } } } }),
            /Browser Mode/i,
        );
        assert.throws(
            () => validateVitestConfig({ vitest: { config: { experimental: { fsModuleCache: true } } } }),
            /fsModuleCache/i,
        );

        // Outside Vitest, transform() skips application SSR requests without starting a compiler.
        const plugin = neoscript();
        plugin.configResolved?.({ root: "/app", command: "serve", build: { watch: null } } as any);
        const result = await (plugin.transform as any).call(
            {
                warn() {},
                error(e: unknown) {
                    throw e;
                },
            },
            "export const x = 1;\n",
            "/app/src/x.ts",
            { ssr: true },
        );
        assert.equal(result, null);
    });
});
