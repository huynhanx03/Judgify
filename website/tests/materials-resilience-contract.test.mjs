import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const ROOT = process.cwd();

async function source(relativePath) {
  return readFile(path.join(ROOT, relativePath), "utf8");
}

test("material tag and difficulty filters load independently from article discovery", async () => {
  const page = await source("modules/materials/materials-page.tsx");

  assert.match(page, /tagsResource = useRetryableResource<Tag\[\]>/);
  assert.match(
    page,
    /difficultiesResource = useRetryableResource<DifficultyResponse\[\]>/,
  );
  assert.match(
    page,
    /tagsResource\.data\.length > 0 \? \(/,
  );
  assert.match(
    page,
    /difficultiesResource\.status !== "error" \|\| difficultiesResource\.data\.length > 0/,
  );
  assert.match(page, /available=\{difficultiesResource\.status !== "error" \|\| difficultiesResource\.data\.length > 0\}/);
  assert.doesNotMatch(page, /onRetry=\{difficultiesResource\.retry\}/);
  assert.doesNotMatch(page, /categoryResource|MaterialCategory/);
  assert.match(page, /onRetry=\{feed\.reload\}/);
  assert.doesNotMatch(page, /Promise\.all\(/);
  assert.doesNotMatch(page, /filterCatalogResource/);
});

test("material detail uses canonical routing without inventing a browser identity", async () => {
  const [page, service] = await Promise.all([
    source("modules/materials/material-detail-page.tsx"),
    source("services/material.service.ts"),
  ]);

  assert.match(page, /materialService\.getPublic\(id, signal\)/);
  assert.match(page, /recordView\(material\.id, controller\.signal\)/);
  assert.match(service, /MATERIAL_API\.GET\(entityIDSchema\.parse\(id\)\)/);
  assert.doesNotMatch(page, /(?:localStorage|sessionStorage|viewerIdentity)/);
  assert.match(service, /api<\{ counted: boolean \}, never>/);
  assert.doesNotMatch(service, /viewer_token/);
});
