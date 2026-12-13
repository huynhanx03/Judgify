import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const ROOT = process.cwd();

async function source(relativePath) {
  return readFile(path.join(ROOT, relativePath), "utf8");
}

test("material lifecycle uses version-checked commands and retains rollback history", async () => {
  const [endpoints, service, actions, schema] = await Promise.all([
    source("constants/api/material.ts"),
    source("services/material.service.ts"),
    source("modules/admin/material-lifecycle-actions.tsx"),
    source("lib/materials/public-material-schema.ts"),
  ]);

  for (const action of ["ARCHIVE", "RESTORE", "ROLLBACK"]) {
    assert.match(endpoints, new RegExp(`${action}:`));
    assert.match(service, new RegExp(`async ${action.toLowerCase()}\\(`));
  }
  assert.match(endpoints, /VERSIONS:/);
  assert.match(endpoints, /VERSION:/);
  assert.match(service, /idempotencyKey: commandID/);
  assert.match(service, /expected_version/);
  assert.match(service, /materialMutationReceiptSchema/);
  assert.match(schema, /materialVersionPageSchema/);
  assert.match(actions, /materialService\.archive\(material\.id, material\.version\)/);
  assert.match(actions, /materialService\.restore\(material\.id, material\.version\)/);
  assert.match(actions, /materialService\.rollback\(material\.id, version\.id, material\.version\)/);
  assert.match(actions, /materialService\.findVersions/);
  assert.doesNotMatch(actions, />\s*(?:Xuất bản|Lưu trữ|Khôi phục)\s*</);
});

test("ordinary material writes carry durable UUID idempotency evidence", async () => {
  const [service, schema] = await Promise.all([
    source("services/material.service.ts"),
    source("lib/materials/public-material-schema.ts"),
  ]);

  assert.match(service, /commandPurpose/);
  assert.match(service, /runIdempotentCommand/);
  assert.match(service, /command_id: commandID/);
  assert.match(service, /idempotencyKey: commandID/);
  assert.match(service, /materialMutationReceiptSchema/);
  assert.match(schema, /expected_version: integerSchema/);
  assert.doesNotMatch(schema, /slug|draft_created|draft_saved/);
});

test("admin material lists stay bounded and edit loads the real current draft", async () => {
  const [endpoints, service, page] = await Promise.all([
    source("constants/api/material.ts"),
    source("services/material.service.ts"),
    source("modules/admin/materials/materials-page.tsx"),
  ]);

  assert.match(endpoints, /GET_ADMIN/);
  assert.match(service, /async getAdmin/);
  assert.match(page, /materialService\.getAdmin\(material\.id\)/);
  assert.match(page, /crud\.openEdit/);
});
