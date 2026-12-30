import {
    API,
    type FileNotifications,
    type Project,
} from "@typescript/typescript/async";
import path from "node:path";

export interface CompilerSnapshot<P = Project<any>> {
    getConfiguredProject(configFile: string): P | undefined;
    update(params: {
        openProjects?: string[];
        ensurePrograms?: boolean;
        fileNotifications?: FileNotifications;
    }): Promise<CompilerSnapshot<P>>;
    dispose(): Promise<void> | void;
}

export interface CompilerApi<P = Project<any>> {
    createSnapshot(params: {
        openProjects: string[];
        ensurePrograms: boolean;
    }): Promise<CompilerSnapshot<P>>;
    getCanonicalFileName?(fileName: string): string;
    close(): Promise<void> | void;
}

export interface SnapshotLease<P = Project<any>> {
    readonly api: CompilerApi<P>;
    readonly snapshot: CompilerSnapshot<P>;
    readonly project: P;
    readonly revision: number;
    readonly generation: number;
    readonly caseSensitive: boolean;
    release(): void;
}

export interface CompilerSessionOptions<P = Project<any>> {
    readonly tsconfigPath: string;
    readonly cwd?: string;
    readonly createApi?: (cwd: string) => CompilerApi<P> | Promise<CompilerApi<P>>;
}

export function isTransportError(error: unknown): boolean {
    if (!error || typeof error !== "object") {
        return false;
    }
    const err = error as { code?: unknown; message?: unknown; };
    const code = typeof err.code === "string" ? err.code : "";
    if (
        code === "EPIPE" ||
        code === "ECONNRESET" ||
        code === "EOF" ||
        code === "ERR_IPC_CHANNEL_CLOSED" ||
        code === "ERR_STREAM_DESTROYED"
    ) {
        return true;
    }
    const message = typeof err.message === "string" ? err.message.toLowerCase() : "";
    return (
        message.includes("connection got disposed") ||
        message.includes("connection closed") ||
        message.includes("channel closed") ||
        message.includes("transport") ||
        message.includes("server exited") ||
        message.includes("process exited") ||
        message.includes("client is closed") ||
        message.includes("api is closed")
    );
}

export class CompilerSession<P = Project<any>> {
    private readonly tsconfigPath: string;
    private readonly cwd: string;
    private readonly createApiFn: (cwd: string) => CompilerApi<P> | Promise<CompilerApi<P>>;

    private api: CompilerApi<P> | undefined;
    private currentSnapshot: CompilerSnapshot<P> | undefined;
    private currentProject: P | undefined;
    private initPromise: Promise<void> | undefined;
    private closePromise: Promise<void> | undefined;
    private closed = false;
    private caseSensitive = true;
    private revision = 0;
    private generation = 0;
    private updateQueue: Promise<unknown> = Promise.resolve();

    private readonly leaseCounts = new Map<CompilerSnapshot<P>, number>();
    private readonly retired = new Set<CompilerSnapshot<P>>();
    private readonly disposed = new WeakSet<CompilerSnapshot<P>>();
    private readonly pendingDisposals = new Set<Promise<void>>();

    constructor(options: CompilerSessionOptions<P>) {
        this.tsconfigPath = options.tsconfigPath;
        this.cwd = options.cwd ?? path.dirname(options.tsconfigPath);
        this.createApiFn = options.createApi ?? (cwd => new API({ cwd }) as unknown as CompilerApi<P>);
    }

    get currentRevision(): number {
        return this.revision;
    }

    get isClosed(): boolean {
        return this.closed;
    }

    get isCaseSensitive(): boolean {
        return this.caseSensitive;
    }

    async acquire(): Promise<SnapshotLease<P>> {
        if (this.closed) {
            throw new Error(`Compiler session for "${this.tsconfigPath}" is closed.`);
        }
        await this.ensureInitialized();
        if (this.closed || !this.api || !this.currentSnapshot || !this.currentProject) {
            throw new Error(`Compiler session for "${this.tsconfigPath}" is unavailable.`);
        }
        return this.createLease(this.api, this.currentSnapshot, this.currentProject, this.revision, this.generation);
    }

    update(params: {
        fileNotifications?: FileNotifications;
        reopen?: boolean;
    }): Promise<SnapshotLease<P>> {
        const run = () => this.runUpdate(params);
        const next = this.updateQueue.then(run, run);
        this.updateQueue = next.then(() => undefined, () => undefined);
        return next;
    }

    private async runUpdate(params: {
        fileNotifications?: FileNotifications;
        reopen?: boolean;
    }): Promise<SnapshotLease<P>> {
        if (this.closed) {
            throw new Error(`Compiler session for "${this.tsconfigPath}" is closed.`);
        }
        const wasInitialized = Boolean(this.currentSnapshot && this.currentProject && this.api);
        await this.ensureInitialized();
        const api = this.api;
        const baseSnapshot = this.currentSnapshot;
        const gen = this.generation;
        if (this.closed || !api || !baseSnapshot) {
            throw new Error(`Compiler session for "${this.tsconfigPath}" is unavailable.`);
        }
        if (!wasInitialized && params.reopen && this.currentProject) {
            return this.createLease(api, baseSnapshot, this.currentProject, this.revision, gen);
        }

        let nextSnapshot: CompilerSnapshot<P>;
        try {
            if (params.reopen) {
                nextSnapshot = await api.createSnapshot({
                    openProjects: [this.tsconfigPath],
                    ensurePrograms: true,
                });
            }
            else {
                nextSnapshot = await baseSnapshot.update({
                    fileNotifications: params.fileNotifications,
                    ensurePrograms: true,
                });
            }
        }
        catch (error) {
            if (isTransportError(error)) {
                await this.resetSession(api);
            }
            throw error;
        }

        // If the session was closed or reset while updating, dispose the newly created snapshot if distinct.
        if (this.closed || this.generation !== gen || this.api !== api) {
            if (nextSnapshot !== baseSnapshot) {
                await this.disposeSnapshotOnce(nextSnapshot);
            }
            throw new Error(`Compiler session for "${this.tsconfigPath}" was superseded during update.`);
        }

        const nextProject = nextSnapshot.getConfiguredProject(this.tsconfigPath);
        if (!nextProject) {
            if (nextSnapshot !== baseSnapshot) {
                await this.disposeSnapshotOnce(nextSnapshot);
            }
            throw new Error(`Configured project "${this.tsconfigPath}" is missing from updated snapshot.`);
        }

        this.replaceSnapshot(nextSnapshot, nextProject);
        return this.createLease(api, nextSnapshot, nextProject, this.revision, this.generation);
    }

    async resetOnTransportError(error: unknown, failedApi?: CompilerApi<P>): Promise<boolean> {
        if (!isTransportError(error)) {
            return false;
        }
        const target = failedApi ?? this.api;
        if (!target) {
            return false;
        }
        await this.resetSession(target);
        return true;
    }

    close(): Promise<void> {
        if (this.closePromise) {
            return this.closePromise;
        }
        this.closed = true;
        this.generation++;
        this.closePromise = (async () => {
            const pendingInit = this.initPromise;
            const api = this.api;
            const current = this.currentSnapshot;
            this.api = undefined;
            this.currentSnapshot = undefined;
            this.currentProject = undefined;
            this.initPromise = undefined;

            if (pendingInit) {
                await pendingInit.catch(() => undefined);
            }
            if (current) {
                this.retireSnapshot(current);
            }
            for (const snap of [...this.retired]) {
                if ((this.leaseCounts.get(snap) ?? 0) === 0) {
                    this.retired.delete(snap);
                    await this.disposeSnapshotOnce(snap);
                }
            }
            await Promise.allSettled([...this.pendingDisposals]);
            if (api) {
                try {
                    await api.close();
                }
                catch {
                    // Best-effort close.
                }
            }
        })();
        return this.closePromise;
    }

    private ensureInitialized(): Promise<void> {
        if (this.currentSnapshot && this.currentProject && this.api) {
            return Promise.resolve();
        }
        if (this.initPromise) {
            return this.initPromise;
        }

        const gen = this.generation;
        const promise = (async () => {
            let api: CompilerApi<P> | undefined;
            let snapshot: CompilerSnapshot<P> | undefined;
            try {
                api = await this.createApiFn(this.cwd);
                if (this.closed || this.generation !== gen) {
                    throw new Error(`Compiler session for "${this.tsconfigPath}" was closed during initialization.`);
                }
                snapshot = await api.createSnapshot({
                    openProjects: [this.tsconfigPath],
                    ensurePrograms: true,
                });
                if (this.closed || this.generation !== gen) {
                    throw new Error(`Compiler session for "${this.tsconfigPath}" was closed during initialization.`);
                }
                const project = snapshot.getConfiguredProject(this.tsconfigPath);
                if (!project) {
                    throw new Error(`Configured project "${this.tsconfigPath}" could not be opened.`);
                }
                this.api = api;
                this.caseSensitive = api.getCanonicalFileName ? api.getCanonicalFileName("/A") === "/A" : true;
                this.currentSnapshot = snapshot;
                this.currentProject = project;
                this.revision++;
            }
            catch (error) {
                if (snapshot) {
                    await this.disposeSnapshotOnce(snapshot);
                }
                if (api) {
                    try {
                        await api.close();
                    }
                    catch {
                        // Ignore cleanup error after init failure.
                    }
                }
                if (this.generation === gen) {
                    this.api = undefined;
                    this.currentSnapshot = undefined;
                    this.currentProject = undefined;
                    this.initPromise = undefined;
                }
                throw error;
            }
        })();

        this.initPromise = promise;
        return promise;
    }

    private replaceSnapshot(nextSnapshot: CompilerSnapshot<P>, nextProject: P): void {
        const previous = this.currentSnapshot;
        this.currentProject = nextProject;
        if (nextSnapshot === previous) {
            // No-op update returned the same object; never dispose the live snapshot.
            return;
        }
        this.currentSnapshot = nextSnapshot;
        this.revision++;
        if (previous) {
            this.retireSnapshot(previous);
        }
    }

    private async resetSession(failedApi: CompilerApi<P>): Promise<void> {
        if (this.api !== failedApi) {
            return;
        }
        this.generation++;
        const current = this.currentSnapshot;
        this.api = undefined;
        this.currentSnapshot = undefined;
        this.currentProject = undefined;
        this.initPromise = undefined;

        if (current) {
            this.retireSnapshot(current);
        }
        try {
            await failedApi.close();
        }
        catch {
            // Failed transport close errors are swallowed so callers see the original failure.
        }
    }

    private createLease(
        api: CompilerApi<P>,
        snapshot: CompilerSnapshot<P>,
        project: P,
        revision: number,
        generation: number,
    ): SnapshotLease<P> {
        this.leaseCounts.set(snapshot, (this.leaseCounts.get(snapshot) ?? 0) + 1);
        let released = false;
        return {
            api,
            snapshot,
            project,
            revision,
            generation,
            caseSensitive: this.caseSensitive,
            release: () => {
                if (released) {
                    return;
                }
                released = true;
                const nextCount = (this.leaseCounts.get(snapshot) ?? 1) - 1;
                if (nextCount <= 0) {
                    this.leaseCounts.delete(snapshot);
                    if (this.retired.delete(snapshot)) {
                        const disposal = this.disposeSnapshotOnce(snapshot);
                        this.pendingDisposals.add(disposal);
                        disposal.finally(() => this.pendingDisposals.delete(disposal));
                    }
                }
                else {
                    this.leaseCounts.set(snapshot, nextCount);
                }
            },
        };
    }

    private retireSnapshot(snapshot: CompilerSnapshot<P>): void {
        if (this.disposed.has(snapshot)) {
            return;
        }
        if ((this.leaseCounts.get(snapshot) ?? 0) === 0) {
            const disposal = this.disposeSnapshotOnce(snapshot);
            this.pendingDisposals.add(disposal);
            disposal.finally(() => this.pendingDisposals.delete(disposal));
        }
        else {
            this.retired.add(snapshot);
        }
    }

    private async disposeSnapshotOnce(snapshot: CompilerSnapshot<P>): Promise<void> {
        if (this.disposed.has(snapshot)) {
            return;
        }
        this.disposed.add(snapshot);
        try {
            await snapshot.dispose();
        }
        catch {
            // Best-effort snapshot disposal.
        }
    }
}
