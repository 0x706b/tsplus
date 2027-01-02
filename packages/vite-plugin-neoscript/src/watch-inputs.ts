import type { NeoscriptWatchInput } from "@typescript/typescript/async";
import path from "node:path";
import { normalizePath } from "./filter.js";

export type WatchEventKind = "create" | "change" | "delete";

export interface WatchInputSetData {
    readonly tsconfigPath: string;
    readonly sourceFileNames?: readonly string[];
    readonly configFileNames?: readonly string[];
    readonly watchInputs?: readonly NeoscriptWatchInput[];
    readonly retainedAliases?: ReadonlyArray<{ readonly path: string; readonly target: string; }>;
    readonly caseSensitive?: boolean;
}

export const IGNORED_MEMBERSHIP_DIRS = new Set([".vite", ".git", "dist", "node_modules"]);

const BASE_IGNORED_SEGMENTS = ["/.vite/", "/.git/", "/dist/"];

export function isIgnoredMembershipDirName(name: string): boolean {
    return IGNORED_MEMBERSHIP_DIRS.has(name.toLowerCase());
}

function isBundledUri(p: string): boolean {
    return p.startsWith("bundled:///");
}

function removeTrailingSlash(p: string): string {
    if (p.length <= 1 || /^[A-Za-z]:\/$/.test(p)) {
        return p;
    }
    return p.replace(/\/+$/, "");
}

function toKey(filePath: string, caseSensitive: boolean): string {
    const normalized = removeTrailingSlash(normalizePath(filePath));
    return caseSensitive ? normalized : normalized.toLowerCase();
}

function isSameOrDescendant(candidate: string, ancestor: string): boolean {
    if (candidate === ancestor) {
        return true;
    }
    if (ancestor === "/") {
        return candidate.startsWith("/");
    }
    return candidate.startsWith(ancestor + "/");
}

function isImmediateChild(candidate: string, parent: string): boolean {
    if (!isSameOrDescendant(candidate, parent) || candidate === parent) {
        return false;
    }
    const rest = parent === "/" ? candidate.slice(1) : candidate.slice(parent.length + 1);
    return !rest.includes("/");
}

export function isIgnoredCacheOrOutput(key: string, ignoreNodeModules = false): boolean {
    const lower = key.toLowerCase();
    for (const seg of BASE_IGNORED_SEGMENTS) {
        if (lower.includes(seg) || lower.endsWith(seg.slice(0, -1))) {
            return true;
        }
    }
    if (ignoreNodeModules && (lower.includes("/node_modules/") || lower.endsWith("/node_modules"))) {
        return true;
    }
    return false;
}

const SOURCE_OR_MANIFEST_EXTS = new Set([
    ".ts",
    ".mts",
    ".cts",
    ".tsx",
    ".js",
    ".mjs",
    ".cjs",
    ".json",
]);

const IGNORED_ASSET_EXTS = new Set([
    ".png",
    ".jpg",
    ".jpeg",
    ".gif",
    ".svg",
    ".webp",
    ".ico",
    ".woff",
    ".woff2",
    ".ttf",
    ".eot",
    ".css",
    ".scss",
    ".less",
    ".html",
    ".md",
    ".txt",
    ".map",
    ".wasm",
    ".mp4",
    ".mp3",
    ".pdf",
    ".zip",
    ".lock",
]);

function isPotentialSourceOrManifest(key: string): boolean {
    const ext = path.posix.extname(key).toLowerCase();
    if (SOURCE_OR_MANIFEST_EXTS.has(ext)) {
        return true;
    }
    if (IGNORED_ASSET_EXTS.has(ext)) {
        return false;
    }
    // Keep extensionless and dotted directory/package names (e.g. ext-types/lodash.merge, src/v1.0).
    return true;
}

export class WatchInputSet {
    readonly tsconfigPath: string;
    readonly caseSensitive: boolean;
    readonly files: readonly string[];
    readonly directories: readonly NeoscriptWatchInput[];
    readonly aliases: ReadonlyArray<{ readonly path: string; readonly target: string; }>;
    readonly memberships: ReadonlyArray<{ readonly path: string; readonly recursive: boolean; }>;

    private readonly exactFileKeys = new Set<string>();
    private readonly configFileKeys = new Set<string>();
    private readonly positiveDirKeys = new Set<string>();
    private readonly missingDirKeys = new Set<string>();
    private readonly allAnchorKeys = new Set<string>();
    private readonly aliasMap: Array<{
        path: string;
        target: string;
        pathKey: string;
        targetKey: string;
    }> = [];
    private readonly membershipEntries: Array<{
        path: string;
        recursive: boolean;
        key: string;
    }> = [];

    constructor(data: WatchInputSetData) {
        this.caseSensitive = data.caseSensitive ?? true;
        this.tsconfigPath = normalizePath(data.tsconfigPath);

        const filesSet = new Set<string>();
        const addFile = (p: string, isConfig = false) => {
            if (isBundledUri(p)) {
                return;
            }
            const norm = normalizePath(p);
            const key = toKey(norm, this.caseSensitive);
            filesSet.add(norm);
            this.exactFileKeys.add(key);
            this.allAnchorKeys.add(key);
            if (isConfig) {
                this.configFileKeys.add(key);
            }
        };

        addFile(this.tsconfigPath, true);
        for (const cfg of data.configFileNames ?? []) {
            addFile(cfg, true);
        }
        for (const src of data.sourceFileNames ?? []) {
            addFile(src, false);
        }

        const dirList: NeoscriptWatchInput[] = [];
        const aliasSeen = new Set<string>();
        const memSeen = new Set<string>();

        const addAlias = (logical: string, target: string) => {
            if (isBundledUri(logical) || isBundledUri(target)) {
                return;
            }
            const normPath = normalizePath(logical);
            const normTarget = normalizePath(target);
            if (normPath === normTarget) {
                return;
            }
            const pathKey = toKey(normPath, this.caseSensitive);
            const targetKey = toKey(normTarget, this.caseSensitive);
            const pairKey = `${pathKey}\0${targetKey}`;
            if (aliasSeen.has(pairKey)) {
                return;
            }
            aliasSeen.add(pairKey);
            this.aliasMap.push({ path: normPath, target: normTarget, pathKey, targetKey });
            this.allAnchorKeys.add(pathKey);
            this.allAnchorKeys.add(targetKey);
        };

        for (const input of data.watchInputs ?? []) {
            if (!input.path || isBundledUri(input.path)) {
                continue;
            }
            const norm = normalizePath(input.path);
            const key = toKey(norm, this.caseSensitive);
            switch (input.kind) {
                case "file":
                    addFile(norm, false);
                    break;
                case "directory":
                    dirList.push({ ...input, path: norm as any });
                    this.allAnchorKeys.add(key);
                    if (input.exists) {
                        this.positiveDirKeys.add(key);
                    }
                    else {
                        this.missingDirKeys.add(key);
                    }
                    break;
                case "alias":
                    addAlias(norm, input.target);
                    break;
                case "membership": {
                    const mKey = `${key}\0${input.recursive}`;
                    if (!memSeen.has(mKey)) {
                        memSeen.add(mKey);
                        this.membershipEntries.push({ path: norm, recursive: input.recursive, key });
                        this.allAnchorKeys.add(key);
                    }
                    break;
                }
            }
        }

        for (const retained of data.retainedAliases ?? []) {
            addAlias(retained.path, retained.target);
        }

        this.files = [...filesSet].sort();
        this.directories = dirList;
        this.aliases = this.aliasMap.map(a => ({ path: a.path, target: a.target }));
        this.memberships = this.membershipEntries.map(m => ({ path: m.path, recursive: m.recursive }));
    }

    matches(eventPath: string, _eventKind?: WatchEventKind): boolean {
        if (!eventPath) {
            return false;
        }
        const key = toKey(eventPath, this.caseSensitive);

        // Exact tracked files always match (even if located inside a dir normally ignored).
        if (this.exactFileKeys.has(key)) {
            return true;
        }

        // Exact alias paths or alias targets always match.
        for (const alias of this.aliasMap) {
            if (isSameOrDescendant(key, alias.pathKey) || isSameOrDescendant(key, alias.targetKey)) {
                return true;
            }
        }

        // Ancestor directory events affecting any tracked anchor (file, dir, alias, membership).
        for (const anchor of this.allAnchorKeys) {
            if (isSameOrDescendant(anchor, key)) {
                return true;
            }
        }

        // Positive directory probe: exact path or ancestor ONLY (never arbitrary descendants).
        if (this.positiveDirKeys.has(key)) {
            return true;
        }

        // Failed directory probe: any descendant may create it or satisfy the lookup.
        for (const missingDir of this.missingDirKeys) {
            if (isSameOrDescendant(key, missingDir)) {
                return true;
            }
        }

        for (const mem of this.membershipEntries) {
            if (!isSameOrDescendant(key, mem.key)) {
                continue;
            }
            // Ignore build outputs / Vite cache / git metadata relative to the membership root
            // so projects located under an ancestor directory named dist/.vite/.git still work.
            if (isIgnoredCacheOrOutput(key.slice(mem.key.length), mem.recursive)) {
                continue;
            }
            if (mem.recursive) {
                if (isPotentialSourceOrManifest(key)) {
                    return true;
                }
            }
            else {
                if (isImmediateChild(key, mem.key) && isPotentialSourceOrManifest(key)) {
                    return true;
                }
                // For nonrecursive typeRoots, package.json one level deeper (typeRoot/<pkg>/package.json)
                // or immediate child directory additions/removals matter.
                if (key.endsWith("/package.json")) {
                    const rel = key.slice(mem.key.length + 1);
                    if (rel.split("/").length === 2) {
                        return true;
                    }
                }
            }
        }

        return false;
    }

    expandAliases(eventPath: string): string[] {
        const norm = normalizePath(eventPath);
        const key = toKey(norm, this.caseSensitive);
        const result = new Set<string>([norm]);
        for (const alias of this.aliasMap) {
            if (key === alias.targetKey || isSameOrDescendant(key, alias.targetKey)) {
                result.add(alias.path);
            }
            else if (key === alias.pathKey) {
                result.add(alias.target);
            }
        }
        return [...result];
    }

    needsReopen(eventPath: string, eventKind?: WatchEventKind): boolean {
        const key = toKey(eventPath, this.caseSensitive);
        if (this.configFileKeys.has(key)) {
            return true;
        }
        for (const alias of this.aliasMap) {
            if (isSameOrDescendant(alias.targetKey, key) || key === alias.targetKey || key === alias.pathKey) {
                if (eventKind === "create" || eventKind === "delete") {
                    return true;
                }
            }
        }
        for (const missingDir of this.missingDirKeys) {
            if (isSameOrDescendant(key, missingDir) || isSameOrDescendant(missingDir, key)) {
                return true;
            }
        }
        for (const anchor of this.allAnchorKeys) {
            if (key !== anchor && isSameOrDescendant(anchor, key)) {
                return true;
            }
        }
        for (const mem of this.membershipEntries) {
            if (!isSameOrDescendant(key, mem.key)) {
                continue;
            }
            if (isIgnoredCacheOrOutput(key.slice(mem.key.length), mem.recursive)) {
                continue;
            }
            if (
                (mem.recursive && isPotentialSourceOrManifest(key)) ||
                (!mem.recursive && isImmediateChild(key, mem.key) && isPotentialSourceOrManifest(key))
            ) {
                if (eventKind === "create" || eventKind === "delete") {
                    return true;
                }
            }
        }
        return false;
    }
}

export function retainAliases(
    next: ReadonlyArray<{ readonly path: string; readonly target: string; }>,
    previous: ReadonlyArray<{ readonly path: string; readonly target: string; }>,
    missingPaths?: readonly string[],
    caseSensitive = true,
    isDanglingLink?: (filePath: string) => boolean,
): Array<{ readonly path: string; readonly target: string; }> {
    const seen = new Set<string>();
    const nextLogicalKeys = new Set<string>();
    const missingKeys = missingPaths
        ? new Set(missingPaths.map(p => toKey(p, caseSensitive)))
        : undefined;
    const out: Array<{ readonly path: string; readonly target: string; }> = [];

    for (const item of next) {
        const normPath = normalizePath(item.path);
        const normTarget = normalizePath(item.target);
        nextLogicalKeys.add(toKey(normPath, caseSensitive));
        const key = `${toKey(normPath, caseSensitive)}\0${toKey(normTarget, caseSensitive)}`;
        if (seen.has(key)) {
            continue;
        }
        seen.add(key);
        out.push({ path: normPath, target: normTarget });
    }

    for (const item of previous) {
        const normPath = normalizePath(item.path);
        const normTarget = normalizePath(item.target);
        const logicalKey = toKey(normPath, caseSensitive);
        // Drop old targets when a symlink is repointed or removed. Retain dangling symlinks
        // even when wildcard directory scans skip broken links via stat().
        if (nextLogicalKeys.has(logicalKey)) {
            continue;
        }
        if (missingKeys && !missingKeys.has(logicalKey) && !isDanglingLink?.(normPath)) {
            continue;
        }
        const key = `${logicalKey}\0${toKey(normTarget, caseSensitive)}`;
        if (seen.has(key)) {
            continue;
        }
        seen.add(key);
        out.push({ path: normPath, target: normTarget });
    }
    return out;
}
