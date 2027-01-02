import { ModuleKind } from "@typescript/typescript/async";
import assert from "node:assert/strict";
import {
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
import { resolveConfig } from "vite";
import neoscript, {
    filterModuleId,
    formatNonMemberError,
    isProjectMember,
    resolveTsConfigPath,
    validateProjectOptions,
} from "../dist/index.js";

describe("pre-transform filter and project selection", () => {
    test("resolves default, relative, and absolute tsconfig paths against Vite root", () => {
        const root = "/workspace/app";
        assert.equal(resolveTsConfigPath(root), "/workspace/app/tsconfig.json");
        assert.equal(resolveTsConfigPath(root, "tsconfig.app.json"), "/workspace/app/tsconfig.app.json");
        assert.equal(resolveTsConfigPath(root, "../shared/tsconfig.json"), "/workspace/shared/tsconfig.json");
        assert.equal(resolveTsConfigPath(root, "/abs/path/tsconfig.custom.json"), "/abs/path/tsconfig.custom.json");
    });

    test("filters module IDs and allows only cache-busting queries", () => {
        assert.deepEqual(filterModuleId("/app/src/main.ts"), {
            filePath: "/app/src/main.ts",
            originalId: "/app/src/main.ts",
        });
        assert.deepEqual(filterModuleId("/app/src/main.ts?t=123456"), {
            filePath: "/app/src/main.ts",
            originalId: "/app/src/main.ts?t=123456",
        });
        assert.deepEqual(filterModuleId("/app/src/main.ts?v=abc123&t=42"), {
            filePath: "/app/src/main.ts",
            originalId: "/app/src/main.ts?v=abc123&t=42",
        });

        // Disallowed IDs.
        assert.equal(filterModuleId("\0virtual:module.ts"), null);
        assert.equal(filterModuleId("relative/path.ts"), null);
        assert.equal(filterModuleId("/app/node_modules/pkg/index.ts"), null);
        assert.equal(filterModuleId("/app/src/types.d.ts"), null);
        assert.equal(filterModuleId("/app/src/types.d.mts"), null);
        assert.equal(filterModuleId("/app/src/types.d.cts"), null);
        assert.equal(filterModuleId("/app/src/comp.tsx"), null);
        assert.equal(filterModuleId("/app/src/mod.mts"), null);
        assert.equal(filterModuleId("/app/src/mod.cts"), null);
        assert.equal(filterModuleId("/app/src/mod.js"), null);
        assert.equal(filterModuleId("/app/src/style.css"), null);
        assert.equal(filterModuleId("/app/src/main.ts?raw"), null);
        assert.equal(filterModuleId("/app/src/main.ts?url"), null);
        assert.equal(filterModuleId("/app/src/main.ts?worker"), null);
        assert.equal(filterModuleId("/app/src/main.ts?sharedworker"), null);
        assert.equal(filterModuleId("/app/src/main.ts?inline"), null);
        assert.equal(filterModuleId("/app/src/main.ts?unknown=1"), null);
        assert.equal(filterModuleId("/app/src/main.ts#hash"), null);
        assert.equal(filterModuleId("/app/src/main.ts?t=123#hash"), null);
        assert.equal(filterModuleId("/app/src/main.ts?t=1&raw"), null);
        assert.equal(filterModuleId("/app/src/main.ts?"), null);
        assert.equal(filterModuleId("/app/src/main.ts#hash"), null);
    });

    test("checks project membership using logical and symlinked paths and case sensitivity", t => {
        const dir = realpathSync(mkdtempSync(join(tmpdir(), "vite-plugin-neoscript-member-")));
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        const target = join(dir, "real.ts");
        const link = join(dir, "link.ts");
        writeFileSync(target, "export const x = 1;\n");
        symlinkSync(target, link);

        assert.equal(isProjectMember(link, [target], true, realpathSync), true);
        assert.equal(isProjectMember(target, [link], true, realpathSync), true);
        assert.equal(isProjectMember("/app/SRC/main.ts", ["/app/src/main.ts"], true), false);
        assert.equal(isProjectMember("/app/SRC/main.ts", ["/app/src/main.ts"], false), true);
        assert.equal(isProjectMember("/other/outside.ts", ["/app/src/main.ts"], true), false);

        const message = formatNonMemberError("/other/outside.ts", "/app/tsconfig.json");
        assert.ok(message.includes("/other/outside.ts"));
        assert.ok(message.includes("/app/tsconfig.json"));
    });

    test("validates compatible and incompatible compiler options without mutating input", () => {
        const valid = Object.freeze({
            neoscriptEnabled: true,
            noCheck: false,
            module: ModuleKind.ESNext,
            sourceMap: true,
            inlineSourceMap: false,
            noEmit: true,
        });
        assert.deepEqual(validateProjectOptions(valid, "/app/tsconfig.json"), []);

        const neoscriptDisabled = validateProjectOptions({ ...valid, neoscriptEnabled: false }, "/app/tsconfig.json");
        assert.ok(neoscriptDisabled.some(e => e.includes("neoscriptEnabled")));

        const noCheckEnabled = validateProjectOptions({ ...valid, noCheck: true }, "/app/tsconfig.json");
        assert.ok(noCheckEnabled.some(e => e.includes("noCheck")));

        const commonJs = validateProjectOptions({ ...valid, module: ModuleKind.CommonJS }, "/app/tsconfig.json");
        assert.ok(commonJs.some(e => e.includes("module")));

        const noMap = validateProjectOptions({ ...valid, sourceMap: false }, "/app/tsconfig.json");
        assert.ok(noMap.some(e => e.includes("sourceMap")));

        const inlineMap = validateProjectOptions({ ...valid, inlineSourceMap: true }, "/app/tsconfig.json");
        assert.ok(inlineMap.some(e => e.includes("inlineSourceMap")));
    });

    test("does not alter Vite server.fs.allow or server.fs.deny", async () => {
        const baseConfig = {
            configFile: false as const,
            root: "/workspace/app",
            server: { fs: { allow: ["/allowed/dir"], deny: [".env", "*.pem"] } },
        };
        const withoutPlugin = await resolveConfig({ ...baseConfig, plugins: [] }, "serve");
        const withPlugin = await resolveConfig({ ...baseConfig, plugins: [neoscript()] }, "serve");
        assert.deepEqual(withPlugin.server.fs.allow, withoutPlugin.server.fs.allow);
        assert.deepEqual(withPlugin.server.fs.deny, withoutPlugin.server.fs.deny);
    });
});
