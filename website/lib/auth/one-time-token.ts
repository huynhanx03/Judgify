import { ONE_TIME_CREDENTIAL } from "@/constants/identity";
import { entityIDSchema } from "@/lib/api/contracts";
import type { EntityID } from "@/types/api";

interface OneTimeTokenBrowser {
  location: Pick<Location, "hash" | "href">;
  history: Pick<History, "state" | "replaceState">;
}

interface ConsumeOneTimeTokenOptions {
  browser?: OneTimeTokenBrowser;
  fragmentKey?: string;
  maximumLength?: number;
}

/**
 * Moves an opaque one-time credential from the URL fragment into caller-owned
 * memory and immediately removes every browser-visible copy of that key.
 */
export function consumeOneTimeTokenFragment({
  browser,
  fragmentKey = ONE_TIME_CREDENTIAL.FRAGMENT_KEY,
  maximumLength = ONE_TIME_CREDENTIAL.MAX_LENGTH,
}: ConsumeOneTimeTokenOptions = {}): string | null {
  const activeBrowser = browser ?? window;
  const fragmentParameters = new URLSearchParams(
    activeBrowser.location.hash.startsWith("#")
      ? activeBrowser.location.hash.slice(1)
      : activeBrowser.location.hash,
  );
  const credentials = fragmentParameters.getAll(fragmentKey);

  const sanitizedURL = new URL(activeBrowser.location.href);
  sanitizedURL.hash = "";
  sanitizedURL.searchParams.delete(fragmentKey);
  activeBrowser.history.replaceState(
    activeBrowser.history.state,
    "",
    `${sanitizedURL.pathname}${sanitizedURL.search}`,
  );

  return credentials.length === 1 && credentials[0].length > 0 && credentials[0].length <= maximumLength
    ? credentials[0]
    : null;
}

export type OneTimeProof =
  | { kind: "link"; token: string }
  | { kind: "email_code"; challengeID: EntityID };

/** Consumes one email proof and removes its whole fragment immediately. */
export function consumeOneTimeProofFragment({
  browser,
  maximumTokenLength = ONE_TIME_CREDENTIAL.MAX_LENGTH,
}: {
  browser?: OneTimeTokenBrowser;
  maximumTokenLength?: number;
} = {}): OneTimeProof | null {
  const activeBrowser = browser ?? window;
  const fragmentParameters = new URLSearchParams(
    activeBrowser.location.hash.startsWith("#")
      ? activeBrowser.location.hash.slice(1)
      : activeBrowser.location.hash,
  );
  const tokens = fragmentParameters.getAll(ONE_TIME_CREDENTIAL.FRAGMENT_KEY);
  const challengeIDs = fragmentParameters.getAll("challenge_id");

  const sanitizedURL = new URL(activeBrowser.location.href);
  sanitizedURL.hash = "";
  sanitizedURL.searchParams.delete(ONE_TIME_CREDENTIAL.FRAGMENT_KEY);
  sanitizedURL.searchParams.delete("challenge_id");
  activeBrowser.history.replaceState(
    activeBrowser.history.state,
    "",
    `${sanitizedURL.pathname}${sanitizedURL.search}`,
  );

  if (tokens.length === 1 && challengeIDs.length === 0) {
    const token = tokens[0];
    return token.length > 0 && token.length <= maximumTokenLength
      ? { kind: "link", token }
      : null;
  }
  if (challengeIDs.length === 1 && tokens.length === 0) {
    try {
      return { kind: "email_code", challengeID: entityIDSchema.parse(challengeIDs[0]) };
    } catch {
      return null;
    }
  }
  return null;
}

export type PasswordResetProof = OneTimeProof;

/** Consumes exactly one reset proof and removes the whole fragment immediately. */
export function consumePasswordResetProofFragment(
  options: {
    browser?: OneTimeTokenBrowser;
    maximumTokenLength?: number;
  } = {},
): PasswordResetProof | null {
  return consumeOneTimeProofFragment(options);
}
