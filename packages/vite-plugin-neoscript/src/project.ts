import {
    type CompilerOptions,
    ModuleKind,
} from "@typescript/typescript/async";
import { normalizePath } from "./filter.js";

const COMPATIBLE_MODULES = new Set<ModuleKind>([
    ModuleKind.ES2015,
    ModuleKind.ES2020,
    ModuleKind.ES2022,
    ModuleKind.ESNext,
    ModuleKind.Node16,
    ModuleKind.Node18,
    ModuleKind.Node20,
    ModuleKind.NodeNext,
    ModuleKind.Preserve,
]);

function toPathKey(filePath: string, caseSensitive: boolean): string {
    const normalized = normalizePath(filePath);
    return caseSensitive ? normalized : normalized.toLowerCase();
}

export function findProjectMember(
    filePath: string,
    sourceFileNames: readonly string[],
    caseSensitive: boolean,
    realpath?: (p: string) => string,
): string | undefined {
    const byKey = new Map<string, string>();
    for (const name of sourceFileNames) {
        const key = toPathKey(name, caseSensitive);
        if (!byKey.has(key)) {
            byKey.set(key, name);
        }
    }

    const logicalHit = byKey.get(toPathKey(filePath, caseSensitive));
    if (logicalHit !== undefined) {
        return logicalHit;
    }

    if (!realpath) {
        return undefined;
    }

    let requestedRealKey: string;
    try {
        requestedRealKey = toPathKey(realpath(filePath), caseSensitive);
    }
    catch {
        return undefined;
    }
    const realHit = byKey.get(requestedRealKey);
    if (realHit !== undefined) {
        return realHit;
    }

    for (const name of sourceFileNames) {
        if (name.startsWith("bundled:///")) {
            continue;
        }
        try {
            if (toPathKey(realpath(name), caseSensitive) === requestedRealKey) {
                return name;
            }
        }
        catch {
            // Ignore missing/unresolvable entries; logical comparison still applies.
        }
    }
    return undefined;
}

export function isProjectMember(
    filePath: string,
    sourceFileNames: readonly string[],
    caseSensitive: boolean,
    realpath?: (p: string) => string,
): boolean {
    return findProjectMember(filePath, sourceFileNames, caseSensitive, realpath) !== undefined;
}

export function formatNonMemberError(filePath: string, tsconfigPath: string): string {
    return `Requested file "${filePath}" is not a member of neoscript project "${tsconfigPath}". Add it to the project's tsconfig or select the owning tsconfig.`;
}

export function validateProjectOptions(options: CompilerOptions, tsconfigPath: string): string[] {
    const errors: string[] = [];

    if (options.neoscriptEnabled === false) {
        errors.push(
            `Incompatible tsconfig "${tsconfigPath}": "neoscriptEnabled" is false. Enable "compilerOptions.neoscriptEnabled": true.`,
        );
    }

    if (options.noCheck === true) {
        errors.push(
            `Incompatible tsconfig "${tsconfigPath}": "noCheck" is true. Remove or set "compilerOptions.noCheck": false so semantic diagnostics remain enabled.`,
        );
    }

    if (options.module === undefined || !COMPATIBLE_MODULES.has(options.module)) {
        errors.push(
            `Incompatible tsconfig "${tsconfigPath}": "module" must emit ESM (for example "ESNext" or "Preserve").`,
        );
    }

    if (options.sourceMap !== true) {
        errors.push(
            `Incompatible tsconfig "${tsconfigPath}": "sourceMap" must be true for external source maps.`,
        );
    }

    if (options.inlineSourceMap === true) {
        errors.push(
            `Incompatible tsconfig "${tsconfigPath}": "inlineSourceMap" must be false so external source maps are emitted.`,
        );
    }

    return errors;
}
