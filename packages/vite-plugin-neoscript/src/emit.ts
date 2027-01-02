import type {
    EmitOutput,
    EmitOutputFile,
} from "@typescript/typescript/async";
import path from "node:path";
import {
    type DiagnosticHost,
    reportDiagnostics,
} from "./diagnostics.js";
import { normalizePath } from "./filter.js";

export interface NormalizedSourceMap {
    version: 3;
    file?: string;
    sources: string[];
    sourcesContent?: (string | null)[];
    names: string[];
    mappings: string;
}

export interface EmittedModule {
    readonly code: string;
    readonly map: NormalizedSourceMap;
}

export interface EmitModuleOptions {
    readonly filePath: string;
    readonly sourceText: string;
    readonly emit: (files: readonly string[]) => Promise<EmitOutput>;
    readonly host: DiagnosticHost;
    readonly caseSensitive?: boolean;
    readonly realpath?: (p: string) => string;
}

const TRAILING_SOURCE_MAP_COMMENT = /(?:\r?\n)?\/\/# sourceMappingURL=[^\r\n]*\s*$/;

function toKey(filePath: string, caseSensitive: boolean): string {
    const normalized = normalizePath(filePath);
    return caseSensitive ? normalized : normalized.toLowerCase();
}

function isJsOutputKey(key: string): boolean {
    const lower = key.toLowerCase();
    return lower.endsWith(".js") || lower.endsWith(".mjs");
}

function stripJsCommentsAndLiterals(code: string): string {
    let out = "";
    let i = 0;
    const len = code.length;
    while (i < len) {
        const ch = code[i];
        const next = code[i + 1];
        if (ch === "/" && next === "/") {
            i += 2;
            while (i < len && code[i] !== "\n") {
                i++;
            }
            continue;
        }
        if (ch === "/" && next === "*") {
            i += 2;
            while (i < len && !(code[i] === "*" && code[i + 1] === "/")) {
                if (code[i] === "\n") {
                    out += "\n";
                }
                i++;
            }
            i += 2;
            continue;
        }
        if (ch === "'" || ch === '"' || ch === "`") {
            const quote = ch;
            const start = i;
            i++;
            while (i < len) {
                const c = code[i];
                if (c === "\\") {
                    if (code[i + 1] === "\n") {
                        out += "\n";
                    }
                    i += 2;
                    continue;
                }
                if (c === quote) {
                    i++;
                    break;
                }
                if (c === "\n") {
                    out += "\n";
                }
                i++;
            }
            if (quote !== "`") {
                const lit = code.slice(start, i);
                if (lit === '"__esModule"' || lit === "'__esModule'") {
                    out += lit;
                }
            }
            continue;
        }
        out += ch;
        i++;
    }
    return out;
}

function isLikelyCommonJs(code: string): boolean {
    const stripped = stripJsCommentsAndLiterals(code);
    return (
        /(?:^|\n)\s*Object\.defineProperty\(\s*exports\s*,\s*["']__esModule["']/.test(stripped) ||
        /(?:^|\n)\s*exports\.[A-Za-z_$][\w$]*\s*=/.test(stripped) ||
        /(?:^|\n)\s*module\.exports\s*=/.test(stripped)
    );
}

function isAbsolutePath(p: string): boolean {
    return path.posix.isAbsolute(p) || /^[A-Za-z]:\//.test(p);
}

function resolveAgainstBase(baseDir: string, rel: string): string {
    const drive = /^[A-Za-z]:\//.test(baseDir) ? baseDir.slice(0, 2) : "";
    return drive + path.posix.resolve(drive ? baseDir.slice(2) : baseDir, rel);
}

function resolveMapSource(source: string, mapDir: string, sourceRoot?: string): string {
    if (/^(?:[A-Za-z][A-Za-z0-9+.-]*:)?\/\//.test(source)) {
        return source;
    }
    const normRoot = sourceRoot ? normalizePath(sourceRoot) : undefined;
    const baseDir = normRoot
        ? isAbsolutePath(normRoot)
            ? path.posix.normalize(normRoot)
            : resolveAgainstBase(mapDir, normRoot)
        : mapDir;
    const normSource = normalizePath(source);
    if (isAbsolutePath(normSource)) {
        return path.posix.normalize(normSource);
    }
    return resolveAgainstBase(baseDir, normSource);
}

function normalizeSourceMap(
    rawMapText: string,
    mapKey: string,
    filePath: string,
    sourceText: string,
    caseSensitive: boolean,
    realpath?: (p: string) => string,
    host?: DiagnosticHost,
): NormalizedSourceMap {
    let parsed: unknown;
    try {
        parsed = JSON.parse(rawMapText);
    }
    catch (err) {
        const msg = `Malformed source map "${mapKey}" for "${filePath}": ${(err as Error).message}`;
        if (host) {
            host.error({ message: msg, id: filePath, pluginCode: "NEOSCRIPT_BAD_MAP" });
        }
        throw new Error(msg);
    }

    if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
        const msg = `Malformed source map "${mapKey}" for "${filePath}": expected a JSON object.`;
        if (host) {
            host.error({ message: msg, id: filePath, pluginCode: "NEOSCRIPT_BAD_MAP" });
        }
        throw new Error(msg);
    }

    const record = parsed as Record<string, unknown>;
    if (
        record.version !== 3 ||
        !Array.isArray(record.sources) ||
        !record.sources.every(s => typeof s === "string") ||
        typeof record.mappings !== "string"
    ) {
        const msg = `Malformed source map "${mapKey}" for "${filePath}": expected version 3 map with string sources and mappings.`;
        if (host) {
            host.error({ message: msg, id: filePath, pluginCode: "NEOSCRIPT_BAD_MAP" });
        }
        throw new Error(msg);
    }

    const targetKeys = new Set<string>([toKey(filePath, caseSensitive)]);
    if (realpath) {
        try {
            targetKeys.add(toKey(realpath(filePath), caseSensitive));
        }
        catch {
            // Logical path comparison still applies.
        }
    }

    const mapDir = path.posix.dirname(normalizePath(mapKey));
    const sourceRoot = typeof record.sourceRoot === "string" ? record.sourceRoot : undefined;
    const rawSources = record.sources as string[];
    const normalizedSources: string[] = [];
    const matchedIndices: number[] = [];

    for (let i = 0; i < rawSources.length; i++) {
        const resolved = resolveMapSource(rawSources[i], mapDir, sourceRoot);
        let resolvedReal: string | undefined;
        if (realpath) {
            try {
                resolvedReal = realpath(resolved);
            }
            catch {
                resolvedReal = undefined;
            }
        }
        if (
            targetKeys.has(toKey(resolved, caseSensitive)) ||
            (resolvedReal !== undefined && targetKeys.has(toKey(resolvedReal, caseSensitive)))
        ) {
            normalizedSources.push(normalizePath(filePath));
            matchedIndices.push(i);
        }
        else {
            normalizedSources.push(resolved);
        }
    }

    const names = Array.isArray(record.names) && record.names.every(n => typeof n === "string")
        ? [...(record.names as string[])]
        : [];

    let sourcesContent: (string | null)[] | undefined;
    if (Array.isArray(record.sourcesContent)) {
        sourcesContent = record.sourcesContent.map(c => (typeof c === "string" ? c : null));
    }
    if (matchedIndices.length === 1 && normalizedSources.length === 1) {
        if (!sourcesContent) {
            sourcesContent = [sourceText];
        }
        else if (sourcesContent[0] == null) {
            sourcesContent[0] = sourceText;
        }
    }

    const result: NormalizedSourceMap = {
        version: 3,
        sources: normalizedSources,
        names,
        mappings: record.mappings as string,
    };
    if (typeof record.file === "string") {
        result.file = record.file;
    }
    if (sourcesContent) {
        result.sourcesContent = sourcesContent;
    }
    return result;
}

export async function emitModule(options: EmitModuleOptions): Promise<EmittedModule> {
    const caseSensitive = options.caseSensitive ?? true;
    const output = await options.emit([options.filePath]);

    if (output.diagnostics.length > 0) {
        reportDiagnostics(output.diagnostics, options.filePath, caseSensitive, options.host);
    }

    if (output.emitSkipped) {
        options.host.error({
            message: `TypeScript compiler skipped JavaScript emit for "${options.filePath}".`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_EMIT_SKIPPED",
        });
    }

    const targetKeys = new Set<string>([toKey(options.filePath, caseSensitive)]);
    if (options.realpath) {
        try {
            targetKeys.add(toKey(options.realpath(options.filePath), caseSensitive));
        }
        catch {
            // Logical path comparison still applies.
        }
    }

    const entries = [...output.outputFiles.entries()] as Array<[string, EmitOutputFile]>;
    const jsEntries = entries.filter(([key]) => isJsOutputKey(key));

    const matchedBySource = jsEntries.filter(([, file]) => {
        if (!file.sourceFileName) {
            return false;
        }
        if (targetKeys.has(toKey(file.sourceFileName, caseSensitive))) {
            return true;
        }
        if (options.realpath) {
            try {
                return targetKeys.has(toKey(options.realpath(file.sourceFileName), caseSensitive));
            }
            catch {
                return false;
            }
        }
        return false;
    });

    let chosenJs: [string, EmitOutputFile];
    if (matchedBySource.length === 1) {
        chosenJs = matchedBySource[0];
    }
    else if (matchedBySource.length > 1) {
        options.host.error({
            message: `Ambiguous JavaScript emit outputs for "${options.filePath}": ${matchedBySource.map(([k]) => k).join(", ")}.`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_AMBIGUOUS_OUTPUT",
        });
    }
    else if (jsEntries.length === 1 && !jsEntries[0][1].sourceFileName) {
        chosenJs = jsEntries[0];
    }
    else if (jsEntries.length === 0) {
        options.host.error({
            message: `TypeScript compiler produced no JavaScript output for "${options.filePath}".`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_MISSING_OUTPUT",
        });
    }
    else {
        options.host.error({
            message: `Could not match a unique JavaScript output for "${options.filePath}" among: ${jsEntries.map(([k]) => k).join(", ")}.`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_AMBIGUOUS_OUTPUT",
        });
    }

    const [jsKey, jsFile] = chosenJs;
    const expectedMapKey = toKey(`${jsKey}.map`, caseSensitive);
    const mapEntry = entries.find(([key]) => toKey(key, caseSensitive) === expectedMapKey);
    if (!mapEntry) {
        options.host.error({
            message: `TypeScript compiler produced no source map "${jsKey}.map" for "${options.filePath}". Ensure "sourceMap": true and "inlineSourceMap": false.`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_MISSING_MAP",
        });
    }

    const rawCode = jsFile.text;
    const strippedCode = rawCode.replace(TRAILING_SOURCE_MAP_COMMENT, "");
    if (isLikelyCommonJs(strippedCode)) {
        options.host.error({
            message: `TypeScript compiler emitted CommonJS instead of ESM for "${options.filePath}". Configure "compilerOptions.module" for ESM output.`,
            id: options.filePath,
            pluginCode: "NEOSCRIPT_NON_ESM",
        });
    }

    const map = normalizeSourceMap(
        mapEntry[1].text,
        mapEntry[0],
        options.filePath,
        options.sourceText,
        caseSensitive,
        options.realpath,
        options.host,
    );

    return {
        code: strippedCode,
        map,
    };
}
