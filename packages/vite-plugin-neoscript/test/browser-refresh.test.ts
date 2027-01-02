import assert from "node:assert/strict";
import {
    cpSync,
    mkdtempSync,
    realpathSync,
    rmSync,
    unlinkSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
    describe,
    test,
} from "node:test";
import { chromium } from "playwright";
import { createServer } from "vite";
import neoscript from "../dist/index.js";
import {
    BASIC_FIXTURE_DIR,
    EXPECTED_FIXTURE_RESULT,
} from "./helpers.ts";

function copyFixture(prefix: string): string {
    const dir = realpathSync(mkdtempSync(join(tmpdir(), prefix)));
    cpSync(BASIC_FIXTURE_DIR, dir, { recursive: true });
    return dir;
}

async function waitForResult(
    page: import("playwright").Page,
    expected: Record<string, unknown>,
    timeoutMs = 10000,
): Promise<void> {
    await page.waitForFunction(
        want => {
            const actual = (globalThis as Record<string, unknown>).__NEOSCRIPT_RESULT__;
            return actual !== undefined && JSON.stringify(actual) === JSON.stringify(want);
        },
        expected,
        { timeout: timeoutMs },
    );
}

describe("browser refresh on unimported provider and metadata changes", () => {
    test("refreshes unchanged consumer across add, edit, reprioritize, delete, broken-to-valid recovery, and rapid edits", async t => {
        const dir = copyFixture("vite-plugin-neoscript-refresh-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const server = await createServer({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            server: { port: 0, host: "127.0.0.1" },
            logLevel: "silent",
        });
        t.after(() => server.close());
        await server.listen();
        const address = server.httpServer?.address();
        assert.ok(address && typeof address === "object");
        const url = `http://127.0.0.1:${address.port}/`;

        const executablePath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined;
        const browser = await chromium.launch({ executablePath });
        t.after(() => browser.close());
        const page = await browser.newPage();

        await page.goto(url, { waitUntil: "networkidle" });
        await waitForResult(page, EXPECTED_FIXTURE_RESULT);

        const providersPath = join(dir, "src", "providers.ts");
        const extraProviderPath = join(dir, "src", "extra-provider.ts");

        // 1. Edit existing unimported provider.
        writeFileSync(
            providersPath,
            `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add 2 */
export function add(self: Box, n: number): Box { return { value: self.value + n * 10 }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "edited" };
`,
        );
        await waitForResult(page, { fluent: 32, operator: 7, macro: 39, evidence: "edited" });

        // 2. Add higher-priority unimported provider file.
        writeFileSync(
            extraProviderPath,
            `import type { Box } from "./model.js";
/** @@ fluent Box add 0 */
export function preferredAdd(self: Box, n: number): Box { return { value: self.value + n * 100 }; }
`,
        );
        await waitForResult(page, { fluent: 302, operator: 7, macro: 309, evidence: "edited" });

        // 3. Remove higher-priority provider -> falls back to providers.ts.
        unlinkSync(extraProviderPath);
        await waitForResult(page, { fluent: 32, operator: 7, macro: 39, evidence: "edited" });

        // 4. Rapid burst of edits -> settles on the last revision.
        for (const multiplier of [2, 3, 4, 5]) {
            writeFileSync(
                providersPath,
                `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add 2 */
export function add(self: Box, n: number): Box { return { value: self.value + n * ${multiplier} }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "burst-${multiplier}" };
`,
            );
        }
        await waitForResult(page, { fluent: 17, operator: 7, macro: 24, evidence: "burst-5" });

        // 5. Break provider with a syntax error, then fix it without restarting Vite.
        writeFileSync(providersPath, `export const broken = ;\n`);
        // Wait briefly so the error revision processes, then recover.
        await new Promise(r => setTimeout(r, 200));
        writeFileSync(
            providersPath,
            `import type { Box, Evidence } from "./model.js";
/** @@ fluent Box add */
export function add(self: Box, n: number): Box { return { value: self.value + n + 1000 }; }
/** @@ operator Box + */
export function plus(self: Box, other: Box): Box { return { value: self.value + other.value }; }
/** @@ implicit */
export const defaultEvidence: Evidence<string> = { label: "recovered" };
`,
        );
        await waitForResult(page, { fluent: 1005, operator: 7, macro: 1012, evidence: "recovered" });
    });
});
