import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
    mkdtempSync,
    readFileSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import {
    describe,
    test,
} from "node:test";
import { pathToFileURL } from "node:url";
import {
    BASIC_FIXTURE_DIR,
    EXPECTED_FIXTURE_RESULT,
    TSC_BIN,
} from "./helpers.ts";

describe("basic integration fixture reference emit", () => {
    test("normal neoscript program emit generates provider imports and matches expected runtime values", async t => {
        const outDir = mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-ref-"));
        t.after(() => rmSync(outDir, { recursive: true, force: true }));

        execFileSync(
            TSC_BIN,
            [
                "--project",
                join(BASIC_FIXTURE_DIR, "tsconfig.json"),
                "--noEmit",
                "false",
                "--outDir",
                outDir,
            ],
            { stdio: "pipe" },
        );

        const consumerSource = readFileSync(join(BASIC_FIXTURE_DIR, "src", "consumer.ts"), "utf8");
        assert.ok(
            !consumerSource.includes("providers"),
            "consumer.ts must not explicitly import providers.ts",
        );

        const emittedConsumerPath = join(outDir, "src", "consumer.js");
        const emittedConsumer = readFileSync(emittedConsumerPath, "utf8");
        assert.ok(
            emittedConsumer.includes("#app/providers"),
            `expected emitted consumer.js to import #app/providers, got:\n${emittedConsumer}`,
        );

        // Provide a package.json in outDir so Node resolves #app/* to the emitted JS files.
        writeFileSync(
            join(outDir, "package.json"),
            JSON.stringify({
                private: true,
                type: "module",
                imports: {
                    "#app/*": "./src/*.js",
                },
            }),
        );

        const mod = await import(pathToFileURL(emittedConsumerPath).href);
        assert.deepEqual(mod.runFixture(), EXPECTED_FIXTURE_RESULT);
    });
});
