#!/usr/bin/env node

import { spawn } from "node:child_process";
import { gzipSync } from "node:zlib";
import { mkdir, readFile, stat, writeFile } from "node:fs/promises";
import net from "node:net";
import path from "node:path";
import process from "node:process";

const ROOT = process.cwd();
const NEXT_ROOT = path.join(ROOT, ".next");
const SERVER = path.join(NEXT_ROOT, "standalone", "server.js");
const OUTPUT = path.join(ROOT, "test-results", "bundle-budget.json");
// Measured against the current stack. The framework floor alone — react-dom,
// the Next.js client runtime, the webpack runtime and main-app — is ~126 KB
// compressed, so this budget buys roughly 154 KB for product code. Lower it
// when a reduction lands; never raise it to absorb a regression.
const PUBLIC_ROUTE_BUDGET_BYTES = 280 * 1024;
const PUBLIC_ROUTES = [
  "/",
  "/about",
  "/arena",
  "/contest",
  "/materials",
  "/ranking",
  "/login",
  "/register",
  "/forgot-password",
];

async function freePort() {
  const listener = net.createServer();
  await new Promise((resolve, reject) => {
    listener.once("error", reject);
    listener.listen(0, "127.0.0.1", resolve);
  });
  const { port } = listener.address();
  await new Promise((resolve, reject) =>
    listener.close((error) => (error ? reject(error) : resolve())),
  );
  return port;
}

async function startServer() {
  await stat(SERVER).catch(() => {
    throw new Error("missing standalone production server; run the production build first");
  });
  const port = await freePort();
  const server = spawn(process.execPath, [SERVER], {
    cwd: ROOT,
    env: { ...process.env, HOSTNAME: "127.0.0.1", PORT: String(port) },
    stdio: "ignore",
  });
  const baseURL = `http://127.0.0.1:${port}`;
  for (let attempt = 0; attempt < 50; attempt += 1) {
    if (server.exitCode !== null) {
      throw new Error("standalone production server exited before starting");
    }
    try {
      const response = await fetch(baseURL, { signal: AbortSignal.timeout(1_000) });
      if (response.ok) return { server, baseURL };
    } catch {
      // The listener can take a moment to finish booting after spawn.
    }
    await new Promise((resolve) => setTimeout(resolve, 100));
  }
  server.kill("SIGTERM");
  throw new Error("standalone production server did not become ready");
}

function scriptAssets(html) {
  const assets = new Map();
  const tags = html.matchAll(/<(script|link)\b([^>]*)>/gi);
  for (const [, tag, attributes] of tags) {
    const source = attributes.match(
      tag.toLowerCase() === "script"
        ? /\bsrc="([^"]+)"/i
        : /\bhref="([^"]+)"/i,
    )?.[1];
    if (!source) continue;
    if (tag.toLowerCase() === "link" && !/\bas="script"/i.test(attributes)) continue;
    const url = new URL(source, "http://localhost");
    if (!url.pathname.startsWith("/_next/static/") || !url.pathname.endsWith(".js")) continue;
    const polyfill = /\bnomodule\b/i.test(attributes);
    assets.set(url.pathname, { file: url.pathname, polyfill });
  }
  return assets;
}

async function chunkSize(asset) {
  const file = path.join(NEXT_ROOT, asset.file.replace(/^\/_next\//, ""));
  const content = await readFile(file);
  return {
    file: asset.file,
    bytes: content.byteLength,
    gzipBytes: gzipSync(content, { level: 9 }).byteLength,
    polyfill: asset.polyfill,
  };
}

const { server, baseURL } = await startServer();
const results = [];
const failures = [];

try {
  for (const route of PUBLIC_ROUTES) {
    const response = await fetch(new URL(route, baseURL), {
      headers: { accept: "text/html" },
      signal: AbortSignal.timeout(10_000),
    });
    if (!response.ok) {
      failures.push(`${route}: production server returned HTTP ${response.status}`);
      continue;
    }
    const html = await response.text();
    const assets = scriptAssets(html);
    if (assets.size === 0) {
      failures.push(`${route}: production HTML references no JavaScript assets`);
      continue;
    }
    const sizes = await Promise.all([...assets.values()].map(chunkSize));
    const budgeted = sizes.filter((item) => !item.polyfill);
    const gzipBytes = budgeted.reduce((total, item) => total + item.gzipBytes, 0);
    const bytes = budgeted.reduce((total, item) => total + item.bytes, 0);
    const polyfillGzipBytes = sizes
      .filter((item) => item.polyfill)
      .reduce((total, item) => total + item.gzipBytes, 0);
    results.push({
      route,
      budgetBytes: PUBLIC_ROUTE_BUDGET_BYTES,
      bytes,
      gzipBytes,
      polyfillGzipBytes,
      legacyGzipBytes: gzipBytes + polyfillGzipBytes,
      chunks: sizes,
    });
    if (gzipBytes > PUBLIC_ROUTE_BUDGET_BYTES) {
      failures.push(
        `${route}: ${gzipBytes} compressed bytes exceeds ${PUBLIC_ROUTE_BUDGET_BYTES}`,
      );
    }
  }
} finally {
  server.kill("SIGTERM");
  await Promise.race([
    new Promise((resolve) => server.once("exit", resolve)),
    new Promise((resolve) => setTimeout(resolve, 1_000)),
  ]);
  if (server.exitCode === null) server.kill("SIGKILL");
}

const report = {
  version: 2,
  metric:
    "unique JavaScript assets referenced by production route HTML, compressed with gzip level 9; " +
    "nomodule polyfills are reported separately and excluded from the modern-browser budget",
  generatedAt: new Date().toISOString(),
  routes: results,
  failures,
};
await mkdir(path.dirname(OUTPUT), { recursive: true });
await writeFile(OUTPUT, `${JSON.stringify(report, null, 2)}\n`, { mode: 0o600 });

if (failures.length > 0) {
  console.error("Frontend bundle budget failed:\n");
  for (const failure of failures) console.error(`- ${failure}`);
  process.exit(1);
}
console.log(
  `Frontend bundle budget passed (${results.length} routes, ${PUBLIC_ROUTE_BUDGET_BYTES} bytes each).`,
);
