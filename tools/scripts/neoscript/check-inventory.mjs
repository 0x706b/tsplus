import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import {
    dirname,
    resolve,
} from "node:path";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
if (args.length !== 2 || args[0] !== "--source") {
    console.error("Usage: node tools/scripts/neoscript/check-inventory.mjs --source /path/to/tsplus");
    process.exit(1);
}
const source = resolve(args[1]);
const base = "87aa917bef";
const patch = "bfd90645cf";
const git = (...args) => execFileSync("git", ["-C", source, ...args], { encoding: "utf8" });
const ledgerPath = resolve(dirname(fileURLToPath(import.meta.url)), "../../../docs/neoscript/source-inventory.md");
const ledger = readFileSync(ledgerPath, "utf8");
const changed = git("diff", "--name-only", base, patch).trim().split("\n");
const production = changed.filter(path => path.startsWith("src/"));
const assigned = [...ledger.matchAll(/`(src\/[^`]+)`/g)].map(match => match[1]);
assert.deepEqual([...new Set(assigned)].sort(), production.sort(), "production-file assignments differ from the pinned patch");
const before = JSON.parse(git("show", `${base}:src/compiler/diagnosticMessages.json`));
const after = JSON.parse(git("show", `${patch}:src/compiler/diagnosticMessages.json`));
const added = Object.entries(after).filter(([message]) => !(message in before)).map(([, value]) => value.code).sort((a, b) => a - b);
const documented = [...ledger.matchAll(/^\| (\d{5}) \|/gm)].map(match => Number(match[1])).sort((a, b) => a - b);
assert.deepEqual(documented, added, "diagnostic assignments differ from the pinned patch");
assert.equal(changed.length, 174);
assert.equal(production.length, 34);
assert.equal(added.length, 37);
console.log(`Verified ${changed.length} changed files, ${production.length} production-file assignments, and ${added.length} diagnostic assignments.`);
