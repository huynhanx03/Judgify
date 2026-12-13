"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { CircleAlert, Loader2, ShieldCheck } from "lucide-react";
import { CardContent } from "@/components/ui/card";
import { Button, buttonVariants } from "@/components/ui/button";
import { useLocale } from "@/contexts/locale-context";
import { useAuth } from "@/contexts/auth-context";
import { useSession } from "@/contexts/session-context";
import { APP_ROUTES } from "@/constants/routes";
import { cn } from "@/lib/utils";
import { notify } from "@/lib/toast";
import type { OAuthCallbackQueryResult } from "@/lib/auth/oauth-callback";
import { AuthSurface } from "@/modules/auth/auth-surface";
import { MFAChallengeForm } from "@/modules/auth/mfa-challenge-form";
import { OnboardingProfileFields } from "@/modules/auth/onboarding-profile-fields";
import { useOnboardingProfileForm } from "@/modules/auth/hooks/use-onboarding-profile-form";
import { authService } from "@/services/auth.service";
import type { MFAChallengeResponse } from "@/types/auth";

function callbackError(result: OAuthCallbackQueryResult, t: ReturnType<typeof useLocale>["t"]): string {
  if (!result.ok && result.reason === "provider_denied") return t("AUTH.OAUTH_PROVIDER_DENIED");
  if (!result.ok && result.reason === "invalid_callback") return t("AUTH.OAUTH_CALLBACK_INVALID");
  return t("AUTH.OAUTH_CALLBACK_ERROR");
}

export function OAuthCompletionClient({ result }: { result: OAuthCallbackQueryResult }) {
  const { t } = useLocale();
  const auth = useAuth();
  const session = useSession();
  const router = useRouter();
  const startedRef = useRef(false);
  const [attempt, setAttempt] = useState(0);
  const [failed, setFailed] = useState(!result.ok);
  const [failureMessage, setFailureMessage] = useState(callbackError(result, t));
  const [onboardingRequired, setOnboardingRequired] = useState(false);
  const [profileSuggestions, setProfileSuggestions] = useState<
    import("@/types/auth").ProfileValueSuggestion[]
  >([]);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [operationError, setOperationError] = useState<string | null>(null);
  const [mfaChallenge, setMfaChallenge] = useState<MFAChallengeResponse | null>(null);
  const [mfaDestination, setMfaDestination] = useState<string>(APP_ROUTES.ARENA);
  const profileForm = useOnboardingProfileForm({
    enabled: onboardingRequired && !failed,
    suggestions: profileSuggestions,
  });

  const retryCompletion = useCallback(() => {
    startedRef.current = false;
    setFailed(false);
    setFailureMessage(t("AUTH.OAUTH_CALLBACK_ERROR"));
    setOnboardingRequired(false);
    setOperationError(null);
    setProfileSuggestions([]);
    setMfaChallenge(null);
    setAttempt((current) => current + 1);
  }, [t]);

  useEffect(() => {
    if (!result.ok || startedRef.current) return;
    if (result.purpose === "link" && auth.isLoading) return;
    startedRef.current = true;
    setFailed(false);
    setFailureMessage(t("AUTH.OAUTH_CALLBACK_ERROR"));

    void (async () => {
      if (result.purpose === "link") {
        if (!auth.isAuthenticated) throw new Error("link session unavailable");
        await authService.finalizeOAuthLink();
        notify.success(t("AUTH.OAUTH_LINK_SUCCESS"));
        router.replace(APP_ROUTES.PROFILE);
        return;
      }

      const inspection = await authService.inspectOAuthLogin();
      setProfileSuggestions(inspection.profile_suggestions ?? []);
      if (inspection.onboarding_required) {
        setOnboardingRequired(true);
        return;
      }
      const completion = await auth.completeOAuth({}, APP_ROUTES.ARENA);
      if (completion.status === "mfa_required") {
        setMfaDestination(APP_ROUTES.ARENA);
        setMfaChallenge(completion.challenge);
      }
    })().catch(() => setFailed(true));
  }, [attempt, auth, result, router, t]);

  const finishProfile = async () => {
    const onboarding = profileForm.buildEvidence();
    if (!onboarding) {
      setOperationError(t("ONBOARDING_PROFILE.COMPLETE_REQUIRED"));
      return;
    }
    setIsSubmitting(true);
    setOperationError(null);
    try {
      const completion = await auth.completeOAuth({ onboarding }, APP_ROUTES.ONBOARDING);
      if (completion.status === "mfa_required") {
        setMfaDestination(APP_ROUTES.ONBOARDING);
        setMfaChallenge(completion.challenge);
      }
    } catch (error) {
      // OAuth finalization may have committed while its response was lost.
      // Read the canonical session before offering the exact idempotent retry.
      try {
        const canonical = await session.revalidate();
        if (canonical) {
          router.replace(canonical.onboarding_required ? APP_ROUTES.ONBOARDING : APP_ROUTES.ARENA);
          return;
        }
      } catch {
        // Keep the original failure visible; the finalize command remains retryable.
      }
      if (profileForm.handleSubmissionError(error)) {
        setOperationError(t("ONBOARDING_PROFILE.SUBMISSION_REVIEW_REQUIRED"));
      } else {
        setOperationError(t("AUTH.OAUTH_ONBOARDING_COMPLETE_ERROR"));
      }
    } finally {
      setIsSubmitting(false);
    }
  };

  const isLink = result.ok && result.purpose === "link";
  const returnPath = isLink ? APP_ROUTES.PROFILE : APP_ROUTES.LOGIN;
  const returnLabel = isLink ? t("AUTH.OAUTH_BACK_TO_PROFILE") : t("AUTH.BACK_TO_LOGIN");

  if (mfaChallenge && !failed) {
    return (
      <AuthSurface className="mx-auto max-w-md overflow-hidden">
        <CardContent className="px-6 py-8 sm:px-10">
          <MFAChallengeForm
            challenge={mfaChallenge}
            destination={mfaDestination}
            onBack={() => router.replace(APP_ROUTES.LOGIN)}
          />
        </CardContent>
      </AuthSurface>
    );
  }

  if (onboardingRequired && !failed) {
    return (
      <AuthSurface className="mx-auto max-w-2xl overflow-hidden">
        <CardContent className="px-5 py-7 sm:px-8">
          <header className="text-center">
            <h1 className="text-xl font-bold tracking-tight">{t("AUTH.OAUTH_ONBOARDING_TITLE")}</h1>
            <p className="mt-2 text-sm leading-6 text-muted-foreground">{t("AUTH.OAUTH_ONBOARDING_DESCRIPTION")}</p>
          </header>
          <OnboardingProfileFields form={profileForm} disabled={isSubmitting} className="mt-6" />
          {operationError ? <p className="mt-4 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive" role="alert">{operationError}</p> : null}
          <Button
            type="button"
            className="mt-5 min-h-11 w-full"
            disabled={isSubmitting || profileForm.status !== "ready"}
            onClick={() => void finishProfile()}
          >
            {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
            {isSubmitting ? t("AUTH.OAUTH_ONBOARDING_SUBMITTING") : t("AUTH.ONBOARDING_CONTINUE")}
          </Button>
        </CardContent>
      </AuthSurface>
    );
  }

  const description = isLink ? t("AUTH.OAUTH_LINK_DESCRIPTION") : t("AUTH.OAUTH_CALLBACK_DESCRIPTION");
  return (
    <AuthSurface className="mx-auto max-w-md overflow-hidden">
      <CardContent className="flex min-h-80 flex-col items-center justify-center px-6 py-10 text-center sm:px-10">
        {!failed ? (
          <div className="flex flex-col items-center" role="status" aria-live="polite">
            <div className="relative mb-6 flex size-16 items-center justify-center rounded-2xl border border-primary/20 bg-primary/10 text-primary">
              <ShieldCheck className="size-7" aria-hidden="true" />
              <Loader2 className="absolute -right-1 -top-1 size-5 animate-spin rounded-full bg-background motion-reduce:animate-none" aria-hidden="true" />
            </div>
            <h1 className="text-xl font-bold tracking-tight">{t("AUTH.OAUTH_CALLBACK_TITLE")}</h1>
            <p className="mt-2 max-w-sm text-sm leading-6 text-muted-foreground">{description}</p>
          </div>
        ) : (
          <div className="flex flex-col items-center" role="alert">
            <div className="mb-6 flex size-16 items-center justify-center rounded-2xl border border-destructive/20 bg-destructive/10 text-destructive">
              <CircleAlert className="size-7" aria-hidden="true" />
            </div>
            <h1 className="text-xl font-bold tracking-tight">{t("AUTH.OAUTH_CALLBACK_FAILED_TITLE")}</h1>
            <p className="mt-2 max-w-sm text-sm leading-6 text-muted-foreground">{failureMessage}</p>
            {result.ok ? (
              <Button type="button" size="lg" className="mt-7" onClick={retryCompletion}>{t("AUTH.OAUTH_ONBOARDING_RETRY")}</Button>
            ) : (
              <Link href={returnPath} className={cn(buttonVariants({ size: "lg" }), "mt-7 min-h-11 cursor-pointer px-5")}>{returnLabel}</Link>
            )}
          </div>
        )}
      </CardContent>
    </AuthSurface>
  );
}
