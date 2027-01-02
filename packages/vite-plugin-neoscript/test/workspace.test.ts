import { API } from "@typescript/typescript/async";
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
    mkdtempSync,
    realpathSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import {
    join,
    resolve,
} from "node:path";
import {
    describe,
    test,
} from "node:test";
import { fileURLToPath } from "node:url";
import neoscript from "../dist/index.js";

const packageRoot = resolve(fileURLToPath(new URL("..", import.meta.url)));
const repoRoot = resolve(packageRoot, "..", "..");

describe("vite-plugin-neoscript workspace", () => {
    test("default export creates a pre-transform Vite plugin", () => {
        const plugin = neoscript();
        assert.equal(plugin.name, "vite-plugin-neoscript");
        assert.equal(plugin.enforce, "pre");
    });

    test("@typescript/typescript/async resolves locally and connects to built/local/tsc", async t => {
        const resolved = fileURLToPath(import.meta.resolve("@typescript/typescript/async"));
        assert.ok(
            resolved.startsWith(resolve(repoRoot, "packages", "typescript")),
            `expected local workspace resolution, got ${resolved}`,
        );

        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-smoke-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const tsconfig = join(dir, "tsconfig.json");
        writeFileSync(
            tsconfig,
            JSON.stringify({
                compilerOptions: {
                    noLib: true,
                    module: "ESNext",
                    moduleResolution: "bundler",
                    sourceMap: true,
                    neoscriptEnabled: true,
                },
                files: ["index.ts"],
            }),
        );
        writeFileSync(join(dir, "index.ts"), "export const answer = 42;\n");

        const api = new API({ cwd: dir });
        try {
            const snapshot = await api.createSnapshot({
                openProjects: [tsconfig],
                ensurePrograms: true,
            });
            try {
                const project = snapshot.getConfiguredProject(tsconfig);
                assert.ok(project, "expected configured project");
                const watchInputs = await project.program.getNeoscriptWatchInputs();
                assert.ok(watchInputs.some(i => i.kind === "file" && i.path === tsconfig && i.exists));
            }
            finally {
                await snapshot.dispose();
            }
        }
        finally {
            await api.close();
        }
    });

    test("plugin loads without vitest installed", () => {
        const distEntry = join(packageRoot, "dist", "index.js");
        const script = `
            import { registerHooks } from "node:module";
            registerHooks({
                resolve(specifier, context, nextResolve) {
                    if (specifier === "vitest" || specifier.startsWith("vitest/")) {
                        const err = new Error("Cannot find package 'vitest'");
                        err.code = "ERR_MODULE_NOT_FOUND";
                        throw err;
                    }
                    return nextResolve(specifier, context);
                },
            });
            const mod = await import(${JSON.stringify(new URL("file://" + distEntry).href)});
            if (typeof mod.default !== "function") {
                throw new Error("Expected default export function");
            }
            const plugin = mod.default();
            if (plugin.name !== "vite-plugin-neoscript") {
                throw new Error("Unexpected plugin name: " + plugin.name);
            }
        `;
        execFileSync(process.execPath, ["--input-type=module", "--eval", script], {
            stdio: "pipe",
        });
    });
});
