import {
  CAMPAIGN_AUDIENCE,
  CAMPAIGN_COHORT,
} from "@/constants/notification-campaign";
import { ADMIN_TEXT } from "@/constants/admin-text";
import type { CampaignAudience } from "@/types/notification-campaign";

export function campaignAudienceLabel(audience: CampaignAudience): string {
  if (audience.kind === CAMPAIGN_AUDIENCE.ALL) {
    return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.AUDIENCE.ALL_ACTIVE;
  }
  const cohort = audience.cohort === CAMPAIGN_COHORT.A ? "A" : "B";
  return ADMIN_TEXT.NOTIFICATION_CAMPAIGNS.AUDIENCE.EXPERIMENT_VALUE(
    audience.experiment_id ?? "",
    cohort,
    audience.cohort_percent ?? 0,
  );
}
