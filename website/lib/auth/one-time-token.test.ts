import { describe, expect, it } from "vitest";
import {
  consumePasswordResetProofFragment,
  type PasswordResetProof,
} from "@/lib/auth/one-time-token";

const VALID_CHALLENGE_ID = "0192d3e4-1234-7abc-8def-0123456789ab";

function fakeBrowser(hash: string) {
  const replaced: string[] = [];
  const browser = {
    location: {
      hash,
      href: `https://judgify.test/reset-password?theme=dark${hash}`,
    },
    history: {
      state: { navigation: 1 },
      replaceState(_state: unknown, _title: string, url: string) {
        replaced.push(url);
      },
    },
  };
  return { browser, replaced };
}

describe("password reset proof fragment", () => {
  it("keeps existing one-time links working and removes the token from the URL", () => {
    const { browser, replaced } = fakeBrowser("#token=opaque-reset-proof");

    const proof: PasswordResetProof | null = consumePasswordResetProofFragment({ browser });

    expect(proof).toEqual({ kind: "link", token: "opaque-reset-proof" });
    expect(replaced).toEqual(["/reset-password?theme=dark"]);
  });

  it("accepts the opaque email-code challenge ID without putting the code in the URL", () => {
    const { browser, replaced } = fakeBrowser(`#challenge_id=${VALID_CHALLENGE_ID}`);

    const proof = consumePasswordResetProofFragment({ browser });

    expect(proof).toEqual({ kind: "email_code", challengeID: VALID_CHALLENGE_ID });
    expect(replaced).toEqual(["/reset-password?theme=dark"]);
  });

  it("rejects ambiguous, repeated, and malformed proofs after sanitizing the URL", () => {
    const cases = [
      `#token=opaque&challenge_id=${VALID_CHALLENGE_ID}`,
      "#token=first&token=second",
      "#challenge_id=not-a-uuid",
    ];

    for (const fragment of cases) {
      const { browser, replaced } = fakeBrowser(fragment);
      expect(consumePasswordResetProofFragment({ browser })).toBeNull();
      expect(replaced).toEqual(["/reset-password?theme=dark"]);
    }
  });
});
