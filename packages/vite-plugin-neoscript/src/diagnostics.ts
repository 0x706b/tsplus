import {
    type CompilerOptions,
    type Diagnostic,
    DiagnosticCategory,
    flattenDiagnosticMessage,
    sortAndDeduplicateDiagnostics,
} from "@typescript/typescript/async";
import { normalizePath } from "./filter.js";
import { validateProjectOptions } from "./project.js";

export interface DiagnosticHost {
    warn(message: string): void;
    error(err: DiagnosticError | string): never;
}

export interface DiagnosticLocation {
    readonly file: string;
    readonly line: number;
    readonly column: number;
}

export interface DiagnosticError {
    readonly message: string;
    readonly id?: string;
    readonly loc?: DiagnosticLocation;
    readonly pluginCode?: string;
}

export interface DiagnosticProgram {
    getCompilerOptions(): CompilerOptions;
    getConfigFileParsingDiagnostics(): Promise<readonly Diagnostic[]>;
    getProgramDiagnostics(): Promise<readonly Diagnostic[]>;
    getSyntacticDiagnostics(file?: string): Promise<readonly Diagnostic[]>;
    getJavaScriptEmitDiagnostics(file: string): Promise<readonly Diagnostic[]>;
}

function sameFile(a: string, b: string, caseSensitive: boolean): boolean {
    const na = normalizePath(a);
    const nb = normalizePath(b);
    return caseSensitive ? na === nb : na.toLowerCase() === nb.toLowerCase();
}

export function formatDiagnosticCode(diag: Diagnostic): string {
    return `${diag.source || "TS"}${diag.code}`;
}

export function formatDiagnosticMessage(
    diag: Diagnostic,
    requestedFile?: string,
    caseSensitive = true,
): string {
    const code = formatDiagnosticCode(diag);
    const text = flattenDiagnosticMessage(diag, "\n");
    const loc = getRawLocation(diag);
    if (diag.fileName && (!requestedFile || !sameFile(diag.fileName, requestedFile, caseSensitive))) {
        const suffix = loc ? `:${loc.line}:${loc.column}` : "";
        return `${normalizePath(diag.fileName)}${suffix}: ${code}: ${text}`;
    }
    return `${code}: ${text}`;
}

function getRawLocation(diag: Diagnostic): { line: number; column: number; } | undefined {
    if (!diag.startPosition) {
        return undefined;
    }
    return {
        line: diag.startPosition.line + 1,
        column: diag.startPosition.character,
    };
}

export function getDiagnosticLocation(
    diag: Diagnostic,
    requestedFile: string,
    caseSensitive: boolean,
): DiagnosticLocation | undefined {
    if (!diag.fileName || !sameFile(diag.fileName, requestedFile, caseSensitive)) {
        return undefined;
    }
    const raw = getRawLocation(diag);
    if (!raw) {
        return undefined;
    }
    return {
        file: normalizePath(diag.fileName),
        line: raw.line,
        column: raw.column,
    };
}

export function deduplicateDiagnostics(diags: readonly Diagnostic[]): Diagnostic[] {
    const sorted = sortAndDeduplicateDiagnostics(diags);
    const seen = new Set<string>();
    const result: Diagnostic[] = [];
    for (const d of sorted) {
        const key = `${d.fileName ?? ""}\0${d.pos}\0${d.end}\0${d.code}\0${d.category}\0${d.source ?? ""}\0${flattenDiagnosticMessage(d, "\n")}`;
        if (seen.has(key)) {
            continue;
        }
        seen.add(key);
        result.push(d);
    }
    return result;
}

export interface RevisionDiagnostics {
    readonly optionErrors: readonly string[];
    readonly diagnostics: readonly Diagnostic[];
}

export async function collectRevisionDiagnostics(
    program: DiagnosticProgram,
    tsconfigPath: string,
): Promise<RevisionDiagnostics> {
    const optionErrors = validateProjectOptions(program.getCompilerOptions(), tsconfigPath);
    const [configDiags, programDiags] = await Promise.all([
        program.getConfigFileParsingDiagnostics(),
        program.getProgramDiagnostics(),
    ]);
    return {
        optionErrors,
        diagnostics: deduplicateDiagnostics([...configDiags, ...programDiags]),
    };
}

export async function collectFileDiagnostics(
    program: DiagnosticProgram,
    filePath: string,
): Promise<Diagnostic[]> {
    const [syntactic, jsEmit] = await Promise.all([
        program.getSyntacticDiagnostics(filePath),
        program.getJavaScriptEmitDiagnostics(filePath),
    ]);
    return deduplicateDiagnostics([...syntactic, ...jsEmit]);
}

export function reportDiagnostics(
    diags: readonly Diagnostic[],
    requestedFile: string,
    caseSensitive: boolean,
    host: DiagnosticHost,
    optionErrors: readonly string[] = [],
): void {
    const warnings: Diagnostic[] = [];
    const errors: Diagnostic[] = [];

    for (const diag of diags) {
        if (diag.category === DiagnosticCategory.Warning) {
            warnings.push(diag);
        }
        else if (diag.category === DiagnosticCategory.Error) {
            errors.push(diag);
        }
    }

    for (const warning of warnings) {
        host.warn(formatDiagnosticMessage(warning, requestedFile, caseSensitive));
    }

    if (optionErrors.length > 0) {
        const extra = errors.map(e => formatDiagnosticMessage(e, requestedFile, caseSensitive));
        host.error({
            message: [...optionErrors, ...extra].join("\n"),
            id: requestedFile,
            pluginCode: "NEOSCRIPT_CONFIG",
        });
    }

    if (errors.length > 0) {
        const primary = errors[0];
        const loc = getDiagnosticLocation(primary, requestedFile, caseSensitive);
        const message = errors.map(e => formatDiagnosticMessage(e, requestedFile, caseSensitive)).join("\n");
        host.error({
            message,
            id: requestedFile,
            loc,
            pluginCode: formatDiagnosticCode(primary),
        });
    }
}
