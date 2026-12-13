"use client";

import { useState, type FormEvent } from "react";
import Link from "next/link";
import { Button } from "@/components/ui/button";
import { useAuth } from "@/contexts/auth-context";
import { notify } from "@/lib/toast";
import { ApiError } from "@/lib/api/error";
import { useLocale } from "@/contexts/locale-context";
import {
  isPasswordValid,
  isUsernameValid,
  normalizeUsername,
} from "@/lib/auth/credentials";
import { PersonalInfoSection } from "@/modules/auth/sections/personal-info-section";
import { OnboardingProfileFields } from "@/modules/auth/onboarding-profile-fields";
import { useOnboardingProfileForm } from "@/modules/auth/hooks/use-onboarding-profile-form";
import { OnboardingStepper } from "@/modules/auth/onboarding-stepper";
import { APP_ROUTES } from "@/constants/routes";

export default function RegisterFlow() {
  const { register, retryBootstrap } = useAuth();
  const { t } = useLocale();
  const [isLoading, setIsLoading] = useState(false);
  const [showPassword, setShowPassword] = useState(false);
  const [activeStep, setActiveStep] = useState(0);
  const [form, setForm] = useState({ username: "", password: "" });
  const profileForm = useOnboardingProfileForm();

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (activeStep === 0) {
      if (!isUsernameValid(form.username) || !isPasswordValid(form.password)) {
        notify.warning(t("AUTH.REGISTER_MISSING_INFO"));
        return;
      }
      setActiveStep(1);
      return;
    }

    const profileEvidence = profileForm.buildEvidence();
    if (!profileEvidence) {
      notify.warning(t("ONBOARDING_PROFILE.COMPLETE_REQUIRED"));
      return;
    }

    setIsLoading(true);
    try {
      await register({
        username: normalizeUsername(form.username),
        password: form.password,
        ...profileEvidence,
      }, APP_ROUTES.ONBOARDING);
      notify.success(t("AUTH.REGISTER_SUCCESS"));
    } catch (error) {
      if (error instanceof ApiError && !error.retryable && error.status < 500) {
        retryBootstrap();
      }
      if (profileForm.handleSubmissionError(error)) {
        notify.warning(t("ONBOARDING_PROFILE.SUBMISSION_REVIEW_REQUIRED"));
        return;
      }
      notify.error(t("AUTH.REGISTER_ERROR"));
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <form className="relative w-full" onSubmit={handleSubmit} aria-busy={isLoading}>
      <div className="mb-6 space-y-1 text-center">
        <h1 className="font-heading text-2xl font-black tracking-[0.12em] text-primary uppercase text-shadow-brand md:text-3xl">
          {t("AUTH.REGISTER_TITLE")}
        </h1>
        <p className="text-[10px] font-medium tracking-widest text-muted-foreground uppercase">
          {t("AUTH.REGISTER_SUBTITLE")}
        </p>
      </div>

      <OnboardingStepper
        steps={[
          { id: "account", label: t("AUTH.ONBOARDING_ACCOUNT") },
          { id: "profile", label: t("AUTH.ONBOARDING_PROFILE") },
        ]}
        activeStep={activeStep}
        title={activeStep === 0
          ? t("AUTH.ONBOARDING_ACCOUNT_TITLE")
          : t("AUTH.ONBOARDING_PROFILE_TITLE")}
      >
        {activeStep === 0 ? (
          <PersonalInfoSection
            form={form}
            updateField={(field, value) =>
              setForm((current) => ({ ...current, [field]: value }))
            }
            showPassword={showPassword}
            onTogglePassword={() => setShowPassword((visible) => !visible)}
            disabled={isLoading}
          />
        ) : (
          <OnboardingProfileFields form={profileForm} disabled={isLoading} />
        )}
      </OnboardingStepper>

      <div className="mt-6 space-y-4">
        {activeStep === 0 ? (
          <Button
            type="button"
            size="lg"
            className="button-brand-elevation w-full text-base font-bold tracking-[0.16em] uppercase motion-reduce:transition-none"
            disabled={isLoading || !isUsernameValid(form.username) || !isPasswordValid(form.password)}
            onClick={() => setActiveStep(1)}
          >
            {t("AUTH.ONBOARDING_CONTINUE")}
          </Button>
        ) : (
          <Button
            type="submit"
            size="lg"
            className="button-brand-elevation w-full text-base font-bold tracking-[0.16em] uppercase motion-reduce:transition-none"
            disabled={isLoading || profileForm.status !== "ready"}
          >
            {isLoading ? t("COMMON.LOADING") : t("AUTH.REGISTER_SUBMIT")}
          </Button>
        )}

        {activeStep > 0 ? (
          <Button
            type="button"
            variant="outline"
            className="w-full"
            disabled={isLoading}
            onClick={() => setActiveStep(0)}
          >
            {t("AUTH.ONBOARDING_BACK")}
          </Button>
        ) : null}

        <p className="text-center text-sm text-muted-foreground">
          {t("AUTH.HAS_ACCOUNT")} {" "}
          <Link href={APP_ROUTES.LOGIN} className="font-semibold text-primary transition-colors hover:text-primary/80">
            {t("AUTH.TAB_LOGIN")}
          </Link>
        </p>
      </div>
    </form>
  );
}
