import type { Metadata } from "next";
import { TEXT } from "@/constants/text";
import { OnboardingClient } from "@/modules/auth/onboarding-client";

export const metadata: Metadata = { title: TEXT.META.ONBOARDING_TITLE };

export default function OnboardingRoute() {
  return <OnboardingClient />;
}
