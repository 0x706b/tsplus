import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const PACKAGE_ROOT = resolve(fileURLToPath(new URL("..", import.meta.url)));
export const REPO_ROOT = resolve(PACKAGE_ROOT, "..", "..");
export const TSC_BIN = resolve(REPO_ROOT, "built", "local", "tsc");
export const BASIC_FIXTURE_DIR = resolve(PACKAGE_ROOT, "test", "fixtures", "basic");

export const EXPECTED_FIXTURE_RESULT = {
    fluent: 5,
    operator: 7,
    macro: 12,
    evidence: "implicit-ok",
} as const;
