"use client";

import { useEffect, useState } from "react";
import { Loader2, ShieldCheck } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { APP_ROUTES } from "@/constants/routes";
import { useAuth } from "@/contexts/auth-context";
import { useLocale } from "@/contexts/locale-context";
import type { MFAChallengeResponse, MFAProofMethod } from "@/types/auth";

const MAXIMUM_BROWSER_TIMEOUT_MILLISECONDS = 2_147_000_000;

export function MFAChallengeForm({
  challenge,
  destination = APP_ROUTES.ARENA,
  onBack,
}: {
  challenge: MFAChallengeResponse;
  destination?: string;
  onBack?: () => void;
}) {
  const { t } = useLocale();
  const { completeMFA } = useAuth();
  const [method, setMethod] = useState<MFAProofMethod>("totp");
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [expiredChallengeID, setExpiredChallengeID] = useState<string | null>(null);

  useEffect(() => {
    const expiresAt = Date.parse(challenge.expires_at);
    let timer: number | undefined;

    const checkExpiry = () => {
      const remaining = expiresAt - Date.now();
      if (!Number.isFinite(remaining) || remaining <= 0) {
        setExpiredChallengeID(challenge.challenge_id);
        return;
      }
      timer = window.setTimeout(
        checkExpiry,
        Math.min(remaining, MAXIMUM_BROWSER_TIMEOUT_MILLISECONDS),
      );
    };

    checkExpiry();
    return () => {
      if (timer !== undefined) window.clearTimeout(timer);
    };
  }, [challenge.challenge_id, challenge.expires_at]);

  async function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    if (expired) {
      setError(t("AUTH.MFA_EXPIRED"));
      return;
    }
    const valid = method === "totp" ? /^\d{6}$/.test(code) : /^[A-Fa-f0-9-]{35}$/.test(code);
    if (!valid) {
      setError(t("AUTH.MFA_ERROR"));
      return;
    }
    setIsSubmitting(true);
    try {
      await completeMFA(challenge, method, code, destination);
    } catch {
      setError(t("AUTH.MFA_ERROR"));
    } finally {
      setIsSubmitting(false);
    }
  }

  function selectMethod(next: MFAProofMethod) {
    setMethod(next);
    setCode("");
    setError(null);
  }

  const inputID = "mfa-verification-code";
  const expired =
    expiredChallengeID === challenge.challenge_id ||
    Date.parse(challenge.expires_at) <= Date.now();

  return (
    <section className="space-y-5" aria-labelledby="mfa-title">
      <div className="space-y-2 text-center">
        <div className="mx-auto flex size-12 items-center justify-center rounded-xl bg-primary/10 text-primary">
          <ShieldCheck className="size-6" aria-hidden="true" />
        </div>
        <h1 id="mfa-title" className="font-heading text-xl font-black tracking-wide text-primary uppercase">
          {t("AUTH.MFA_TITLE")}
        </h1>
        <p className="text-sm leading-6 text-muted-foreground">{t("AUTH.MFA_DESCRIPTION")}</p>
      </div>

      <div className="grid grid-cols-2 gap-2" role="group" aria-label={t("AUTH.MFA_TITLE")}>
        {([
          ["totp", t("AUTH.MFA_TOTP_METHOD")],
          ["recovery_code", t("AUTH.MFA_RECOVERY_METHOD")],
        ] as const).map(([value, label]) => (
          <Button
            key={value}
            type="button"
            variant={method === value ? "default" : "outline"}
            aria-pressed={method === value}
            disabled={isSubmitting}
            onClick={() => selectMethod(value)}
          >
            {label}
          </Button>
        ))}
      </div>

      <form onSubmit={handleSubmit} className="space-y-4" aria-busy={isSubmitting}>
        {error || expired ? (
          <p className="rounded-lg border border-destructive/20 bg-destructive/10 px-3 py-2 text-sm text-destructive" role="alert">
            {expired ? t("AUTH.MFA_EXPIRED") : error}
          </p>
        ) : null}
        <div className="space-y-2">
          <Label htmlFor={inputID}>{t("AUTH.MFA_CODE")}</Label>
          <Input
            id={inputID}
            type="text"
            inputMode={method === "totp" ? "numeric" : "text"}
            autoComplete="one-time-code"
            autoFocus
            value={code}
            onChange={(event) => setCode(event.target.value)}
            placeholder={method === "totp" ? t("AUTH.MFA_TOTP_PLACEHOLDER") : t("AUTH.MFA_RECOVERY_PLACEHOLDER")}
            maxLength={method === "totp" ? 6 : 35}
            pattern={method === "totp" ? "[0-9]{6}" : "[A-Fa-f0-9-]{35}"}
            disabled={isSubmitting || expired}
            required
            className="h-12 text-center font-mono text-lg tracking-[0.25em]"
          />
        </div>
        <Button type="submit" className="h-11 w-full" disabled={isSubmitting || expired || code.length === 0}>
          {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
          {isSubmitting ? t("AUTH.MFA_VERIFYING") : t("AUTH.MFA_VERIFY")}
        </Button>
      </form>

      {onBack ? (
        <Button type="button" variant="ghost" className="w-full" disabled={isSubmitting} onClick={onBack}>
          {t("AUTH.MFA_BACK_TO_LOGIN")}
        </Button>
      ) : null}
    </section>
  );
}
