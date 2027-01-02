import type {
    FileNotifications,
    NeoscriptWatchInput,
    Project,
} from "@typescript/typescript/async";
import { createHash } from "node:crypto";
import {
    existsSync,
    lstatSync,
} from "node:fs";
import { normalizePath } from "./filter.js";
import {
    CompilerSession,
    isTransportError,
    type SnapshotLease,
} from "./session.js";
import {
    retainAliases,
    WatchInputSet,
} from "./watch-inputs.js";
import type {
    WatchCoverageError,
    WatchEvent,
    WatchManager,
} from "./watcher.js";

export interface WatchableProgram {
    getSourceFileNames(): Promise<readonly string[]>;
    getConfigFileNames?(): Promise<readonly string[]>;
    getNeoscriptWatchInputs?(): Promise<readonly NeoscriptWatchInput[]>;
    getSourceFile?(file: string): Promise<{ readonly text: string; } | undefined>;
}

export interface WatchableProject {
    readonly program: WatchableProgram;
}

export interface RevisionLease<P extends WatchableProject = Project<any>> {
    readonly lease: SnapshotLease<P>;
    readonly revision: number;
    readonly inputSet: WatchInputSet;
}

export interface RevisionChangedInfo {
    readonly revision: number;
    readonly error?: unknown;
}

export interface RevisionControllerOptions<P extends WatchableProject = Project<any>> {
    readonly tsconfigPath: string;
    readonly session: CompilerSession<P>;
    readonly watchManager?: WatchManager;
    readonly caseSensitive?: boolean;
    readonly onRevisionChanged?: (info: RevisionChangedInfo) => void;
}

function formatCoverageError(errors: readonly WatchCoverageError[]): Error {
    const details = errors.map(e => `${e.path}: ${e.reason}`).join("; ");
    return new Error(`neoscript watch coverage failed (${details}). Outputs are not current until watch coverage returns or the host restarts.`);
}

function isDanglingSymlink(filePath: string): boolean {
    try {
        return lstatSync(filePath).isSymbolicLink() && !existsSync(filePath);
    }
    catch {
        return false;
    }
}

export class RevisionController<P extends WatchableProject = Project<any>> {
    private readonly tsconfigPath: string;
    private readonly session: CompilerSession<P>;
    private readonly watchManager: WatchManager | undefined;
    private readonly explicitCaseSensitive: boolean | undefined;
    private caseSensitive: boolean;
    private readonly onRevisionChanged: ((info: RevisionChangedInfo) => void) | undefined;

    private inputSet: WatchInputSet;
    private retainedAliases: Array<{ readonly path: string; readonly target: string; }> = [];
    private started = false;
    private dirty = false;
    private closed = false;
    private revision = 0;
    private errorRevision: Error | undefined;
    private refreshPromise: Promise<void> | undefined;
    private hasPendingUpdate = false;
    private pendingReopen = false;
    private readonly pendingCreated = new Set<string>();
    private readonly pendingChanged = new Set<string>();
    private readonly pendingDeleted = new Set<string>();
    private readonly previousFileHashes = new Map<string, Set<string>>();
    private transportResetPending = false;

    constructor(options: RevisionControllerOptions<P>) {
        this.tsconfigPath = normalizePath(options.tsconfigPath);
        this.session = options.session;
        this.watchManager = options.watchManager;
        this.explicitCaseSensitive = options.caseSensitive;
        this.caseSensitive = options.caseSensitive ?? true;
        this.onRevisionChanged = options.onRevisionChanged;
        this.inputSet = new WatchInputSet({
            tsconfigPath: this.tsconfigPath,
            caseSensitive: this.caseSensitive,
        });
    }

    get currentRevision(): number {
        return this.revision;
    }

    get currentInputSet(): WatchInputSet {
        return this.inputSet;
    }

    get isDirty(): boolean {
        return this.dirty;
    }

    get currentError(): Error | undefined {
        return this.errorRevision;
    }

    isCurrent(revision: number): boolean {
        return (
            !this.closed &&
            !this.dirty &&
            !this.errorRevision &&
            !this.watchManager?.hasCoverageError &&
            revision === this.revision
        );
    }

    markTransportReset(): void {
        this.transportResetPending = true;
        this.dirty = true;
    }

    isKnownPriorSourceText(filePath: string, text: string): boolean {
        const hash = createHash("sha256").update(text).digest("hex");
        for (const candidate of this.inputSet.expandAliases(filePath)) {
            const norm = normalizePath(candidate);
            const key = this.caseSensitive ? norm : norm.toLowerCase();
            if (this.previousFileHashes.get(key)?.has(hash)) {
                return true;
            }
        }
        return false;
    }

    private recordPriorSourceText(filePath: string, text: string): void {
        const norm = normalizePath(filePath);
        const key = this.caseSensitive ? norm : norm.toLowerCase();
        const hash = createHash("sha256").update(text).digest("hex");
        let hashes = this.previousFileHashes.get(key);
        if (!hashes) {
            hashes = new Set<string>();
        }
        else {
            this.previousFileHashes.delete(key);
        }
        hashes.delete(hash);
        hashes.add(hash);
        while (hashes.size > 4) {
            const oldestHash = hashes.values().next().value;
            if (oldestHash === undefined) {
                break;
            }
            hashes.delete(oldestHash);
        }
        this.previousFileHashes.set(key, hashes);
        while (this.previousFileHashes.size > 64) {
            const oldestKey = this.previousFileHashes.keys().next().value;
            if (oldestKey === undefined) {
                break;
            }
            this.previousFileHashes.delete(oldestKey);
        }
    }

    start(): Promise<void> {
        if (this.closed) {
            return Promise.resolve();
        }
        if (this.started) {
            return this.refreshPromise ?? Promise.resolve();
        }
        this.started = true;
        this.hasPendingUpdate = true;
        this.pendingReopen = false;
        this.dirty = true;
        // Ensure tsconfig is watched immediately before the first refresh finishes.
        this.watchManager?.reconcile(this.inputSet);
        return this.scheduleRefresh();
    }

    notifyChange(events: WatchEvent | readonly WatchEvent[]): Promise<void> {
        if (this.closed) {
            return Promise.resolve();
        }
        const list = Array.isArray(events) ? events : [events];
        if (list.length === 0) {
            return this.refreshPromise ?? Promise.resolve();
        }

        // Immediately mark the current revision obsolete so in-flight transforms know to discard.
        this.dirty = true;
        this.revision++;
        this.hasPendingUpdate = true;

        for (const event of list) {
            this.watchManager?.markObserved(event.path, event.kind);
            const expanded = this.inputSet.expandAliases(event.path);
            if (this.inputSet.needsReopen(event.path, event.kind)) {
                this.pendingReopen = true;
            }
            for (const p of expanded) {
                if (event.kind === "create") {
                    this.pendingDeleted.delete(p);
                    this.pendingChanged.delete(p);
                    this.pendingCreated.add(p);
                }
                else if (event.kind === "delete") {
                    this.pendingCreated.delete(p);
                    this.pendingChanged.delete(p);
                    this.pendingDeleted.add(p);
                }
                else {
                    if (this.pendingDeleted.delete(p)) {
                        this.pendingCreated.add(p);
                    }
                    else if (!this.pendingCreated.has(p)) {
                        this.pendingChanged.add(p);
                    }
                }
            }
        }

        return this.scheduleRefresh();
    }

    async acquireCurrent(): Promise<RevisionLease<P>> {
        if (this.closed) {
            throw new Error(`Revision controller for "${this.tsconfigPath}" is closed.`);
        }
        if (!this.started) {
            await this.start();
        }
        const hadInFlightRefresh = Boolean(this.refreshPromise);
        while (this.refreshPromise) {
            await this.refreshPromise;
        }
        if (!hadInFlightRefresh && this.transportResetPending && !this.closed) {
            this.transportResetPending = false;
            this.errorRevision = undefined;
            this.hasPendingUpdate = true;
            this.pendingReopen = true;
            this.dirty = true;
            await this.scheduleRefresh();
        }
        if (this.closed) {
            throw new Error(`Revision controller for "${this.tsconfigPath}" is closed.`);
        }
        if (this.watchManager?.hasCoverageError) {
            throw formatCoverageError(this.watchManager.currentCoverageErrors);
        }
        if (this.errorRevision) {
            throw this.errorRevision;
        }
        const lease = await this.session.acquire();
        return {
            lease,
            revision: this.revision,
            inputSet: this.inputSet,
        };
    }

    close(): void {
        if (this.closed) {
            return;
        }
        this.closed = true;
        this.hasPendingUpdate = false;
        this.pendingCreated.clear();
        this.pendingChanged.clear();
        this.pendingDeleted.clear();
    }

    private scheduleRefresh(): Promise<void> {
        if (this.refreshPromise) {
            return this.refreshPromise;
        }
        const promise = this.runRefreshLoop().finally(() => {
            if (this.refreshPromise === promise) {
                this.refreshPromise = undefined;
            }
        });
        this.refreshPromise = promise;
        return promise;
    }

    private async runRefreshLoop(): Promise<void> {
        while (this.hasPendingUpdate && !this.closed) {
            const reopen = this.pendingReopen;
            const created = [...this.pendingCreated];
            const changed = [...this.pendingChanged];
            const deleted = [...this.pendingDeleted];
            this.hasPendingUpdate = false;
            this.pendingReopen = false;
            this.pendingCreated.clear();
            this.pendingChanged.clear();
            this.pendingDeleted.clear();

            const hasNotifications = created.length > 0 || changed.length > 0 || deleted.length > 0;
            const fileNotifications: FileNotifications | undefined = hasNotifications
                ? {
                    created: created.length > 0 ? (created as any) : undefined,
                    changed: changed.length > 0 ? (changed as any) : undefined,
                    deleted: deleted.length > 0 ? (deleted as any) : undefined,
                }
                : undefined;

            let lease: SnapshotLease<P> | undefined;
            try {
                if (changed.length > 0 && !this.errorRevision && this.session.currentRevision > 0) {
                    try {
                        const priorLease = await this.session.acquire();
                        try {
                            const getSourceFile = priorLease.project.program.getSourceFile;
                            if (getSourceFile) {
                                await Promise.all(changed.map(async p => {
                                    const sf = await getSourceFile.call(priorLease.project.program, p);
                                    if (sf) {
                                        this.recordPriorSourceText(p, sf.text);
                                    }
                                }));
                            }
                        }
                        finally {
                            priorLease.release();
                        }
                    }
                    catch {
                        // Best-effort prior-text capture; proceed to refresh.
                    }
                }

                if (hasNotifications || reopen) {
                    lease = await this.session.update({ fileNotifications, reopen });
                }
                else {
                    lease = await this.session.acquire();
                }

                this.transportResetPending = false;
                const program = lease.project.program;
                if (this.explicitCaseSensitive === undefined) {
                    this.caseSensitive = lease.caseSensitive;
                }
                const [sourceFileNames, configFileNames, rawWatchInputs] = await Promise.all([
                    program.getSourceFileNames(),
                    program.getConfigFileNames ? program.getConfigFileNames() : Promise.resolve([]),
                    program.getNeoscriptWatchInputs ? program.getNeoscriptWatchInputs() : Promise.resolve([]),
                ]);

                const nextAliases = rawWatchInputs
                    .filter((i): i is Extract<NeoscriptWatchInput, { kind: "alias"; }> => i.kind === "alias")
                    .map(i => ({ path: i.path, target: i.target }));
                const missingPaths = rawWatchInputs
                    .filter((i): i is Extract<NeoscriptWatchInput, { kind: "file" | "directory"; }> => (i.kind === "file" || i.kind === "directory") && !i.exists)
                    .map(i => i.path);
                this.retainedAliases = retainAliases(nextAliases, this.retainedAliases, missingPaths, this.caseSensitive, isDanglingSymlink);

                const nextInputSet = new WatchInputSet({
                    tsconfigPath: this.tsconfigPath,
                    sourceFileNames,
                    configFileNames,
                    watchInputs: rawWatchInputs,
                    retainedAliases: this.retainedAliases,
                    caseSensitive: this.caseSensitive,
                });
                this.inputSet = nextInputSet;

                const coverageErrors = this.watchManager?.reconcile(nextInputSet) ?? [];
                if (coverageErrors.length > 0) {
                    this.errorRevision = formatCoverageError(coverageErrors);
                }
                else {
                    this.errorRevision = undefined;
                }
            }
            catch (err) {
                const errorObj = err instanceof Error ? err : new Error(String(err));
                this.errorRevision = errorObj;
                await this.session.resetOnTransportError(err);
                if (isTransportError(err)) {
                    this.transportResetPending = true;
                }
                // Keep previous watches active (plus tsconfig anchor) so recovery edits trigger refresh.
                this.watchManager?.reconcile(this.inputSet);
            }
            finally {
                lease?.release();
            }

            if (this.closed) {
                return;
            }

            // Only clear dirty and notify once no further edits arrived during this refresh.
            if (!this.hasPendingUpdate) {
                this.dirty = false;
                this.revision++;
                this.onRevisionChanged?.({
                    revision: this.revision,
                    error: this.errorRevision,
                });
            }
        }
    }
}
