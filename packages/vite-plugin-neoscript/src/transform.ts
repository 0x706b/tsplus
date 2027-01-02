import type {
    EmitOutput,
    Project,
} from "@typescript/typescript/async";
import {
    readFileSync,
    realpathSync,
} from "node:fs";
import {
    collectFileDiagnostics,
    collectRevisionDiagnostics,
    deduplicateDiagnostics,
    type DiagnosticHost,
    type DiagnosticProgram,
    reportDiagnostics,
    type RevisionDiagnostics,
} from "./diagnostics.js";
import {
    emitModule,
    type EmittedModule,
} from "./emit.js";
import {
    findProjectMember,
    formatNonMemberError,
} from "./project.js";
import type {
    CompilerSession,
    SnapshotLease,
} from "./session.js";

export interface TransformProgram extends DiagnosticProgram {
    getSourceFileNames(): Promise<readonly string[]>;
    getSourceFile(file: string): Promise<{ readonly text: string; } | undefined>;
    getJavaScriptEmit?(files: readonly string[]): Promise<EmitOutput>;
}

export interface TransformProject {
    readonly program: TransformProgram;
}

export interface RevisionDiagnosticsCache {
    get(revision: number, program: DiagnosticProgram, tsconfigPath: string): Promise<RevisionDiagnostics>;
    clear(): void;
}

export function createRevisionDiagnosticsCache(): RevisionDiagnosticsCache {
    let cachedRevision = -1;
    let cachedPromise: Promise<RevisionDiagnostics> | undefined;
    return {
        get(revision, program, tsconfigPath) {
            if (cachedRevision === revision && cachedPromise) {
                return cachedPromise;
            }
            cachedRevision = revision;
            const promise = collectRevisionDiagnostics(program, tsconfigPath);
            cachedPromise = promise;
            promise.catch(() => {
                if (cachedPromise === promise) {
                    cachedRevision = -1;
                    cachedPromise = undefined;
                }
            });
            return promise;
        },
        clear() {
            cachedRevision = -1;
            cachedPromise = undefined;
        },
    };
}

export interface PrepareTransformOptions<P extends TransformProject = Project<any>> {
    readonly session: CompilerSession<P>;
    readonly tsconfigPath: string;
    readonly filePath: string;
    readonly code: string;
    readonly host: DiagnosticHost;
    readonly revisionCache: RevisionDiagnosticsCache;
    readonly caseSensitive?: boolean;
    readonly readDiskFile?: (filePath: string) => string;
    readonly realpath?: (filePath: string) => string;
    readonly maxDiskRetries?: number;
    readonly initialLease?: SnapshotLease<P>;
    readonly allowNewerDiskCode?: boolean;
    readonly isKnownPriorSourceText?: (filePath: string, text: string) => boolean;
    readonly refreshFile?: (filePath: string, memberFileName: string) => Promise<SnapshotLease<P>>;
}

export interface PreparedTransform<P extends TransformProject = Project<any>> {
    readonly lease: SnapshotLease<P>;
    readonly sourceText: string;
    readonly caseSensitive: boolean;
    readonly memberFileName: string;
}

export async function prepareAndCheckModule<P extends TransformProject = Project<any>>(
    options: PrepareTransformOptions<P>,
): Promise<PreparedTransform<P>> {
    const readDiskFile = options.readDiskFile ?? ((p: string) => readFileSync(p, "utf8"));
    const realpath = options.realpath ?? realpathSync;
    const maxRetries = options.maxDiskRetries ?? 2;
    let initialLease = options.initialLease;

    for (let attempt = 0; attempt <= maxRetries; attempt++) {
        const lease = initialLease ?? await options.session.acquire();
        initialLease = undefined;
        const caseSensitive = options.caseSensitive ?? lease.caseSensitive;
        let shouldRetry = false;
        try {
            const program = lease.project.program;
            const sourceFileNames = await program.getSourceFileNames();
            const memberFileName = findProjectMember(options.filePath, sourceFileNames, caseSensitive, realpath);
            if (!memberFileName) {
                options.host.error({
                    message: formatNonMemberError(options.filePath, options.tsconfigPath),
                    id: options.filePath,
                    pluginCode: "NEOSCRIPT_NON_MEMBER",
                });
            }

            const sourceFile = await program.getSourceFile(memberFileName);
            if (!sourceFile) {
                options.host.error({
                    message: `Source file "${options.filePath}" could not be read from neoscript project "${options.tsconfigPath}".`,
                    id: options.filePath,
                    pluginCode: "NEOSCRIPT_MISSING_SOURCE",
                });
            }

            if (sourceFile.text !== options.code) {
                const allowNewerDiskCode = Boolean(
                    options.allowNewerDiskCode ||
                        options.isKnownPriorSourceText?.(options.filePath, options.code) ||
                        (memberFileName !== options.filePath && options.isKnownPriorSourceText?.(memberFileName, options.code)),
                );
                let diskText: string;
                try {
                    diskText = readDiskFile(options.filePath);
                }
                catch {
                    options.host.error({
                        message: `Plugin ordering error for "${options.filePath}": incoming code differs from the project snapshot and the physical file could not be read from disk.`,
                        id: options.filePath,
                        pluginCode: "NEOSCRIPT_ORDERING",
                    });
                }
                if (diskText === options.code && attempt < maxRetries) {
                    shouldRetry = true;
                    lease.release();
                    if (options.refreshFile) {
                        initialLease = await options.refreshFile(options.filePath, memberFileName);
                    }
                    else {
                        const updated = await options.session.update({
                            fileNotifications: { changed: [...new Set([options.filePath, memberFileName])] as any },
                        });
                        updated.release();
                    }
                    continue;
                }
                if (allowNewerDiskCode && diskText === sourceFile.text) {
                    // Retrying after a concurrent edit to this file: snapshot already matches disk.
                }
                else if (allowNewerDiskCode && diskText !== sourceFile.text && attempt < maxRetries) {
                    shouldRetry = true;
                    lease.release();
                    if (options.refreshFile) {
                        initialLease = await options.refreshFile(options.filePath, memberFileName);
                    }
                    else {
                        const updated = await options.session.update({
                            fileNotifications: { changed: [...new Set([options.filePath, memberFileName])] as any },
                        });
                        updated.release();
                    }
                    continue;
                }
                else if (diskText === options.code || (allowNewerDiskCode && diskText !== sourceFile.text)) {
                    options.host.error({
                        message: `Compiler snapshot for "${options.filePath}" remained stale after ${maxRetries} refresh attempts.`,
                        id: options.filePath,
                        pluginCode: "NEOSCRIPT_STALE_SNAPSHOT",
                    });
                }
                else if (diskText !== options.code) {
                    options.host.error({
                        message: `Plugin ordering error for "${options.filePath}": an earlier transform modified the TypeScript source before vite-plugin-neoscript. Move vite-plugin-neoscript before transforms that modify TypeScript.`,
                        id: options.filePath,
                        pluginCode: "NEOSCRIPT_ORDERING",
                    });
                }
            }

            const revisionDiags = await options.revisionCache.get(lease.revision, program, options.tsconfigPath);
            const fileDiags = await collectFileDiagnostics(program, memberFileName);
            const combined = deduplicateDiagnostics([...revisionDiags.diagnostics, ...fileDiags]);
            reportDiagnostics(combined, memberFileName, caseSensitive, options.host, revisionDiags.optionErrors);

            return {
                lease,
                sourceText: sourceFile.text,
                caseSensitive,
                memberFileName,
            };
        }
        catch (err) {
            if (!shouldRetry) {
                lease.release();
            }
            throw err;
        }
    }

    throw new Error(`Exceeded disk refresh retries for "${options.filePath}".`);
}

export interface TransformRevisionGuard<P extends TransformProject = Project<any>> {
    acquireCurrent(): Promise<{ readonly revision: number; readonly lease: SnapshotLease<P>; }>;
    isCurrent(revision: number): boolean;
    notifyChange?(
        event:
            | { readonly path: string; readonly kind: "create" | "change" | "delete"; }
            | ReadonlyArray<{ readonly path: string; readonly kind: "create" | "change" | "delete"; }>,
    ): Promise<void>;
    isKnownPriorSourceText?(filePath: string, text: string): boolean;
    markTransportReset?(): void;
}

export interface TransformModuleWithRetryOptions<P extends TransformProject = Project<any>> extends Omit<PrepareTransformOptions<P>, "initialLease" | "allowNewerDiskCode" | "isKnownPriorSourceText" | "refreshFile"> {
    readonly revisionGuard?: TransformRevisionGuard<P>;
    readonly maxAttempts?: number;
}

export async function transformModuleWithRetry<P extends TransformProject = Project<any>>(
    options: TransformModuleWithRetryOptions<P>,
): Promise<EmittedModule> {
    const maxAttempts = options.maxAttempts ?? 3;
    const revisionGuard = options.revisionGuard;
    let codeVerified = false;

    for (let attempt = 0; attempt < maxAttempts; attempt++) {
        let guardRev: number | undefined;
        let initialLease: SnapshotLease<P> | undefined;
        if (revisionGuard) {
            const current = await revisionGuard.acquireCurrent();
            guardRev = current.revision;
            initialLease = current.lease;
        }
        let activeLeaseApi = initialLease?.api;

        let prepared: PreparedTransform<P>;
        try {
            prepared = await prepareAndCheckModule({
                ...options,
                initialLease,
                allowNewerDiskCode: codeVerified,
                isKnownPriorSourceText: revisionGuard?.isKnownPriorSourceText
                    ? (fp, text) => revisionGuard.isKnownPriorSourceText!(fp, text)
                    : undefined,
                refreshFile: revisionGuard?.notifyChange
                    ? async (filePath, memberFileName) => {
                        const paths = [...new Set([filePath, memberFileName])];
                        await revisionGuard.notifyChange!(paths.map(path => ({ path, kind: "change" as const })));
                        const next = await revisionGuard.acquireCurrent();
                        guardRev = next.revision;
                        activeLeaseApi = next.lease.api;
                        return next.lease;
                    }
                    : undefined,
            });
        }
        catch (err) {
            if (await options.session.resetOnTransportError(err, activeLeaseApi)) {
                revisionGuard?.markTransportReset?.();
            }
            if (revisionGuard && guardRev !== undefined && !revisionGuard.isCurrent(guardRev) && attempt + 1 < maxAttempts) {
                continue;
            }
            throw err;
        }
        codeVerified = true;

        try {
            const emitted = await emitModule({
                filePath: options.filePath,
                sourceText: prepared.sourceText,
                emit: () => prepared.lease.project.program.getJavaScriptEmit!([prepared.memberFileName] as any),
                host: options.host,
                caseSensitive: prepared.caseSensitive,
                realpath: options.realpath ?? realpathSync,
            });
            if (revisionGuard && guardRev !== undefined && !revisionGuard.isCurrent(guardRev)) {
                if (attempt + 1 < maxAttempts) {
                    continue;
                }
                break;
            }
            return emitted;
        }
        catch (err) {
            if (await options.session.resetOnTransportError(err, prepared.lease.api)) {
                revisionGuard?.markTransportReset?.();
            }
            if (revisionGuard && guardRev !== undefined && !revisionGuard.isCurrent(guardRev) && attempt + 1 < maxAttempts) {
                continue;
            }
            throw err;
        }
        finally {
            prepared.lease.release();
        }
    }

    options.host.error({
        message: `Transform for "${options.filePath}" was repeatedly superseded by concurrent edits.`,
        id: options.filePath,
        pluginCode: "NEOSCRIPT_SUPERSEDED",
    });
}
