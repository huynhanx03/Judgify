import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import test from "node:test";

const ROOT = process.cwd();

async function source(relativePath) {
  return readFile(path.join(ROOT, relativePath), "utf8");
}

test("registration completes before an account-owned trait offer is issued", async () => {
  const [flow, onboarding, section, parser, rules, authTypes, cultivationTypes, cultivationService] = await Promise.all([
    source("modules/auth/RegisterFlow.tsx"),
    source("modules/auth/onboarding-client.tsx"),
    source("modules/auth/sections/trait-selection-section.tsx"),
    source("lib/auth/registration-trait-offer.ts"),
    source("constants/registration.ts"),
    source("types/auth.ts"),
    source("types/cultivation.ts"),
    source("services/cultivation.service.ts"),
  ]);

  assert.match(authTypes, /offer_id:\s*EntityID/);
  assert.match(authTypes, /catalog_checksum:\s*string/);
  assert.match(authTypes, /offer_checksum:\s*string/);
  assert.match(cultivationTypes, /interface TraitOfferResponse/);
  assert.match(cultivationTypes, /expires_at:\s*ISODateTime/);
  assert.match(cultivationTypes, /server_time:\s*ISODateTime/);
  assert.match(rules, /OFFERED_TALENT_COUNT:\s*6/);
  assert.match(rules, /SELECTED_TALENT_COUNT:\s*3/);
  assert.match(parser, /new Set\(response\.talents\.map\(\(trait\) => trait\.id\)\)/);
  assert.match(parser, /trait\.type !== "talent"/);
  assert.match(parser, /response\.root_bone\.type !== "root_bone"/);
  assert.match(parser, /serverExpiresAtEpochMs - serverTimeEpochMs/);
  assert.match(flow, /register\([\s\S]*APP_ROUTES\.ONBOARDING/);
  assert.doesNotMatch(flow, /createTraitOffer|setTraitOffer|offer_id/);
  assert.match(onboarding, /cultivationService\.createTraitOffer\(userID, controller\.signal\)/);
  assert.match(onboarding, /setOffer\(nextOffer\)/);
  assert.match(onboarding, /offer_id:\s*offer\.id/);
  assert.match(onboarding, /offer_checksum:\s*offer\.offerChecksum/);
  assert.match(onboarding, /REGISTRATION_TRAIT_RULES\.SELECTED_TALENT_COUNT/);
  assert.match(section, /REGISTRATION_TRAIT_RULES\.SELECTED_TALENT_COUNT/);
  assert.match(onboarding, /offer\?\.talents\.some\(\(talent\) => talent\.id === id\)/);
  assert.match(onboarding, /offerRequestRef\.current/);
  assert.match(onboarding, /offerAbortRef/);
  assert.doesNotMatch(onboarding, /hasAutoRolled|rollTraits\(\);\s*\}\s*,/);
  assert.doesNotMatch(`${flow}\n${onboarding}\n${parser}`, /(?:localStorage|sessionStorage|document\.cookie)/);
  assert.match(cultivationService, /api<TraitOfferResponse, never>\(ONBOARDING_TRAIT_API\.CREATE_OFFER/);
  assert.match(cultivationService, /method: "POST"/);
  assert.match(cultivationService, /auth: "none"/);
  assert.match(cultivationService, /idempotencyKey/);
  assert.match(cultivationService, /schema: traitOfferSchema/);
});
