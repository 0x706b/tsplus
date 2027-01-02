import assert from "node:assert/strict";
import {
    describe,
    test,
} from "node:test";
import {
    retainAliases,
    WatchInputSet,
} from "../dist/watch-inputs.js";

describe("WatchInputSet event matching", () => {
    test("matches exact files, positive vs failed directory probes, and ancestors", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            sourceFileNames: ["/app/src/main.ts"],
            configFileNames: ["/base.json"],
            watchInputs: [
                { kind: "file", path: "/shared/meta.data" as any, exists: true },
                { kind: "directory", path: "/app/node_modules/@neoscript-types/pkg" as any, exists: false },
                { kind: "directory", path: "/app" as any, exists: true },
            ],
            caseSensitive: true,
        });

        assert.equal(set.matches("/app/tsconfig.json"), true);
        assert.equal(set.matches("/base.json"), true);
        assert.equal(set.matches("/shared/meta.data"), true);
        assert.equal(set.matches("/shared"), true, "ancestor event must match");
        assert.equal(set.matches("/shared/unrelated.data"), false);
        assert.equal(set.matches("/app/node_modules/@neoscript-types/pkg/index.json"), true, "descendant of failed dir probe must match");
        assert.equal(set.matches("/app/unrelated.data"), false, "descendant of positive dir probe must NOT match");
        assert.equal(set.matches("/app/dist/assets/index.js"), false, "dist output must NOT match");
        assert.equal(set.matches("/app/node_modules/.vite/deps/foo.js"), false, "vite cache must NOT match");
    });

    test("respects case sensitivity rules", () => {
        const sensitive = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            watchInputs: [{ kind: "file", path: "/shared/Meta.data" as any, exists: true }],
            caseSensitive: true,
        });
        assert.equal(sensitive.matches("/shared/meta.data"), false);

        const insensitive = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            watchInputs: [{ kind: "file", path: "/shared/Meta.data" as any, exists: true }],
            caseSensitive: false,
        });
        assert.equal(insensitive.matches("/SHARED/META.DATA"), true);
    });

    test("matches recursive and non-recursive membership scopes and ignores unrelated assets", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            watchInputs: [
                { kind: "membership", path: "/app/src" as any, recursive: true },
                { kind: "membership", path: "/ext-types" as any, recursive: false },
            ],
        });

        assert.equal(set.matches("/app/src/nested/new.ts", "create"), true);
        assert.equal(set.matches("/app/src/v1.0", "create"), true);
        assert.equal(set.matches("/app/src/nested/image.png", "create"), false);
        assert.equal(set.matches("/app/src/dist/bundle.js", "change"), false);

        assert.equal(set.matches("/ext-types/ambient", "create"), true);
        assert.equal(set.matches("/ext-types/lodash.merge", "create"), true);
        assert.equal(set.matches("/ext-types/ambient/package.json", "create"), true);
        assert.equal(set.matches("/ext-types/ambient/deep/sub.ts", "create"), false);
    });

    test("expands symlink aliases and detects reopen triggers", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            watchInputs: [
                { kind: "alias", path: "/app/maps.data" as any, target: "/shared/maps.data" as any },
                { kind: "membership", path: "/app/src" as any, recursive: true },
            ],
        });

        assert.equal(set.matches("/shared/maps.data"), true);
        assert.equal(set.matches("/shared"), true);
        assert.deepEqual(set.expandAliases("/shared/maps.data").sort(), ["/app/maps.data", "/shared/maps.data"]);
        assert.equal(set.needsReopen("/app/tsconfig.json", "change"), true);
        assert.equal(set.needsReopen("/shared/maps.data", "delete"), true);
        assert.equal(set.needsReopen("/app/src/new.ts", "create"), true);
        assert.equal(set.needsReopen("/app/src/main.ts", "change"), false);
    });

    test("ignores virtual bundled:/// lib URIs", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            sourceFileNames: ["bundled:///libs/lib.es2022.d.ts", "/app/src/main.ts"],
            watchInputs: [
                { kind: "file", path: "bundled:///libs/lib.dom.d.ts" as any, exists: true },
                { kind: "alias", path: "bundled:///libs/lib.esnext.d.ts" as any, target: "/app/lib.d.ts" as any },
            ],
        });

        assert.ok(!set.files.some(f => f.startsWith("bundled:///")));
        assert.ok(!set.aliases.some(a => a.path.startsWith("bundled:///")));
        assert.equal(set.matches("bundled:///libs/lib.es2022.d.ts"), false);
        assert.equal(set.matches("/app/src/main.ts"), true);
    });

    test("matches projects located inside a parent folder named dist, .vite, or .git", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/home/user/dist/my-app/tsconfig.json",
            watchInputs: [
                { kind: "membership", path: "/home/user/dist/my-app/src" as any, recursive: true },
            ],
        });

        assert.equal(set.matches("/home/user/dist/my-app/src/extra-provider.ts", "create"), true);
        assert.equal(set.needsReopen("/home/user/dist/my-app/src/extra-provider.ts", "create"), true);
        assert.equal(set.matches("/home/user/dist/my-app/src/dist/bundle.js", "change"), false);
        assert.equal(set.needsReopen("/home/user/dist/my-app/src/dist/bundle.js", "create"), false);
    });

    test("recursive project-root membership ignores unrelated node_modules while preserving exact and typeRoots entries", () => {
        const set = new WatchInputSet({
            tsconfigPath: "/app/tsconfig.json",
            watchInputs: [
                { kind: "membership", path: "/app" as any, recursive: true },
                { kind: "file", path: "/app/node_modules/pkg/package.json" as any, exists: true },
                { kind: "membership", path: "/app/node_modules/@types" as any, recursive: false },
            ],
        });

        assert.equal(set.matches("/app/node_modules/unrelated/index.js", "change"), false);
        assert.equal(set.needsReopen("/app/node_modules/unrelated/index.js", "create"), false);
        assert.equal(set.matches("/app/node_modules/unrelated/types.ts", "create"), false);
        assert.equal(set.needsReopen("/app/node_modules/unrelated/types.ts", "create"), false);

        assert.equal(set.matches("/app/node_modules/pkg/package.json", "change"), true);
        assert.equal(set.matches("/app/node_modules/@types/my-types", "create"), true);
    });

    test("retainAliases drops repointed or removed aliases while preserving dangling ones", () => {
        const previous = [
            { path: "/app/repointed.data", target: "/old/target.data" },
            { path: "/app/removed.data", target: "/gone/target.data" },
            { path: "/app/dangling.data", target: "/missing/target.data" },
            { path: "/app/src/broken-wildcard.ts", target: "/shared/provider.ts" },
        ];
        const next = [
            { path: "/app/repointed.data", target: "/new/target.data" },
        ];
        const missingPaths = ["/app/dangling.data"];

        const retained = retainAliases(
            next,
            previous,
            missingPaths,
            true,
            p => p === "/app/src/broken-wildcard.ts",
        );
        assert.deepEqual(retained, [
            { path: "/app/repointed.data", target: "/new/target.data" },
            { path: "/app/dangling.data", target: "/missing/target.data" },
            { path: "/app/src/broken-wildcard.ts", target: "/shared/provider.ts" },
        ]);
    });
});
