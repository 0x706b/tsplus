import {
    existsSync,
    type FSWatcher,
    lstatSync,
    readdirSync,
    realpathSync,
    statSync,
    watch as fsWatch,
} from "node:fs";
import path from "node:path";
import { normalizePath } from "./filter.js";
import {
    isIgnoredMembershipDirName,
    type WatchEventKind,
    type WatchInputSet,
} from "./watch-inputs.js";

export interface WatchEvent {
    readonly path: string;
    readonly kind: WatchEventKind;
}

export interface HostWatcherLike {
    add?(paths: string | readonly string[]): unknown;
    unwatch?(paths: string | readonly string[]): unknown;
    on(event: string, listener: (filePath: string) => void): unknown;
    off?(event: string, listener: (filePath: string) => void): unknown;
    removeListener?(event: string, listener: (filePath: string) => void): unknown;
}

export interface WatchCoverageError {
    readonly path: string;
    readonly reason: string;
}

export type WatchFn = (
    dir: string,
    options: { recursive: boolean; persistent: boolean; },
    listener: (eventType: string, filename: string | Buffer | null) => void,
) => FSWatcher;

export interface WatchManagerOptions {
    readonly tsconfigPath: string;
    readonly hostWatcher?: HostWatcherLike;
    readonly watchFn?: WatchFn;
    readonly onEvent: (event: WatchEvent) => void;
    readonly onCoverageError?: (error: WatchCoverageError) => void;
    readonly onCoverageRecovered?: () => void;
}

interface ActiveWatch {
    readonly dir: string;
    readonly recursive: boolean;
    readonly watcher: FSWatcher;
}

interface WatchTarget {
    readonly dir: string;
    readonly recursive: boolean;
}

function walkRecursiveMembership(rootDir: string, onEntry?: (rel: string) => void): string[] {
    const dirs: string[] = [];
    const stack: Array<{ dir: string; prefix: string; }> = [{ dir: rootDir, prefix: "" }];
    while (stack.length > 0) {
        const current = stack.pop()!;
        dirs.push(current.dir);
        let dirents;
        try {
            dirents = readdirSync(current.dir, { withFileTypes: true });
        }
        catch {
            continue;
        }
        for (const entry of dirents) {
            if (isIgnoredMembershipDirName(entry.name)) {
                continue;
            }
            const rel = current.prefix ? `${current.prefix}/${entry.name}` : entry.name;
            onEntry?.(rel);
            if (entry.isDirectory() && !entry.isSymbolicLink()) {
                stack.push({ dir: path.join(current.dir, entry.name), prefix: rel });
            }
        }
    }
    return dirs;
}

function targetKey(dir: string, recursive: boolean): string {
    return `${normalizePath(dir)}\0${recursive}`;
}

function findNearestExistingDir(inputPath: string): string {
    let current = path.resolve(inputPath);
    while (true) {
        try {
            if (existsSync(current) && statSync(current).isDirectory()) {
                return normalizePath(current);
            }
        }
        catch {
            // Walk up to parent.
        }
        const parent = path.dirname(current);
        if (parent === current) {
            return normalizePath(current);
        }
        current = parent;
    }
}

function safeStatSignature(targetPath: string): string {
    try {
        const st = lstatSync(targetPath, { bigint: true });
        let real = "";
        try {
            real = normalizePath(realpathSync(targetPath));
        }
        catch {
            real = "dangling";
        }
        return `${st.isDirectory() ? "d" : st.isSymbolicLink() ? "l" : "f"}:${st.ino}:${st.size}:${st.mtimeNs}:${st.ctimeNs}:${real}`;
    }
    catch {
        return "missing";
    }
}

function inferEventKind(exists: boolean, eventType: string, prevSig: string | undefined): WatchEventKind {
    if (eventType === "rename") {
        if (exists) {
            return prevSig && prevSig !== "missing" ? "change" : "create";
        }
        return "delete";
    }
    return exists ? "change" : "delete";
}

export class WatchManager {
    private readonly tsconfigPath: string;
    private readonly hostWatcher: HostWatcherLike | undefined;
    private readonly watchFn: WatchFn;
    private readonly onEvent: (event: WatchEvent) => void;
    private readonly onCoverageError: ((error: WatchCoverageError) => void) | undefined;
    private readonly onCoverageRecovered: (() => void) | undefined;

    private readonly activeWatches = new Map<string, ActiveWatch>();
    private readonly hostListeners: Array<[string, (filePath: string) => void]> = [];
    private readonly addedHostPaths = new Set<string>();
    private signatures = new Map<string, string>();
    private membershipEntries = new Map<string, Set<string>>();
    private inputSet: WatchInputSet | undefined;
    private closed = false;
    private coverageErrors: WatchCoverageError[] = [];

    constructor(options: WatchManagerOptions) {
        this.tsconfigPath = normalizePath(options.tsconfigPath);
        this.hostWatcher = options.hostWatcher;
        this.watchFn = options.watchFn ?? ((dir, opts, listener) => fsWatch(dir, opts, listener));
        this.onEvent = options.onEvent;
        this.onCoverageError = options.onCoverageError;
        this.onCoverageRecovered = options.onCoverageRecovered;

        this.attachHostListeners();
    }

    get activeTargets(): readonly WatchTarget[] {
        return [...this.activeWatches.values()].map(w => ({ dir: w.dir, recursive: w.recursive }));
    }

    get currentCoverageErrors(): readonly WatchCoverageError[] {
        return this.coverageErrors;
    }

    get hasCoverageError(): boolean {
        return this.coverageErrors.length > 0;
    }

    hasObservedCurrentState(filePath: string): boolean {
        const norm = normalizePath(filePath);
        const prev = this.signatures.get(norm);
        return prev !== undefined && prev === safeStatSignature(norm);
    }

    markObserved(filePath: string, kind: WatchEventKind = "change", precomputedSig?: string): void {
        const norm = normalizePath(filePath);
        this.signatures.set(norm, precomputedSig ?? safeStatSignature(norm));
        if (!this.inputSet || (kind !== "create" && kind !== "delete")) {
            return;
        }
        const normKey = this.inputSet.caseSensitive ? norm : norm.toLowerCase();
        for (const mem of this.inputSet.memberships) {
            const memNorm = normalizePath(mem.path);
            const memPrefix = (this.inputSet.caseSensitive ? memNorm : memNorm.toLowerCase()) + "/";
            if (!normKey.startsWith(memPrefix)) {
                continue;
            }
            const rel = norm.slice(memNorm.length + 1);
            if (!mem.recursive && rel.includes("/")) {
                continue;
            }
            const entries = this.membershipEntries.get(mem.path);
            if (!entries) {
                continue;
            }
            if (kind === "create") {
                entries.add(rel);
            }
            else {
                entries.delete(rel);
            }
        }
    }

    reconcile(inputSet: WatchInputSet): WatchCoverageError[] {
        if (this.closed) {
            return [];
        }
        this.inputSet = inputSet;
        const previousSignatures = this.signatures;
        const preInstallSignatures = this.captureSignatures(inputSet, previousSignatures);
        const previousMembership = this.membershipEntries;
        const preInstallWalk = new Map<string, { dirs: string[]; entries: Set<string>; }>();
        for (const mem of inputSet.memberships) {
            if (mem.recursive && existsSync(mem.path)) {
                const entries = new Set<string>();
                const dirs = walkRecursiveMembership(mem.path, rel => entries.add(rel));
                preInstallWalk.set(mem.path, { dirs, entries });
            }
        }
        const preInstallMembership = this.captureMembershipEntries(inputSet, previousMembership, preInstallWalk);
        const desired = this.computeTargets(inputSet, preInstallWalk);
        const errors: WatchCoverageError[] = [];

        // Install all new watches FIRST before closing obsolete ones.
        for (const [key, target] of desired) {
            if (this.activeWatches.has(key)) {
                continue;
            }
            try {
                const watcher = this.watchFn(
                    target.dir,
                    { recursive: target.recursive, persistent: false },
                    (eventType, filename) => this.handleFsEvent(target.dir, eventType, filename),
                );
                watcher.on("error", err => {
                    this.recordRuntimeError(target.dir, key, err);
                });
                this.activeWatches.set(key, { dir: target.dir, recursive: target.recursive, watcher });
            }
            catch (err) {
                const reason = err instanceof Error ? err.message : String(err);
                errors.push({ path: target.dir, reason });
            }
        }

        // Keep the previous watch set active until all replacement watches succeed.
        if (errors.length === 0) {
            for (const [key, active] of [...this.activeWatches]) {
                if (!desired.has(key)) {
                    this.activeWatches.delete(key);
                    try {
                        active.watcher.close();
                    }
                    catch {
                        // Best-effort close.
                    }
                }
            }
        }

        // Update host watcher subscriptions for covered paths (never closing hostWatcher).
        if (this.hostWatcher?.add) {
            const toAdd = new Set<string>();
            for (const f of inputSet.files) {
                if (!f.toLowerCase().includes("/node_modules/")) {
                    toAdd.add(f);
                }
            }
            for (const p of toAdd) {
                if (!this.addedHostPaths.has(p)) {
                    try {
                        this.hostWatcher.add(p);
                        this.addedHostPaths.add(p);
                    }
                    catch {
                        // Supplemental Node fs.watch handles coverage.
                    }
                }
            }
        }

        const hadError = this.coverageErrors.length > 0;
        this.coverageErrors = errors;
        if (errors.length > 0) {
            for (const error of errors) {
                this.onCoverageError?.(error);
            }
        }
        else if (hadError) {
            this.onCoverageRecovered?.();
        }

        // Post-install stat/realpath reconciliation catches changes during discovery,
        // including edits to newly discovered paths while watches were being installed.
        const nextSignatures = this.captureSignatures(inputSet);
        this.signatures = nextSignatures;
        for (const [filePath, sig] of nextSignatures) {
            const prev = previousSignatures.get(filePath) ?? preInstallSignatures.get(filePath);
            if (prev !== undefined && prev !== sig) {
                const kind: WatchEventKind = sig === "missing" ? "delete" : prev === "missing" ? "create" : "change";
                this.onEvent({ path: filePath, kind });
            }
        }

        this.diffMembershipEntries(inputSet, previousMembership, preInstallMembership);

        return errors;
    }

    close(): void {
        if (this.closed) {
            return;
        }
        this.closed = true;

        // Detach only plugin-owned listeners on the host watcher; never close the host watcher.
        if (this.hostWatcher) {
            for (const [event, listener] of this.hostListeners) {
                if (this.hostWatcher.off) {
                    this.hostWatcher.off(event, listener);
                }
                else if (this.hostWatcher.removeListener) {
                    this.hostWatcher.removeListener(event, listener);
                }
            }
        }
        this.hostListeners.length = 0;
        this.addedHostPaths.clear();

        for (const active of this.activeWatches.values()) {
            try {
                active.watcher.close();
            }
            catch {
                // Best-effort close.
            }
        }
        this.activeWatches.clear();
        this.coverageErrors = [];
    }

    private attachHostListeners(): void {
        if (!this.hostWatcher) {
            return;
        }
        const mapping: Array<[string, WatchEventKind]> = [
            ["add", "create"],
            ["change", "change"],
            ["unlink", "delete"],
            ["addDir", "create"],
            ["unlinkDir", "delete"],
        ];
        for (const [event, kind] of mapping) {
            const listener = (filePath: string) => {
                if (this.closed || !this.inputSet) {
                    return;
                }
                const norm = normalizePath(filePath);
                if (this.inputSet.matches(norm, kind)) {
                    this.markObserved(norm, kind);
                    this.onEvent({ path: norm, kind });
                }
            };
            this.hostListeners.push([event, listener]);
            this.hostWatcher.on(event, listener);
        }
    }

    private recordRuntimeError(dir: string, key: string, err: unknown): void {
        if (this.closed) {
            return;
        }
        const active = this.activeWatches.get(key);
        if (active) {
            this.activeWatches.delete(key);
            try {
                active.watcher.close();
            }
            catch {
                // Best-effort close.
            }
        }
        const reason = err instanceof Error ? err.message : String(err);
        const coverageError: WatchCoverageError = { path: dir, reason };
        this.coverageErrors = [...this.coverageErrors, coverageError];
        this.onCoverageError?.(coverageError);
    }

    private handleFsEvent(dir: string, eventType: string, filename: string | Buffer | null): void {
        if (this.closed || !this.inputSet) {
            return;
        }
        if (!filename) {
            // Ambiguous event: reconcile all tracked signatures and membership directories.
            const next = this.captureSignatures(this.inputSet);
            for (const [trackedPath, sig] of next) {
                const prev = this.signatures.get(trackedPath);
                if (prev !== sig) {
                    this.signatures.set(trackedPath, sig);
                    const kind: WatchEventKind = sig === "missing" ? "delete" : prev === "missing" ? "create" : "change";
                    this.onEvent({ path: trackedPath, kind });
                }
            }
            this.diffMembershipEntries(this.inputSet, this.membershipEntries);
            return;
        }
        const fullPath = normalizePath(path.join(dir, filename.toString()));
        const prevSig = this.signatures.get(fullPath);
        const nextSig = safeStatSignature(fullPath);
        const kind = inferEventKind(nextSig !== "missing", eventType, prevSig);
        if (this.inputSet.matches(fullPath, kind)) {
            this.markObserved(fullPath, kind, nextSig);
            this.onEvent({ path: fullPath, kind });
        }
    }

    private computeTargets(
        inputSet: WatchInputSet,
        recursiveWalkCache?: ReadonlyMap<string, { dirs: string[]; entries: Set<string>; }>,
    ): Map<string, WatchTarget> {
        const targets = new Map<string, WatchTarget>();
        const add = (dir: string, recursive: boolean) => {
            const norm = normalizePath(dir);
            const key = targetKey(norm, recursive);
            if (!targets.has(key)) {
                targets.set(key, { dir: norm, recursive });
            }
        };

        // Always watch selected tsconfig (or nearest existing ancestor).
        add(findNearestExistingDir(path.dirname(this.tsconfigPath)), false);

        for (const file of inputSet.files) {
            add(findNearestExistingDir(path.dirname(file)), false);
        }

        for (const alias of inputSet.aliases) {
            add(findNearestExistingDir(path.dirname(alias.path)), false);
            add(findNearestExistingDir(path.dirname(alias.target)), false);
        }

        for (const dir of inputSet.directories) {
            if (dir.kind !== "directory") {
                continue;
            }
            if (dir.exists) {
                add(findNearestExistingDir(dir.path), false);
                add(findNearestExistingDir(path.dirname(dir.path)), false);
            }
            else {
                // Missing directories watch nearest existing ancestor NON-recursively.
                add(findNearestExistingDir(dir.path), false);
            }
        }

        for (const mem of inputSet.memberships) {
            if (existsSync(mem.path)) {
                if (mem.recursive) {
                    // Watch non-excluded subdirectories non-recursively so node_modules/.git/.vite/dist
                    // are never recursively watched (avoiding ENOSPC on default tsconfig projects).
                    const dirs = recursiveWalkCache?.get(mem.path)?.dirs ?? walkRecursiveMembership(mem.path);
                    for (const dir of dirs) {
                        add(dir, false);
                    }
                }
                else {
                    add(mem.path, false);
                }
                add(findNearestExistingDir(path.dirname(mem.path)), false);
            }
            else {
                add(findNearestExistingDir(mem.path), false);
            }
        }

        // Collapse non-recursive target only when an identical dir is NOT needed separately;
        // keeping explicit entries guarantees exact coverage semantics.
        return targets;
    }

    private captureSignatures(inputSet: WatchInputSet, skip?: ReadonlyMap<string, string>): Map<string, string> {
        const map = new Map<string, string>();
        const record = (p: string) => {
            if (skip?.has(p)) {
                return;
            }
            map.set(p, safeStatSignature(p));
        };
        for (const file of inputSet.files) {
            record(file);
        }
        for (const alias of inputSet.aliases) {
            record(alias.path);
            record(alias.target);
        }
        for (const dir of inputSet.directories) {
            record(dir.path);
        }
        return map;
    }

    private diffMembershipEntries(
        inputSet: WatchInputSet,
        previousMembership: ReadonlyMap<string, Set<string>>,
        preInstallMembership?: ReadonlyMap<string, Set<string>>,
    ): void {
        const nextMembership = this.captureMembershipEntries(inputSet);
        this.membershipEntries = nextMembership;
        for (const [dir, nextChildren] of nextMembership) {
            const prevChildren = previousMembership.get(dir) ?? preInstallMembership?.get(dir);
            if (!prevChildren) {
                continue;
            }
            for (const child of nextChildren) {
                if (!prevChildren.has(child)) {
                    const childPath = normalizePath(path.join(dir, child));
                    if (inputSet.matches(childPath, "create")) {
                        this.onEvent({ path: childPath, kind: "create" });
                    }
                }
            }
            for (const child of prevChildren) {
                if (!nextChildren.has(child)) {
                    const childPath = normalizePath(path.join(dir, child));
                    if (inputSet.matches(childPath, "delete")) {
                        this.onEvent({ path: childPath, kind: "delete" });
                    }
                }
            }
        }
    }

    private captureMembershipEntries(
        inputSet: WatchInputSet,
        skip?: ReadonlyMap<string, Set<string>>,
        recursiveWalkCache?: ReadonlyMap<string, { dirs: string[]; entries: Set<string>; }>,
    ): Map<string, Set<string>> {
        const map = new Map<string, Set<string>>();
        for (const mem of inputSet.memberships) {
            if (skip?.has(mem.path)) {
                continue;
            }
            try {
                if (mem.recursive) {
                    const cached = recursiveWalkCache?.get(mem.path);
                    if (cached) {
                        map.set(mem.path, cached.entries);
                    }
                    else {
                        const entries = new Set<string>();
                        walkRecursiveMembership(mem.path, rel => entries.add(rel));
                        map.set(mem.path, entries);
                    }
                }
                else {
                    map.set(mem.path, new Set(readdirSync(mem.path)));
                }
            }
            catch {
                map.set(mem.path, new Set<string>());
            }
        }
        return map;
    }
}
