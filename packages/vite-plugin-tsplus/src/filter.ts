import path from "node:path";

export interface FilteredModuleId {
    readonly filePath: string;
    readonly originalId: string;
}

const ALLOWED_CACHE_QUERY_KEYS = new Set(["t", "v"]);

export function normalizePath(filePath: string): string {
    return filePath.replace(/\\/g, "/");
}

export function resolveTsConfigPath(root: string, tsconfig?: string): string {
    const requested = tsconfig ?? "tsconfig.json";
    if (path.isAbsolute(requested)) {
        return normalizePath(path.resolve(requested));
    }
    return normalizePath(path.resolve(root, requested));
}

export function filterModuleId(id: string): FilteredModuleId | null {
    // Reject virtual IDs and fragment queries; Vite handles them separately.
    if (!id || id.startsWith("\0") || id.includes("#")) {
        return null;
    }

    const queryIndex = id.indexOf("?");
    let rawPath = id;
    if (queryIndex >= 0) {
        const queryString = id.slice(queryIndex + 1);
        const params = new URLSearchParams(queryString);
        let hasParam = false;
        for (const key of params.keys()) {
            hasParam = true;
            if (!ALLOWED_CACHE_QUERY_KEYS.has(key)) {
                return null;
            }
        }
        if (!hasParam) {
            return null;
        }
        rawPath = id.slice(0, queryIndex);
    }

    const normalized = normalizePath(rawPath);
    if (!path.posix.isAbsolute(normalized) && !/^[A-Za-z]:\//.test(normalized)) {
        return null;
    }

    const lower = normalized.toLowerCase();
    if (lower.includes("/node_modules/")) {
        return null;
    }

    if (lower.endsWith(".d.ts") || lower.endsWith(".d.mts") || lower.endsWith(".d.cts")) {
        return null;
    }

    if (!lower.endsWith(".ts")) {
        return null;
    }

    return {
        filePath: normalized,
        originalId: id,
    };
}
