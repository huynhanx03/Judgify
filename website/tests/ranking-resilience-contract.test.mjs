import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const ROOT = process.cwd();

async function source(relativePath) {
  return readFile(path.join(ROOT, relativePath), "utf8");
}

test("daily ranking loads only the selected bounded board and cancels stale reads", async () => {
  const [page, service] = await Promise.all([
    source("modules/ranking/ranking-page.tsx"),
    source("services/ranking.service.ts"),
  ]);

  assert.match(page, /const BOARDS = \[/);
  assert.match(page, /id: 1,[\s\S]*id: 7,/);
  assert.match(page, /rankingService\.find\(board, signal\)/);
  assert.match(page, /new AbortController\(\)/);
  assert.match(page, /return \(\) => controller\.abort\(\)/);
  assert.doesNotMatch(page, /Promise\.all/);
  assert.doesNotMatch(page, /useCursorFeed|loadMore|next_cursor/);
  assert.match(service, /find\(board: RankingBoard, signal\?: AbortSignal\)/);
  assert.match(service, /method: "POST"/);
  assert.match(service, /body: \{ board \}/);
  assert.match(service, /auth: "none"/);
});

test("daily top-ten list exposes loading, empty, error, and retry states", async () => {
  const [page, list] = await Promise.all([
    source("modules/ranking/ranking-page.tsx"),
    source("modules/ranking/daily-ranking-list.tsx"),
  ]);

  assert.match(page, /loading=\{loading\}/);
  assert.match(page, /failed=\{failed\}/);
  assert.match(page, /onRetry=\{\(\) => void load\(\)\}/);
  assert.match(list, /items\.length === 0/);
  assert.match(list, /role="alert"/);
  assert.match(list, /role="status"/);
  assert.match(list, /items\.map/);
  assert.doesNotMatch(list, /loadMore|STALE_DATA/);
  assert.match(list, /t\("RANKING\.EMPTY_CULTIVATORS"\)/);
  assert.match(list, /t\("RANKING\.LOAD_ERROR_DESCRIPTION"\)/);
  assert.match(list, /t\("COMMON\.RETRY"\)/);
  assert.match(list, /aria-busy=\{loading\}/);
});

test("ranking uses the shared visual page lead and semantic color roles", async () => {
  const [page, header, lead] = await Promise.all([
    source("modules/ranking/ranking-page.tsx"),
    source("components/page-header.tsx"),
    source("components/public-page-lead.tsx"),
  ]);

  assert.match(page, /PublicPageLead/);
  assert.match(page, /eyebrow=\{t\("RANKING\.HERO_BADGE"\)\}/);
  assert.match(header, /text-primary/);
  assert.doesNotMatch(header, /text-(?:zinc|amber)-/);
  assert.match(lead, /ranking-page-lead-v1\.png/);
  assert.match(lead, /object-right/);
});
