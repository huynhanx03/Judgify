"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Loader2 } from "lucide-react";
import { CardContent } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/contexts/auth-context";
import { useSession } from "@/contexts/session-context";
import { useLocale } from "@/contexts/locale-context";
import { APP_ROUTES } from "@/constants/routes";
import { REGISTRATION_TRAIT_RULES } from "@/constants/registration";
import { parseRegistrationTraitOffer, type RegistrationTraitOffer } from "@/lib/auth/registration-trait-offer";
import { notify } from "@/lib/toast";
import { AuthSurface } from "@/modules/auth/auth-surface";
import { TraitSelectionSection } from "@/modules/auth/sections/trait-selection-section";
import { TraitCodexModal } from "@/modules/cultivation/trait-codex-modal";
import { useRetryableResource } from "@/hooks/use-retryable-resource";
import { cultivationService } from "@/services/cultivation.service";
import type { EntityID } from "@/types/api";
import type { TraitResponse } from "@/types/cultivation";
import type { CompleteOnboardingRequest } from "@/types/auth";

const MAXIMUM_BROWSER_TIMEOUT_MILLISECONDS = 2_147_000_000;

export function OnboardingClient() {
  const { t } = useLocale();
  const auth = useAuth();
  const session = useSession();
  const router = useRouter();
  const sessionView = session.state.status === "authenticated" ? session.state.session : null;
  const userID = sessionView?.user.id ?? null;
  const [offer, setOffer] = useState<RegistrationTraitOffer | null>(null);
  const [selectedTalents, setSelectedTalents] = useState<EntityID[]>([]);
  const [rollExpired, setRollExpired] = useState(false);
  const [isRolling, setIsRolling] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [showCodex, setShowCodex] = useState(false);
  const [operationError, setOperationError] = useState<string | null>(null);
  const offerRequestRef = useRef(0);
  const offerAbortRef = useRef<AbortController | null>(null);
  const offerRequestedForUserRef = useRef<string | null>(null);

  const traitCatalog = useRetryableResource<TraitResponse[]>({
    resetKey: "onboarding-trait-catalog",
    enabled: showCodex,
    initialData: [],
    keepPreviousData: true,
    load: (signal) => cultivationService.getAllTraits(signal),
  });

  const loadOffer = useCallback(async (reroll = false) => {
    if (!userID || isRolling || (offerRequestedForUserRef.current === userID && !reroll)) return;
    offerRequestedForUserRef.current = userID;
    const requestID = ++offerRequestRef.current;
    offerAbortRef.current?.abort(new DOMException("Onboarding offer superseded", "AbortError"));
    const controller = new AbortController();
    offerAbortRef.current = controller;
    setIsRolling(true);
    setOperationError(null);
    setOffer(null);
    setSelectedTalents([]);
    setRollExpired(false);
    try {
      const requestStartedAt = Date.now();
      const response = await cultivationService.createTraitOffer(userID, controller.signal);
      const nextOffer = parseRegistrationTraitOffer(response, requestStartedAt);
      if (!nextOffer) throw new Error("invalid onboarding trait offer response");
      if (requestID !== offerRequestRef.current) return;
      setOffer(nextOffer);
      setRollExpired(nextOffer.expiresAtEpochMs <= Date.now());
    } catch (error) {
      if (requestID === offerRequestRef.current && !(error instanceof DOMException && error.name === "AbortError")) {
        setOperationError(t("AUTH.TRAIT_FETCH_ERROR"));
        offerRequestedForUserRef.current = null;
      }
    } finally {
      if (requestID === offerRequestRef.current) {
        offerAbortRef.current = null;
        setIsRolling(false);
      }
    }
  }, [isRolling, t, userID]);

  useEffect(() => {
    if (session.state.status === "anonymous") {
      router.replace(APP_ROUTES.LOGIN);
      return;
    }
    if (sessionView && !sessionView.onboarding_required) {
      router.replace(APP_ROUTES.ARENA);
      return;
    }
    if (userID && offerRequestedForUserRef.current !== userID) void loadOffer();
  }, [loadOffer, router, session.state.status, sessionView, userID]);

  useEffect(() => () => {
    offerRequestRef.current += 1;
    offerAbortRef.current?.abort(new DOMException("Onboarding closed", "AbortError"));
  }, []);

  useEffect(() => {
    if (!offer) return;
    const timer = window.setTimeout(
      () => setRollExpired(true),
      Math.max(0, Math.min(offer.expiresAtEpochMs - Date.now(), MAXIMUM_BROWSER_TIMEOUT_MILLISECONDS)),
    );
    return () => window.clearTimeout(timer);
  }, [offer]);

  const toggleTalent = (id: EntityID) => {
    if (!offer?.talents.some((talent) => talent.id === id)) return;
    setSelectedTalents((current) => {
      if (current.includes(id)) return current.filter((talentID) => talentID !== id);
      if (current.length >= REGISTRATION_TRAIT_RULES.SELECTED_TALENT_COUNT) {
        notify.warning(t("AUTH.TRAIT_MAX_TALENTS"));
        return current;
      }
      return [...current, id];
    });
  };

  const finish = async () => {
    if (!offer || rollExpired || selectedTalents.length !== REGISTRATION_TRAIT_RULES.SELECTED_TALENT_COUNT) {
      setOperationError(rollExpired ? t("AUTH.TRAIT_ROLL_EXPIRED") : t("AUTH.TRAIT_TALENTS_REQUIRED"));
      return;
    }
    const request: CompleteOnboardingRequest = {
      offer_id: offer.id,
      offer_sequence: offer.sequence,
      catalog_revision_id: offer.catalogRevisionId,
      catalog_checksum: offer.catalogChecksum,
      offer_checksum: offer.offerChecksum,
      root_bone_id: offer.rootBone.id,
      talent_ids: [...selectedTalents],
    };
    setIsSubmitting(true);
    setOperationError(null);
    try {
      await auth.completeOnboarding(request);
    } catch {
      // A retry uses the same idempotency key. Reconcile the session first in
      // case the database committed and only the response was lost.
      try {
        const canonical = await session.revalidate();
        if (canonical && !canonical.onboarding_required) {
          router.replace(APP_ROUTES.ARENA);
          return;
        }
      } catch {
        // Preserve the command error; the next attempt remains idempotent.
      }
      setOperationError(t("AUTH.ONBOARDING_COMPLETE_ERROR"));
    } finally {
      setIsSubmitting(false);
    }
  };

  if (session.state.status === "loading" || !userID || !sessionView?.onboarding_required) {
    if (session.state.status === "error") {
      return (
        <AuthSurface className="mx-auto max-w-md">
          <CardContent className="space-y-4 px-6 py-8 text-center">
            <p className="text-sm text-muted-foreground" role="alert">{t("AUTH.ONBOARDING_SESSION_ERROR")}</p>
            <Button type="button" variant="outline" onClick={auth.retryBootstrap}>{t("COMMON.RETRY")}</Button>
          </CardContent>
        </AuthSurface>
      );
    }
    return (
      <AuthSurface className="mx-auto max-w-md">
        <CardContent className="flex min-h-64 items-center justify-center gap-3 text-sm text-muted-foreground" role="status" aria-live="polite">
          <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
          {t("AUTH.ONBOARDING_LOADING")}
        </CardContent>
      </AuthSurface>
    );
  }

  return (
    <>
      <AuthSurface className="mx-auto max-w-2xl overflow-hidden">
        <CardContent className="px-5 py-7 sm:px-8">
          <header className="text-center">
            <p className="text-xs font-semibold uppercase tracking-[0.2em] text-primary">{t("AUTH.STEP_TRAITS")}</p>
            <h1 className="mt-2 text-xl font-bold tracking-tight">{t("AUTH.ONBOARDING_TITLE")}</h1>
            <p className="mx-auto mt-2 max-w-xl text-sm leading-6 text-muted-foreground">{t("AUTH.ONBOARDING_DESCRIPTION")}</p>
          </header>

          <TraitSelectionSection
            rolledRootBone={offer?.rootBone ?? null}
            rolledTalents={offer?.talents ?? []}
            selectedTalents={selectedTalents}
            rollTicketExpiresAt={offer?.expiresAt ?? ""}
            remainingOffers={offer?.remainingOffers}
            rollExpired={rollExpired}
            isRolling={isRolling}
            onRoll={() => void loadOffer(true)}
            onToggleTalent={toggleTalent}
            onOpenCodex={() => setShowCodex(true)}
            disabled={isSubmitting}
          />

          {operationError ? (
            <div className="mt-4 rounded-lg border border-destructive/30 bg-destructive/10 p-3 text-sm text-destructive" role="alert">
              <p>{operationError}</p>
              {!offer ? (
                <Button type="button" variant="outline" className="mt-3" onClick={() => void loadOffer()}>
                  {t("COMMON.RETRY")}
                </Button>
              ) : null}
            </div>
          ) : null}

          <Button
            type="button"
            className="mt-5 min-h-11 w-full"
            disabled={isSubmitting || isRolling || !offer || rollExpired || selectedTalents.length !== REGISTRATION_TRAIT_RULES.SELECTED_TALENT_COUNT}
            onClick={() => void finish()}
          >
            {isSubmitting ? <Loader2 className="mr-2 size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" /> : null}
            {isSubmitting ? t("AUTH.ONBOARDING_SUBMITTING") : t("AUTH.ONBOARDING_FINISH")}
          </Button>
        </CardContent>
      </AuthSurface>

      <TraitCodexModal
        open={showCodex}
        onClose={() => setShowCodex(false)}
        traits={traitCatalog.data}
        status={traitCatalog.status}
        onRetry={traitCatalog.retry}
      />
    </>
  );
}
