import type { HostWatcherLike } from "./watcher.js";

export interface TestSpecificationLike {
    readonly moduleId: string;
}

export interface VitestProjectConfigLike {
    readonly watch?: boolean;
    readonly browser?: { readonly enabled?: boolean; };
    readonly experimental?: { readonly fsModuleCache?: boolean; };
}

export interface VitestProjectLike {
    readonly config?: VitestProjectConfigLike;
    readonly vite?: {
        readonly watcher?: HostWatcherLike;
    };
}

export interface VitestLike {
    readonly config?: {
        readonly watch?: boolean;
        readonly experimental?: { readonly fsModuleCache?: boolean; };
    };
    readonly filenamePattern?: string | readonly string[];
    onClose?(fn: () => void | Promise<void>): void;
    onServerRestart?(fn: () => void | Promise<void>): void;
    invalidateFile?(filepath: string): void;
    waitForTestRunEnd?(): Promise<void>;
    getRelevantTestSpecifications?(filters?: string[]): Promise<TestSpecificationLike[]>;
    rerunTestSpecifications?(specifications: TestSpecificationLike[], allTestsRun?: boolean): Promise<unknown>;
}

export interface VitestContextLike {
    readonly vitest?: VitestLike;
    readonly project?: VitestProjectLike;
}

export function validateVitestConfig(context: VitestContextLike): void {
    const projectConfig = context.project?.config;
    const rootConfig = context.vitest?.config;

    if (projectConfig?.browser?.enabled === true) {
        throw new Error(
            "vite-plugin-neoscript v1 does not support Vitest Browser Mode. Run tests in Node mode or disable browser.enabled.",
        );
    }

    if (projectConfig?.experimental?.fsModuleCache === true || rootConfig?.experimental?.fsModuleCache === true) {
        throw new Error(
            "vite-plugin-neoscript is incompatible with Vitest experimental.fsModuleCache because cached modules can bypass semantic neoscript transforms. Disable experimental.fsModuleCache.",
        );
    }
}

export function isVitestWatchMode(context: VitestContextLike): boolean {
    if (context.vitest?.config?.watch === true) {
        return true;
    }
    if (context.project?.config?.watch === true) {
        return true;
    }
    return false;
}

export interface VitestWatchCoordinatorOptions {
    readonly vitest: VitestLike;
    readonly getRecordedFilePaths: () => readonly string[];
}

export class VitestWatchCoordinator {
    private readonly vitest: VitestLike;
    private readonly getRecordedFilePaths: () => readonly string[];

    private rerunPending = false;
    private activeRerunPromise: Promise<void> | undefined;
    private closed = false;

    constructor(options: VitestWatchCoordinatorOptions) {
        this.vitest = options.vitest;
        this.getRecordedFilePaths = options.getRecordedFilePaths;
    }

    async scheduleRerun(): Promise<void> {
        if (this.closed) {
            return;
        }
        this.rerunPending = true;
        if (this.activeRerunPromise) {
            return this.activeRerunPromise;
        }
        const promise = this.runLoop().finally(() => {
            if (this.activeRerunPromise === promise) {
                this.activeRerunPromise = undefined;
            }
        });
        this.activeRerunPromise = promise;
        return promise;
    }

    close(): void {
        this.closed = true;
        this.rerunPending = false;
    }

    private async resolveSelectedSpecs(): Promise<TestSpecificationLike[]> {
        // Prefer the host's live filenamePattern so we always respect user selection
        // without widening to an unfiltered glob or falling back to stale specs.
        if (this.vitest.getRelevantTestSpecifications) {
            const rawPattern = this.vitest.filenamePattern;
            const filters = Array.isArray(rawPattern)
                ? rawPattern
                : typeof rawPattern === "string"
                ? [rawPattern]
                : undefined;
            return await this.vitest.getRelevantTestSpecifications(filters ? [...filters] : undefined);
        }
        return [];
    }

    private async runLoop(): Promise<void> {
        while (this.rerunPending && !this.closed) {
            this.rerunPending = false;
            // Wait for any in-progress test run so we do not collide with Vitest's runner.
            if (this.vitest.waitForTestRunEnd) {
                await this.vitest.waitForTestRunEnd();
            }
            if (this.closed) {
                return;
            }

            // Invalidate all recorded compiled & failed source/test files before rerunning.
            if (this.vitest.invalidateFile) {
                for (const filePath of this.getRecordedFilePaths()) {
                    this.vitest.invalidateFile(filePath);
                }
            }

            const specs = await this.resolveSelectedSpecs();
            if (this.closed || specs.length === 0 || !this.vitest.rerunTestSpecifications) {
                continue;
            }

            try {
                await this.vitest.rerunTestSpecifications(specs);
            }
            catch (err) {
                const message = err instanceof Error ? err.message : String(err);
                if (this.closed || message.includes("pool is cancelling") || message.includes("Closing rpc")) {
                    return;
                }
                throw err;
            }
        }
    }
}
