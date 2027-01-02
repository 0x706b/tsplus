// Rewrites upstream Go module paths (`github.com/microsoft/TypeScript/{tsc,tools}`)
// to the neoscript fork module paths (`github.com/0x706b/neoscript/{tsc,tools}`),
// along with stack-sanitizer module markers and baselines.
//
// Usage:
//   node tools/scripts/neoscript/rename-go-module.mjs          # apply rename in place
//   node tools/scripts/neoscript/rename-go-module.mjs --check  # exit non-zero if any file needs rewriting
//
// Upstream rebase workflow:
//   1. Rebase commits up to (and excluding) the tip Go module-path rename commit onto upstream/main.
//   2. Run `node tools/scripts/neoscript/rename-go-module.mjs`.
//   3. Commit the result as the isolated tip commit.

import { execFileSync } from "node:child_process";
import {
    readFileSync,
    writeFileSync,
} from "node:fs";
import {
    dirname,
    resolve,
} from "node:path";
import { fileURLToPath } from "node:url";

const SELF_PATH = "tools/scripts/neoscript/rename-go-module.mjs";
const UPSTREAM_TSC_MODULE = "github.com/microsoft/TypeScript/tsc";
const FORK_TSC_MODULE = "github.com/0x706b/neoscript/tsc";
const UPSTREAM_TOOLS_MODULE = "github.com/microsoft/TypeScript/tools";
const FORK_TOOLS_MODULE = "github.com/0x706b/neoscript/tools";

const EXACT_MODULE_TARGETS = new Set([
    ".custom-gcl.yml",
    ".dprint.jsonc",
    ".github/skills/compiler-and-fourslash-tests/SKILL.md",
    ".golangci.yml",
    "Herebyfile.mjs",
    "packages/vscode-typescript/src/client.ts",
    "tools/go.mod",
    "tsc/go.mod",
    "tsc/internal/fswatch/README.md",
]);

const STACK_SANITIZER_BASELINE_PREFIX = "tsc/testdata/baselines/reference/lsp/stackSanitizer/";

const args = process.argv.slice(2);
let checkOnly = false;
if (args.length === 1 && args[0] === "--check") {
    checkOnly = true;
}
else if (args.length !== 0) {
    console.error("Usage: node tools/scripts/neoscript/rename-go-module.mjs [--check]");
    process.exit(1);
}

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");

function listTrackedFiles() {
    const output = execFileSync("git", ["-C", repoRoot, "ls-files", "-z"], {
        encoding: "utf8",
        maxBuffer: 64 * 1024 * 1024,
    });
    return output.split("\0").filter(Boolean);
}

function isModuleTarget(relPath) {
    if (relPath === SELF_PATH) {
        return false;
    }
    if (EXACT_MODULE_TARGETS.has(relPath)) {
        return true;
    }
    if (relPath.startsWith(STACK_SANITIZER_BASELINE_PREFIX) && relPath.endsWith(".md")) {
        return true;
    }
    if ((relPath.startsWith("tsc/cmd/") || relPath.startsWith("tsc/internal/")) && relPath.endsWith(".go")) {
        return true;
    }
    if (relPath.startsWith("tools/") && !relPath.startsWith("tools/customlint/testdata/")) {
        return (
            relPath.endsWith(".go") ||
            relPath.endsWith(".ts") ||
            relPath.endsWith(".mts") ||
            relPath.endsWith(".mjs") ||
            relPath.endsWith(".js")
        );
    }
    return false;
}

function rewriteFile(relPath, content) {
    let next = content
        .replaceAll(UPSTREAM_TSC_MODULE, FORK_TSC_MODULE)
        .replaceAll(UPSTREAM_TOOLS_MODULE, FORK_TOOLS_MODULE);

    if (relPath === "tsc/internal/lsp/stack_sanitizer.go" || relPath === "packages/vscode-typescript/src/client.ts") {
        next = next.replaceAll('"TypeScript/tsc/"', '"neoscript/tsc/"');
    }
    else if (relPath === "tsc/internal/lsp/stack_sanitizer_test.go") {
        next = next.replaceAll("/workspaces/TypeScript/tsc/", "/workspaces/neoscript/tsc/");
    }
    else if (relPath.startsWith(STACK_SANITIZER_BASELINE_PREFIX) && relPath.endsWith(".md")) {
        next = next
            .replaceAll("/workspaces/TypeScript/tsc/", "/workspaces/neoscript/tsc/")
            .replaceAll("TypeScript|>tsc|>", "neoscript|>tsc|>");
    }

    return next;
}

const EXTERNAL_GITHUB_IMPORT_RE = /"github\.com\/(?!0x706b\/|microsoft\/)/;

function needsImportSort(relPath, content) {
    return relPath.endsWith(".go") && content.includes(FORK_TSC_MODULE) && EXTERNAL_GITHUB_IMPORT_RE.test(content);
}

function runDprint(subcommand, files) {
    if (files.length === 0) {
        return;
    }
    execFileSync("npx", ["dprint", subcommand, ...files], {
        cwd: repoRoot,
        stdio: "inherit",
    });
}

const changed = [];
const sortCandidates = [];
for (const relPath of listTrackedFiles()) {
    if (!isModuleTarget(relPath)) {
        continue;
    }
    const absPath = resolve(repoRoot, relPath);
    const original = readFileSync(absPath, "utf8");
    const updated = rewriteFile(relPath, original);
    if (updated !== original) {
        changed.push(relPath);
        if (!checkOnly) {
            writeFileSync(absPath, updated, "utf8");
        }
    }
    if (needsImportSort(relPath, checkOnly ? original : updated)) {
        sortCandidates.push(relPath);
    }
}

if (checkOnly) {
    if (changed.length > 0) {
        console.error(`${changed.length} file(s) still contain upstream Go module paths:`);
        for (const file of changed.slice(0, 20)) {
            console.error(`  ${file}`);
        }
        if (changed.length > 20) {
            console.error(`  ... and ${changed.length - 20} more`);
        }
        process.exit(1);
    }
    runDprint("check", sortCandidates);
    console.log("All tracked Go module paths and stack-sanitizer markers use github.com/0x706b/neoscript.");
}
else {
    runDprint("fmt", sortCandidates);
    console.log(`Updated ${changed.length} file(s) to github.com/0x706b/neoscript.`);
}
