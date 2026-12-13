import type { EntityID } from "@/types/api";

const campaignPath = (id: EntityID) =>
  `/admin/notification-campaigns/${encodeURIComponent(id)}`;

export const NOTIFICATION_CAMPAIGN_API = {
  LIST: (query: string) =>
    query
      ? `/admin/notification-campaigns?${query}`
      : "/admin/notification-campaigns",
  CREATE: "/admin/notification-campaigns",
  GET: campaignPath,
  UPDATE: campaignPath,
  SCHEDULE: (id: EntityID) => `${campaignPath(id)}/schedule`,
  CANCEL: (id: EntityID) => `${campaignPath(id)}/cancel`,
  INTERACTIONS: (id: EntityID, query: string) =>
    `${campaignPath(id)}/interactions${query ? `?${query}` : ""}`,
  RECORD_INTERACTION: (id: EntityID) =>
    `/notifications/campaigns/${encodeURIComponent(id)}/interactions`,
} as const;
