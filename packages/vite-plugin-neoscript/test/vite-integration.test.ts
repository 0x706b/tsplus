import assert from "node:assert/strict";
import {
    cpSync,
    existsSync,
    mkdtempSync,
    readdirSync,
    readFileSync,
    realpathSync,
    rmSync,
    writeFileSync,
} from "node:fs";
import { createServer as createHttpServer } from "node:http";
import { tmpdir } from "node:os";
import {
    extname,
    join,
    resolve,
} from "node:path";
import {
    describe,
    test,
} from "node:test";
import { chromium } from "playwright";
import {
    build,
    createServer,
    type Plugin,
} from "vite";
import neoscript from "../dist/index.js";
import {
    BASIC_FIXTURE_DIR,
    EXPECTED_FIXTURE_RESULT,
} from "./helpers.ts";

function copyFixture(prefix: string): string {
    const dir = realpathSync(mkdtempSync(join(tmpdir(), prefix)));
    cpSync(BASIC_FIXTURE_DIR, dir, { recursive: true });
    return dir;
}

const MIME_TYPES: Record<string, string> = {
    ".html": "text/html; charset=utf-8",
    ".js": "text/javascript; charset=utf-8",
    ".mjs": "text/javascript; charset=utf-8",
    ".css": "text/css; charset=utf-8",
    ".map": "application/json; charset=utf-8",
    ".json": "application/json; charset=utf-8",
};

const VLQ_CHARS = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
const VLQ_DECODE = new Map<string, number>([...VLQ_CHARS].map((c, i) => [c, i]));

function decodeVlq(segment: string): number[] {
    const values: number[] = [];
    let index = 0;
    while (index < segment.length) {
        let result = 0;
        let shift = 0;
        let continuation = false;
        do {
            const digit = VLQ_DECODE.get(segment[index++]);
            if (digit === undefined) {
                throw new Error(`Invalid VLQ char in "${segment}"`);
            }
            continuation = (digit & 32) !== 0;
            result += (digit & 31) << shift;
            shift += 5;
        }
        while (continuation);
        const negative = (result & 1) === 1;
        values.push(negative ? -(result >> 1) : result >> 1);
    }
    return values;
}

interface DecodedMapping {
    genLine: number;
    genCol: number;
    sourceIndex: number;
    origLine: number;
    origCol: number;
}

function decodeMappings(mappings: string): DecodedMapping[] {
    const out: DecodedMapping[] = [];
    let sourceIndex = 0;
    let origLine = 0;
    let origCol = 0;
    const lines = mappings.split(";");
    for (let genLine = 0; genLine < lines.length; genLine++) {
        let genCol = 0;
        const line = lines[genLine];
        if (!line) {
            continue;
        }
        for (const seg of line.split(",")) {
            if (!seg) {
                continue;
            }
            const vals = decodeVlq(seg);
            genCol += vals[0];
            if (vals.length >= 4) {
                sourceIndex += vals[1];
                origLine += vals[2];
                origCol += vals[3];
                out.push({
                    genLine: genLine + 1,
                    genCol,
                    sourceIndex,
                    origLine: origLine + 1,
                    origCol,
                });
            }
        }
    }
    return out;
}

async function readBrowserResult(url: string): Promise<unknown> {
    const executablePath = process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH || undefined;
    const browser = await chromium.launch({ executablePath });
    try {
        const page = await browser.newPage();
        const errors: string[] = [];
        page.on("pageerror", err => errors.push(err.message));
        page.on("console", msg => {
            if (msg.type() === "error") {
                errors.push(msg.text());
            }
        });
        await page.goto(url, { waitUntil: "networkidle" });
        await page.waitForFunction(() => "__NEOSCRIPT_RESULT__" in globalThis, null, { timeout: 10000 });
        assert.deepEqual(errors, [], `unexpected browser errors: ${errors.join("\n")}`);
        return await page.evaluate(() => (globalThis as Record<string, unknown>).__NEOSCRIPT_RESULT__);
    }
    finally {
        await browser.close();
    }
}

describe("Vite dev, build, browser execution, and source map trace", () => {
    test("serves fixture in Vite dev server and executes in browser with generated imports", async t => {
        const dir = copyFixture("vite-plugin-neoscript-dev-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const server = await createServer({
            root: dir,
            configFile: false,
            plugins: [neoscript()],
            server: { port: 0, host: "127.0.0.1" },
            logLevel: "silent",
        });
        t.after(() => server.close());
        await server.listen();
        const address = server.httpServer?.address();
        assert.ok(address && typeof address === "object");
        const url = `http://127.0.0.1:${address.port}/`;

        const result = await readBrowserResult(url);
        assert.deepEqual(result, EXPECTED_FIXTURE_RESULT);
    });

    test("builds fixture for production, executes in browser, and traces rewritten expressions through a downstream transform map", async t => {
        const dir = copyFixture("vite-plugin-neoscript-build-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));

        const bannerPlugin: Plugin = {
            name: "test-downstream-banner",
            transform(code, id) {
                if (!id.endsWith("/src/consumer.ts")) {
                    return null;
                }
                const lineCount = code.split("\n").length;
                const prefix = "// downstream banner line 1\n// downstream banner line 2\n";
                const mappings = ";;" + Array.from({ length: lineCount }, (_, i) => (i === 0 ? "AAAA" : "AACA")).join(";");
                return {
                    code: prefix + code,
                    map: {
                        version: 3,
                        sources: [id],
                        sourcesContent: [code],
                        names: [],
                        mappings,
                    },
                };
            },
        };

        await build({
            root: dir,
            configFile: false,
            plugins: [neoscript(), bannerPlugin],
            build: {
                sourcemap: true,
                outDir: "dist",
                minify: false,
            },
            logLevel: "silent",
        });

        // Serve dist and execute in Playwright Chromium.
        const distDir = join(dir, "dist");
        const httpServer = createHttpServer((req, res) => {
            const reqPath = (req.url ?? "/").split("?")[0];
            const rel = reqPath === "/" ? "index.html" : reqPath.replace(/^\/+/, "");
            const filePath = resolve(distDir, rel);
            if (!filePath.startsWith(distDir) || !existsSync(filePath)) {
                res.statusCode = 404;
                res.end("Not found");
                return;
            }
            res.setHeader("Content-Type", MIME_TYPES[extname(filePath)] ?? "application/octet-stream");
            res.end(readFileSync(filePath));
        });
        await new Promise<void>(resolveListen => httpServer.listen(0, "127.0.0.1", resolveListen));
        t.after(() => new Promise<void>(resolveClose => httpServer.close(() => resolveClose())));
        const addr = httpServer.address();
        assert.ok(addr && typeof addr === "object");

        const result = await readBrowserResult(`http://127.0.0.1:${addr.port}/`);
        assert.deepEqual(result, EXPECTED_FIXTURE_RESULT);

        // Trace rewritten fluent call (add() in bundle back to original line in src/consumer.ts).
        const assetsDir = join(distDir, "assets");
        const jsFile = readdirSync(assetsDir).find(f => f.endsWith(".js"));
        assert.ok(jsFile, "expected built JS bundle in dist/assets");
        const jsText = readFileSync(join(assetsDir, jsFile), "utf8");
        const mapText = readFileSync(join(assetsDir, `${jsFile}.map`), "utf8");
        const map = JSON.parse(mapText) as { version: number; sources: string[]; mappings: string; };
        assert.equal(map.version, 3);

        const consumerSource = readFileSync(join(dir, "src", "consumer.ts"), "utf8");
        const expectedOrigLine = consumerSource.split("\n").findIndex(l => l.includes("a.add(3)")) + 1;
        assert.ok(expectedOrigLine > 0, "expected a.add(3) in consumer.ts");

        const jsLines = jsText.split("\n");
        const genLineIndex = jsLines.findIndex(l => l.includes("add(a, 3)") || l.includes("add(a,3)"));
        assert.ok(genLineIndex >= 0, `expected rewritten add(a, 3) call in bundle:\n${jsText}`);
        const genLine = genLineIndex + 1;

        const decoded = decodeMappings(map.mappings);
        const matches = decoded.filter(m => m.genLine === genLine && map.sources[m.sourceIndex]?.includes("consumer.ts"));
        assert.ok(
            matches.some(m => m.origLine === expectedOrigLine),
            `expected bundle line ${genLine} to map to consumer.ts:${expectedOrigLine}, got matches=${JSON.stringify(matches)} sources=${JSON.stringify(map.sources)}`,
        );
    });

    test("fails build when generated import cannot be resolved", async t => {
        const dir = copyFixture("vite-plugin-neoscript-bad-import-");
        t.after(() => rmSync(dir, { recursive: true, force: true }));
        writeFileSync(
            join(dir, "neoscript.config.json"),
            JSON.stringify({
                importMap: {
                    ".*[/\\\\]src[/\\\\]providers\\.ts$": "#app/does-not-exist",
                    ".*[/\\\\]src[/\\\\](.+)\\.ts$": "#app/$1",
                },
            }),
        );

        await assert.rejects(
            () =>
                build({
                    root: dir,
                    configFile: false,
                    plugins: [neoscript()],
                    build: { sourcemap: true, outDir: "dist", minify: false },
                    logLevel: "silent",
                }),
            /does-not-exist|resolve|import/i,
        );
    });
});
