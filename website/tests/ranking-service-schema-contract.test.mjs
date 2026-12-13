import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const ROOT = process.cwd();

async function source(relativePath) {
  return readFile(path.join(ROOT, relativePath), "utf8");
}

test("daily ranking validates one of seven boards and at most ten ordered entries", async () => {
  const service = await source("services/ranking.service.ts");
  const schema = await source("lib/cultivation/ranking-schema.ts");
  assert.match(service, /dailyRankingSchema/);
  assert.match(service, /RANKING_API\.FIND/);
  assert.match(schema, /minimum: 1, maximum: 7/);
  assert.match(schema, /maximum: 10/);
  assert.match(schema, /ranking\.items\.some/);
  assert.match(schema, /position !== index \+ 1/);
  assert.match(service, /auth:\s*["']none["']/);
  assert.match(service, /signal/);
  assert.match(service, /from ["']@\/lib\/api\/client["']/);
  assert.doesNotMatch(`${service}\n${schema}`, /cursor|rankingLimitSchema/);
});
