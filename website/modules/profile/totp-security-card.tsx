"use client";

import { useState } from "react";
import Image from "next/image";
import { Copy, Loader2, ShieldCheck } from "lucide-react";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useLocale } from "@/contexts/locale-context";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { ApiError } from "@/lib/api/error";
import { authService } from "@/services/auth.service";
import type { MFAProofMethod, TOTPStatusResponse } from "@/types/auth";

type TOTPSetup = Awaited<ReturnType<typeof authService.setupTOTP>>;

const EMPTY_STATUS: TOTPStatusResponse = {
  enabled: false,
  recovery_codes_remaining: 0,
};

export function TOTPSecurityCard() {
  const { t } = useLocale();
  const [setup, setSetup] = useState<TOTPSetup | null>(null);
  const [recoveryCodes, setRecoveryCodes] = useState<string[] | null>(null);
  const [showDisable, setShowDisable] = useState(false);
  const [code, setCode] = useState("");
  const [method, setMethod] = useState<MFAProofMethod>("totp");
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const statusResource = useRetryableResource<TOTPStatusResponse>({
    resetKey: "profile-totp-status",
    initialData: EMPTY_STATUS,
    load: (signal) => authService.getTOTPStatus(signal),
  });
  const status = statusResource.data;

  function clearSensitiveInputs() {
    setCode("");
  }

  function cancelAction() {
    setShowDisable(false);
    setSetup(null);
    setError(null);
    setNotice(null);
    clearSensitiveInputs();
  }

  async function beginSetup() {
    setError(null);
    setNotice(null);
    setIsSubmitting(true);
    try {
      const nextSetup = await authService.setupTOTP();
      setSetup(nextSetup);
    } catch (caught) {
      setError(
        caught instanceof ApiError && (caught.status === 401 || caught.status === 403)
          ? t("PROFILE.TOTP.REAUTH_REQUIRED")
          : t("PROFILE.TOTP.ACTION_ERROR"),
      );
    } finally {
      setIsSubmitting(false);
    }
  }

  async function confirmSetup(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!setup) return;
    setError(null);
    if (Date.parse(setup.expires_at) <= Date.now()) {
      setSetup(null);
      setError(t("PROFILE.TOTP.SETUP_EXPIRED"));
      return;
    }
    if (!/^\d{6}$/.test(code)) {
      setError(t("PROFILE.TOTP.INVALID_CODE"));
      return;
    }
    setIsSubmitting(true);
    try {
      const response = await authService.confirmTOTP(setup.setup_id, code);
      setRecoveryCodes(response.recovery_codes);
      setSetup(null);
      clearSensitiveInputs();
      statusResource.retry();
    } catch {
      setError(t("PROFILE.TOTP.INVALID_CODE"));
    } finally {
      setIsSubmitting(false);
    }
  }

  async function disable(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    const validCode = method === "totp" ? /^\d{6}$/.test(code) : /^[A-Fa-f0-9-]{35}$/.test(code);
    if (!validCode) {
      setError(t("PROFILE.TOTP.INVALID_CODE"));
      return;
    }
    setIsSubmitting(true);
    try {
      await authService.disableTOTP(method, code);
      setShowDisable(false);
      setRecoveryCodes(null);
      clearSensitiveInputs();
      statusResource.retry();
      setNotice(t("PROFILE.TOTP.DISABLED"));
    } catch {
      setError(t("PROFILE.TOTP.ACTION_ERROR"));
    } finally {
      setIsSubmitting(false);
    }
  }

  async function copyRecoveryCodes() {
    if (!recoveryCodes) return;
    try {
      await navigator.clipboard.writeText(recoveryCodes.join("\n"));
      setNotice(t("PROFILE.TOTP.COPIED_CODES"));
    } catch {
      setError(t("PROFILE.TOTP.ACTION_ERROR"));
    }
  }

  return (
    <Card className="border-border/60 bg-card">
      <CardHeader className="pb-3">
        <CardTitle className="flex items-center gap-2 text-lg">
          <ShieldCheck className="size-5 text-primary" aria-hidden="true" />
          {t("PROFILE.TOTP.TITLE")}
          {statusResource.status === "ready" ? (
            <Badge variant={status.enabled ? "default" : "secondary"} className="ml-auto">
              {status.enabled ? t("PROFILE.TOTP.ENABLED") : t("PROFILE.TOTP.DISABLED")}
            </Badge>
          ) : null}
        </CardTitle>
        <CardDescription>{t("PROFILE.TOTP.DESCRIPTION")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {statusResource.status === "error" ? (
          <div className="space-y-3 rounded-xl border border-destructive/20 bg-destructive/5 p-4 text-sm" role="alert">
            <p className="text-destructive">{t("PROFILE.TOTP.LOAD_ERROR")}</p>
            <Button type="button" variant="outline" size="sm" onClick={statusResource.retry}>
              {t("PROFILE.RECOVERY_CONTACT.RETRY")}
            </Button>
          </div>
        ) : null}

        {status.enabled ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-border/70 bg-background/70 p-4">
            <p className="text-sm text-muted-foreground">
              {t("PROFILE.TOTP.RECOVERY_CODES_REMAINING", { args: [status.recovery_codes_remaining] })}
            </p>
            {!showDisable ? (
              <Button type="button" variant="outline" disabled={isSubmitting} onClick={() => setShowDisable(true)}>
                {t("PROFILE.TOTP.DISABLE")}
              </Button>
            ) : null}
          </div>
        ) : null}

        {!status.enabled && statusResource.status === "ready" && !setup && !recoveryCodes ? (
          <Button type="button" onClick={() => void beginSetup()} disabled={isSubmitting}>
            {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
            {t("PROFILE.TOTP.ENABLE")}
          </Button>
        ) : null}

        {setup ? (
          <form className="space-y-4 rounded-xl border border-border/70 bg-background/70 p-4" onSubmit={(event) => void confirmSetup(event)}>
            <div className="space-y-1">
              <h3 className="font-semibold">{t("PROFILE.TOTP.SETUP_TITLE")}</h3>
              <p className="text-sm text-muted-foreground">{t("PROFILE.TOTP.SETUP_DESCRIPTION")}</p>
            </div>
            <Image
              src={setup.qr_data_url}
              alt={t("PROFILE.TOTP.SETUP_TITLE")}
              width={224}
              height={224}
              unoptimized
              className="mx-auto size-56 rounded-lg bg-white p-2"
              referrerPolicy="no-referrer"
            />
            <div className="space-y-2">
              <Label htmlFor="totp-setup-key">{t("PROFILE.TOTP.SETUP_KEY")}</Label>
              <Input id="totp-setup-key" value={setup.setup_key} readOnly className="font-mono tracking-wider" />
            </div>
            <div className="space-y-2">
              <Label htmlFor="totp-setup-code">{t("PROFILE.TOTP.CODE")}</Label>
              <Input
                id="totp-setup-code"
                type="text"
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9]{6}"
                maxLength={6}
                value={code}
                onChange={(event) => setCode(event.target.value)}
                placeholder={t("PROFILE.TOTP.CODE_PLACEHOLDER")}
                required
                className="font-mono tracking-[0.25em]"
              />
            </div>
            <div className="flex flex-wrap gap-2">
              <Button type="submit" disabled={isSubmitting || code.length !== 6}>
                {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
                {t("PROFILE.TOTP.CONFIRM")}
              </Button>
              <Button type="button" variant="ghost" onClick={cancelAction} disabled={isSubmitting}>
                {t("PROFILE.TOTP.CANCEL")}
              </Button>
            </div>
          </form>
        ) : null}

        {recoveryCodes ? (
          <section className="space-y-3 rounded-xl border border-primary/25 bg-primary/[0.04] p-4" aria-labelledby="totp-recovery-codes-title">
            <div className="space-y-1">
              <h3 id="totp-recovery-codes-title" className="font-semibold">{t("PROFILE.TOTP.RECOVERY_CODES_TITLE")}</h3>
              <p className="text-sm leading-6 text-muted-foreground">{t("PROFILE.TOTP.RECOVERY_CODES_DESCRIPTION")}</p>
            </div>
            <ul className="grid gap-2 sm:grid-cols-2" aria-label={t("PROFILE.TOTP.RECOVERY_CODES_TITLE")}>
              {recoveryCodes.map((recoveryCode) => (
                <li key={recoveryCode} className="rounded-md border border-border/70 bg-background px-3 py-2 text-center font-mono text-xs tracking-wider">
                  {recoveryCode}
                </li>
              ))}
            </ul>
            <div className="flex flex-wrap gap-2">
              <Button type="button" variant="outline" onClick={() => void copyRecoveryCodes()}>
                <Copy className="mr-2 size-4" aria-hidden="true" />
                {t("PROFILE.TOTP.COPY_CODES")}
              </Button>
              <Button type="button" onClick={() => setRecoveryCodes(null)}>
                {t("PROFILE.TOTP.SAVED_CODES")}
              </Button>
            </div>
          </section>
        ) : null}

        {showDisable ? (
          <form className="space-y-3 rounded-xl border border-border/70 bg-background/70 p-4" onSubmit={(event) => void disable(event)}>
            <div className="grid grid-cols-2 gap-2" role="group" aria-label={t("PROFILE.TOTP.TITLE")}>
              {([
                ["totp", t("PROFILE.TOTP.METHOD_TOTP")],
                ["recovery_code", t("PROFILE.TOTP.METHOD_RECOVERY")],
              ] as const).map(([value, label]) => (
                <Button
                  key={value}
                  type="button"
                  variant={method === value ? "default" : "outline"}
                  aria-pressed={method === value}
                  onClick={() => {
                    setMethod(value);
                    setCode("");
                  }}
                  disabled={isSubmitting}
                >
                  {label}
                </Button>
              ))}
            </div>
            <div className="space-y-2">
              <Label htmlFor="totp-disable-code">{method === "totp" ? t("PROFILE.TOTP.CODE") : t("PROFILE.TOTP.METHOD_RECOVERY")}</Label>
              <Input
                id="totp-disable-code"
                type="text"
                inputMode={method === "totp" ? "numeric" : "text"}
                autoComplete="one-time-code"
                maxLength={method === "totp" ? 6 : 35}
                value={code}
                onChange={(event) => setCode(event.target.value)}
                required
              />
            </div>
            <div className="flex flex-wrap gap-2">
              <Button type="submit" variant="destructive" disabled={isSubmitting || !code}>
                {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
                {t("PROFILE.TOTP.DISABLE")}
              </Button>
              <Button type="button" variant="ghost" onClick={cancelAction} disabled={isSubmitting}>
                {t("PROFILE.TOTP.CANCEL")}
              </Button>
            </div>
          </form>
        ) : null}

        {error ? <p className="text-sm text-destructive" role="alert">{error}</p> : null}
        {notice ? <p className="text-sm text-muted-foreground" role="status">{notice}</p> : null}
      </CardContent>
    </Card>
  );
}
