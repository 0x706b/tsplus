import { execFileSync } from "node:child_process";
import {
    mkdtempSync,
    readFileSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import {
    dirname,
    join,
    resolve,
} from "node:path";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
if (args.length !== 2 || args[0] !== "--compiler") {
    console.error("Usage: node tools/scripts/neoscript/source-observations.mjs --compiler /absolute/path/to/typescript.js");
    process.exit(1);
}
const compilerPath = resolve(args[1]);
const require = createRequire(import.meta.url);
const ts = require(compilerPath);
const fixtures = resolve(dirname(fileURLToPath(import.meta.url)), "../../../tsc/internal/neoscripttest/testdata");
const cases = ["ordinary", "pipeable-multiple-self", "lazy-rejected-overload", "lazy-selected-overload", "tailrec-bare-reference", "tailrec-deep"];
const temp = mkdtempSync(join(tmpdir(), "neoscript-source-"));
console.log(JSON.stringify({ compiler: compilerPath, version: ts.version }));
writeFileSync(join(temp, "tsplus.config.json"), JSON.stringify({ importMap: { "^(.*)\\.ts$": "$1" } }));
try {
    for (const name of cases) {
        const root = join(temp, name + ".ts");
        writeFileSync(root, readFileSync(join(fixtures, name + ".ts"), "utf8").replaceAll("neoscript/LazyArgument", "tsplus/LazyArgument"));
        const options = {
            target: ts.ScriptTarget.ES2020,
            module: ts.ModuleKind.CommonJS,
            strict: true,
            declaration: true,
            types: [],
            tsPlusEnabled: true,
            configFilePath: join(temp, "tsconfig.json"),
            tsPlusConfig: "tsplus.config.json",
        };
        const program = ts.createProgram([root], options);
        const diagnostics = ts.getPreEmitDiagnostics(program);
        const checker = program.getTypeChecker();
        let resultType;
        function visit(node) {
            if (ts.isVariableDeclaration(node) && node.name.getText() === "result") {
                resultType = checker.typeToString(checker.getTypeAtLocation(node));
            }
            ts.forEachChild(node, visit);
        }
        visit(program.getSourceFile(root));
        const emitted = program.emit();
        const observation = {
            name,
            diagnostics: [...diagnostics, ...emitted.diagnostics].map(d => ({
                code: d.code,
                message: ts.flattenDiagnosticMessageText(d.messageText, "\n"),
            })),
            resultType,
        };
        if (!emitted.emitSkipped) {
            try {
                observation.runtime = JSON.parse(execFileSync(process.execPath, [
                    "-e",
                    `const value = require(${JSON.stringify(root.replace(/\.ts$/, ".js"))}).result; console.log(JSON.stringify(Number.isNaN(value) ? { nonFinite: "NaN" } : value));`,
                ], { encoding: "utf8", timeout: 20000, stdio: ["ignore", "pipe", "pipe"] }));
            }
            catch (error) {
                observation.runtimeError = error.stderr?.toString() || error.message;
            }
            const consumerPath = join(temp, name + "-consumer.ts");
            writeFileSync(consumerPath, `import { result } from "./${name}.js";\nexport const value: ${name === "ordinary" ? "{ value: number }" : name.startsWith("lazy-") ? "string" : "number"} = result;\n`);
            // Remove the producer source so resolution can only consume its declaration.
            rmSync(root);
            const consumer = ts.createProgram([consumerPath], { ...options, noEmit: true });
            observation.declarationDiagnostics = ts.getPreEmitDiagnostics(consumer).map(d => d.code);
        }
        console.log(JSON.stringify(observation));
    }
}
finally {
    rmSync(temp, { recursive: true, force: true });
}
