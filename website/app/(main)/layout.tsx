/**
 * Main product layout for public and authenticated workbench routes.
 */

import { AppShell } from "@/modules/layout/app-shell";
import { OnboardingRouteGuard } from "@/modules/auth/onboarding-route-guard";

export default function MainLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return <AppShell><OnboardingRouteGuard>{children}</OnboardingRouteGuard></AppShell>;
}
