import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";

const root = new URL("../", import.meta.url);
const source = (path) => readFile(new URL(path, root), "utf8");

test("OAuth profile completion and account onboarding remain separate, transactional flows", async () => {
  const [client, onboarding, service, types, oauthFinalize, onboardingFinalize, lifecycle] = await Promise.all([
    source("modules/auth/oauth-completion-client.tsx"),
    source("modules/auth/onboarding-client.tsx"),
    source("services/auth.service.ts"),
    source("types/auth.ts"),
    source("../api/internal/identity/usecase/oauth_durable_lifecycle.go"),
    source("../api/internal/identity/usecase/authentication.go"),
    source("../api/internal/onboarding/registration.go"),
  ]);

  assert.match(types, /interface OAuthLoginInspectionResponse/);
  assert.match(types, /onboarding_required:\s*boolean/);
  assert.match(types, /expires_at:\s*ISODateTime/);
  assert.match(types, /server_time:\s*ISODateTime/);
  assert.match(types, /type OAuthOnboardingRequest = ProfileSchemaEvidence/);
  assert.match(types, /onboarding\?:\s*OAuthOnboardingRequest/);
  assert.match(service, /inspectOAuthLogin/);
  assert.match(service, /body:\s*request/);
  assert.match(client, /useOnboardingProfileForm/);
  assert.match(client, /auth\.completeOAuth\(\{ onboarding \}, APP_ROUTES\.ONBOARDING\)/);
  assert.doesNotMatch(client, /createTraitOffer|TraitSelectionSection|SELECTED_TALENT_COUNT/);
  assert.match(onboarding, /cultivationService\.createTraitOffer\(userID, controller\.signal\)/);
  assert.match(onboarding, /TraitSelectionSection/);
  assert.match(onboarding, /SELECTED_TALENT_COUNT/);
  assert.match(onboarding, /offer_id:\s*offer\.id/);
  assert.match(onboarding, /offer_checksum:\s*offer\.offerChecksum/);
  assert.match(onboarding, /await auth\.completeOnboarding\(request\)/);
  assert.match(client, /result\.purpose === "link" && auth\.isLoading/);
  assert.match(client, /startedRef\.current/);
  assert.match(client, /await session\.revalidate\(\)/);
  assert.match(client, /APP_ROUTES\.ONBOARDING/);
  assert.doesNotMatch(client, /localStorage|sessionStorage/);

  assert.match(oauthFinalize, /oauthFinalizeFingerprint\(snapshot, req\)/);
  assert.match(oauthFinalize, /expectedRegistration && req\.Onboarding == nil/);
  assert.match(onboardingFinalize, /s\.registration\.Authorize\(/);
  assert.match(onboardingFinalize, /s\.registration\.Consume\(txCtx, authorized\)/);
  assert.match(onboardingFinalize, /s\.registration\.Provision\(txCtx, userID, authorized\)/);
  assert.doesNotMatch(lifecycle, /offer\.Talents\[0\]/);
});

test("OAuth onboarding keeps completion-ticket inspection and finalization separate", async () => {
  const [routes, service, client] = await Promise.all([
    source("constants/api/auth.ts"),
    source("services/auth.service.ts"),
    source("modules/auth/oauth-completion-client.tsx"),
  ]);

  assert.match(routes, /OAUTH_INSPECT_LOGIN:\s*"\/auth\/oauth\/login\/inspect"/);
  assert.match(service, /oauthLoginInspectionSchema/);
  assert.match(client, /OAUTH_ONBOARDING_RETRY/);
  assert.match(client, /role="alert"/);
  assert.match(client, /aria-live="polite"/);
});
