import type {
    Plugin,
    ViteDevServer,
} from "vite";
import {
    filterModuleId,
    normalizePath,
    resolveTsConfigPath,
} from "./filter.js";
import { RevisionController } from "./revision.js";
import { CompilerSession } from "./session.js";
import {
    createRevisionDiagnosticsCache,
    transformModuleWithRetry,
} from "./transform.js";
import {
    isVitestWatchMode,
    validateVitestConfig,
    type VitestContextLike,
    VitestWatchCoordinator,
} from "./vitest.js";
import type { WatchEventKind } from "./watch-inputs.js";
import { WatchManager } from "./watcher.js";

export { collectFileDiagnostics, collectRevisionDiagnostics, deduplicateDiagnostics, formatDiagnosticCode, formatDiagnosticMessage, getDiagnosticLocation, reportDiagnostics } from "./diagnostics.js";
export type { DiagnosticError, DiagnosticHost, DiagnosticLocation, DiagnosticProgram, RevisionDiagnostics } from "./diagnostics.js";
export { emitModule } from "./emit.js";
export type { EmitModuleOptions, EmittedModule, NormalizedSourceMap } from "./emit.js";
export { filterModuleId, normalizePath, resolveTsConfigPath } from "./filter.js";
export type { FilteredModuleId } from "./filter.js";
export { findProjectMember, formatNonMemberError, isProjectMember, validateProjectOptions } from "./project.js";
export { RevisionController } from "./revision.js";
export type { RevisionChangedInfo, RevisionControllerOptions, RevisionLease, WatchableProgram, WatchableProject } from "./revision.js";
export { CompilerSession, isTransportError } from "./session.js";
export type { CompilerApi, CompilerSessionOptions, CompilerSnapshot, SnapshotLease } from "./session.js";
export { createRevisionDiagnosticsCache, prepareAndCheckModule, transformModuleWithRetry } from "./transform.js";
export type { PreparedTransform, PrepareTransformOptions, RevisionDiagnosticsCache, TransformModuleWithRetryOptions, TransformProgram, TransformProject, TransformRevisionGuard } from "./transform.js";
export { isVitestWatchMode, validateVitestConfig, VitestWatchCoordinator } from "./vitest.js";
export type { TestSpecificationLike, VitestContextLike, VitestLike, VitestProjectConfigLike, VitestProjectLike, VitestWatchCoordinatorOptions } from "./vitest.js";
export { retainAliases, WatchInputSet } from "./watch-inputs.js";
export type { WatchEventKind, WatchInputSetData } from "./watch-inputs.js";
export { WatchManager } from "./watcher.js";
export type { HostWatcherLike, WatchCoverageError, WatchEvent, WatchFn, WatchManagerOptions } from "./watcher.js";

export interface NeoscriptPluginOptions {
    tsconfig?: string;
}

export type NeoscriptPlugin = Plugin & {
    configureVitest?: (context: VitestContextLike) => void;
};

export default function neoscript(options?: NeoscriptPluginOptions): NeoscriptPlugin {
    // State lives strictly inside this factory invocation (one host session per plugin instance).
    let tsconfigPath: string | undefined;
    let session: CompilerSession | undefined;
    let watchManager: WatchManager | undefined;
    let revisionController: RevisionController | undefined;
    let vitestCoordinator: VitestWatchCoordinator | undefined;
    let devServer: ViteDevServer | undefined;
    let isVitest = false;
    let isVitestWatch = false;
    let isServe = false;
    let isWatchBuild = false;
    let initialRefreshDone = false;
    let lastCoverageError: Error | undefined;
    let closingPromise: Promise<void> | undefined;
    const revisionCache = createRevisionDiagnosticsCache();
    const recordedModuleIds = new Set<string>();
    const recordedFilePaths = new Set<string>();

    function invalidateBrowserModules(): void {
        if (!devServer || isVitest) {
            return;
        }
        const moduleGraph = devServer.environments?.client?.moduleGraph ?? devServer.moduleGraph;
        const seen = new Set<unknown>();
        for (const id of recordedModuleIds) {
            const mod = moduleGraph.getModuleById(id);
            if (mod && !seen.has(mod)) {
                seen.add(mod);
                moduleGraph.invalidateModule(mod);
            }
        }
        for (const filePath of recordedFilePaths) {
            const mods = moduleGraph.getModulesByFile(filePath);
            if (mods) {
                for (const mod of mods) {
                    if (!seen.has(mod)) {
                        seen.add(mod);
                        moduleGraph.invalidateModule(mod);
                    }
                }
            }
        }
    }

    function closeSession(): Promise<void> {
        if (closingPromise) {
            return closingPromise;
        }
        revisionCache.clear();
        const vc = vitestCoordinator;
        const rc = revisionController;
        const wm = watchManager;
        const current = session;
        vitestCoordinator = undefined;
        revisionController = undefined;
        watchManager = undefined;
        session = undefined;
        devServer = undefined;
        initialRefreshDone = false;
        lastCoverageError = undefined;
        recordedModuleIds.clear();
        recordedFilePaths.clear();
        vc?.close();
        rc?.close();
        wm?.close();
        if (!current) {
            return Promise.resolve();
        }
        const promise = current.close().finally(() => {
            if (closingPromise === promise) {
                closingPromise = undefined;
            }
        });
        closingPromise = promise;
        return promise;
    }

    function ensureSession(): CompilerSession {
        if (!tsconfigPath) {
            throw new Error("vite-plugin-neoscript has not resolved its Vite configuration yet.");
        }
        if (!session) {
            session = new CompilerSession({ tsconfigPath });
        }
        return session;
    }

    return {
        name: "vite-plugin-neoscript",
        enforce: "pre",
        configResolved(config) {
            tsconfigPath = resolveTsConfigPath(config.root, options?.tsconfig);
            isServe = config.command === "serve";
            isWatchBuild = config.command === "build" && Boolean(config.build.watch);
            session = new CompilerSession({ tsconfigPath });
        },
        configureVitest(context) {
            isVitest = true;
            try {
                validateVitestConfig(context);
            }
            catch (err) {
                void closeSession();
                throw err;
            }
            // If configureServer ran before configureVitest (e.g. vite.config.ts),
            // tear down any browser-dev watchers/controllers before continuing.
            revisionController?.close();
            watchManager?.close();
            revisionController = undefined;
            watchManager = undefined;
            initialRefreshDone = false;
            lastCoverageError = undefined;
            isVitestWatch = isVitestWatchMode(context);
            const vitest = context.vitest;
            vitest?.onClose?.(() => closeSession());
            vitest?.onServerRestart?.(() => closeSession());

            if (isVitestWatch && vitest && tsconfigPath) {
                const activeSession = ensureSession();
                const coordinator = new VitestWatchCoordinator({
                    vitest,
                    getRecordedFilePaths: () => [...recordedFilePaths],
                });
                vitestCoordinator = coordinator;

                watchManager = new WatchManager({
                    tsconfigPath,
                    hostWatcher: context.project?.vite?.watcher,
                    onEvent(event) {
                        void revisionController?.notifyChange(event);
                    },
                    onCoverageError(err) {
                        lastCoverageError = new Error(
                            `neoscript watch coverage failed (${err.path}: ${err.reason}). Outputs are not current.`,
                        );
                        if (vitest.invalidateFile) {
                            for (const filePath of recordedFilePaths) {
                                vitest.invalidateFile(filePath);
                            }
                        }
                        console.error(lastCoverageError.message);
                    },
                    onCoverageRecovered() {
                        lastCoverageError = undefined;
                    },
                });
                revisionController = new RevisionController({
                    tsconfigPath,
                    session: activeSession,
                    watchManager,
                    onRevisionChanged() {
                        revisionCache.clear();
                        if (!initialRefreshDone) {
                            initialRefreshDone = true;
                            return;
                        }
                        if (lastCoverageError) {
                            return;
                        }
                        // Never send browser reload messages in Vitest mode.
                        void coordinator.scheduleRerun().catch(err => {
                            console.error("[vite-plugin-neoscript] Vitest rerun failed:", err);
                        });
                    },
                });
                void revisionController.start();
            }
        },
        configureServer(server) {
            devServer = server;
            const hasVitestPlugin = server.config?.plugins?.some(p => p.name === "vitest") ?? false;
            if (!isVitest && !hasVitestPlugin && tsconfigPath) {
                const activeSession = ensureSession();
                watchManager = new WatchManager({
                    tsconfigPath,
                    hostWatcher: server.watcher,
                    onEvent(event) {
                        void revisionController?.notifyChange(event);
                    },
                    onCoverageError(err) {
                        lastCoverageError = new Error(
                            `neoscript watch coverage failed (${err.path}: ${err.reason}). Outputs are not current.`,
                        );
                        invalidateBrowserModules();
                        server.ws.send({
                            type: "error",
                            err: {
                                message: lastCoverageError.message,
                                stack: "",
                            },
                        });
                    },
                    onCoverageRecovered() {
                        lastCoverageError = undefined;
                    },
                });
                revisionController = new RevisionController({
                    tsconfigPath,
                    session: activeSession,
                    watchManager,
                    onRevisionChanged() {
                        revisionCache.clear();
                        if (!initialRefreshDone) {
                            initialRefreshDone = true;
                            return;
                        }
                        if (lastCoverageError) {
                            return;
                        }
                        invalidateBrowserModules();
                        server.ws.send({ type: "full-reload" });
                    },
                });
                // Start watch discovery even if the first transform fails.
                void revisionController.start();
            }
            server.httpServer?.once("close", () => {
                void closeSession();
            });
        },
        hotUpdate(ctx) {
            if (this?.environment && this.environment.name !== "client") {
                return undefined;
            }
            if (isVitest || !revisionController) {
                return undefined;
            }
            const normFile = normalizePath(ctx.file);
            const kind: WatchEventKind = ctx.type === "create" ? "create" : ctx.type === "delete" ? "delete" : "change";
            if (
                recordedFilePaths.has(normFile) ||
                revisionController.currentInputSet.matches(normFile, kind)
            ) {
                if (!watchManager?.hasObservedCurrentState(normFile)) {
                    void revisionController.notifyChange({ path: normFile, kind });
                }
                return [];
            }
            return undefined;
        },
        async buildEnd(error) {
            if (error && !isServe && !isWatchBuild && !isVitest) {
                await closeSession();
            }
        },
        async closeBundle() {
            if (!isWatchBuild && !isVitest) {
                await closeSession();
            }
        },
        async closeWatcher() {
            await closeSession();
        },
        applyToEnvironment(environment) {
            // Note: Vitest calls configureVitest after Vite resolves environment plugins,
            // so allow "ssr" here and gate SSR transforms inside transform() using isVitest.
            return environment.name === "client" || environment.name === "ssr";
        },
        async transform(code, id, transformOptions) {
            if (!tsconfigPath) {
                return null;
            }
            // Exclude application SSR when not running inside Vitest.
            if (transformOptions?.ssr && !isVitest) {
                return null;
            }
            const filtered = filterModuleId(id);
            if (!filtered) {
                return null;
            }

            // Record every requested module variant (including ones that fail) so recovery reaches them.
            recordedModuleIds.add(filtered.originalId);
            recordedFilePaths.add(filtered.filePath);

            if (lastCoverageError) {
                this.error({
                    message: lastCoverageError.message,
                    id: filtered.filePath,
                    pluginCode: "NEOSCRIPT_WATCH_COVERAGE",
                });
            }

            const activeSession = ensureSession();
            const host = {
                warn: (message: string) => this.warn(message),
                error: (err: Parameters<typeof this.error>[0]): never => this.error(err),
            };

            const emitted = await transformModuleWithRetry({
                session: activeSession,
                revisionGuard: revisionController,
                tsconfigPath,
                filePath: filtered.filePath,
                code,
                host,
                revisionCache,
            });
            return {
                code: emitted.code,
                map: emitted.map,
            };
        },
    };
}
