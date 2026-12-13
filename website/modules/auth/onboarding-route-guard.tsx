"use client";

import { useEffect, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { Loader2 } from "lucide-react";
import { useLocale } from "@/contexts/locale-context";
import { useSession } from "@/contexts/session-context";
import { APP_ROUTES } from "@/constants/routes";

export function OnboardingRouteGuard({ children }: { children: ReactNode }) {
  const { t } = useLocale();
  const router = useRouter();
  const { state } = useSession();
  const onboardingRequired = state.status === "authenticated" && state.session.onboarding_required;

  useEffect(() => {
    if (onboardingRequired) router.replace(APP_ROUTES.ONBOARDING);
  }, [onboardingRequired, router]);

  if (onboardingRequired) {
    return (
      <div className="flex min-h-48 items-center justify-center gap-3 text-sm text-muted-foreground" role="status" aria-live="polite">
        <Loader2 className="size-4 animate-spin motion-reduce:animate-none" aria-hidden="true" />
        {t("AUTH.ONBOARDING_LOADING")}
      </div>
    );
  }

  return children;
}
