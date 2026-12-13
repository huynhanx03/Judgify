import {
  arraySchema,
  integerSchema,
  optionalSchema,
  strictObjectSchema,
  stringSchema,
  type Schema,
} from "@/lib/api/schema";
import {
  cursorSchema,
  entityIDSchema,
  isoDateTimeSchema,
} from "@/lib/api/contracts";
import {
  CAMPAIGN_AUDIENCES,
  CAMPAIGN_COHORT,
  CAMPAIGN_INTERACTION,
  CAMPAIGN_LIMITS,
  CAMPAIGN_STATUSES,
} from "@/constants/notification-campaign";
import type {
  CampaignInteraction,
  CampaignInteractionPage,
  CampaignPage,
  CampaignStats,
  CampaignVersion,
  NotificationCampaign,
} from "@/types/notification-campaign";

const positiveCount = integerSchema({ minimum: 0, label: "campaign count" });
const versionNumber = integerSchema({ minimum: 1, label: "campaign version" });
const boundedText = (maximum: number, label: string) =>
  stringSchema({ minimumLength: 1, maximumLength: maximum, label });

function numberEnumSchema<const TValues extends readonly number[]>(values: TValues): Schema<TValues[number]> {
  const allowed = new Set<number>(values);
  return {
    parse(value: unknown, path = "$"): TValues[number] {
      if (typeof value !== "number" || !Number.isSafeInteger(value) || !allowed.has(value)) {
        throw new TypeError(`${path}: invalid enum value`);
      }
      return value as TValues[number];
    },
  };
}

const cohortSchema = numberEnumSchema(Object.values(CAMPAIGN_COHORT));

const campaignVersionSchema: Schema<CampaignVersion> = strictObjectSchema({
  id: entityIDSchema,
  number: versionNumber,
  title: boundedText(CAMPAIGN_LIMITS.TITLE_BYTES, "campaign title"),
  body_markdown: boundedText(CAMPAIGN_LIMITS.BODY_BYTES, "campaign body"),
  sanitized_html: boundedText(512 * 1024, "campaign rendered content"),
  category: boundedText(64, "notification category"),
  action_path: optionalSchema(
    boundedText(CAMPAIGN_LIMITS.ACTION_PATH_BYTES, "campaign action path"),
  ),
  audience_kind: numberEnumSchema(CAMPAIGN_AUDIENCES),
  experiment_id: optionalSchema(entityIDSchema),
  cohort: optionalSchema(cohortSchema),
  cohort_percent: optionalSchema(integerSchema({ minimum: 1, maximum: 99 })),
  author_id: entityIDSchema,
  created_at: isoDateTimeSchema,
});

const campaignStatsSchema: Schema<CampaignStats> = strictObjectSchema({
  viewers: positiveCount,
  clickers: positiveCount,
});

export const campaignSchema: Schema<NotificationCampaign> =
  strictObjectSchema({
    id: entityIDSchema,
    current_version: campaignVersionSchema,
    status: numberEnumSchema(CAMPAIGN_STATUSES),
    version: versionNumber,
    scheduled_for: optionalSchema(isoDateTimeSchema),
    published_at: optionalSchema(isoDateTimeSchema),
    stats: campaignStatsSchema,
    created_by: entityIDSchema,
    created_at: isoDateTimeSchema,
    updated_at: isoDateTimeSchema,
  });

export const campaignPageSchema: Schema<CampaignPage> = strictObjectSchema({
  items: arraySchema(campaignSchema, {
    maximumLength: CAMPAIGN_LIMITS.MAXIMUM_PAGE_SIZE,
  }),
  next_cursor: optionalSchema(cursorSchema),
});

export const campaignScheduleResultSchema = strictObjectSchema({
  campaign: campaignSchema,
  replayed: { parse(value: unknown) {
    if (typeof value !== "boolean") throw new TypeError("invalid replay state");
    return value;
  } },
});

export const campaignCancelResultSchema = campaignScheduleResultSchema;

const campaignInteractionSchema: Schema<CampaignInteraction> =
  strictObjectSchema({
    user_id: entityIDSchema,
    type: numberEnumSchema(Object.values(CAMPAIGN_INTERACTION)),
    occurred_at: isoDateTimeSchema,
  });

export const campaignInteractionPageSchema: Schema<CampaignInteractionPage> =
  strictObjectSchema({
    items: arraySchema(campaignInteractionSchema, {
      maximumLength: CAMPAIGN_LIMITS.MAXIMUM_PAGE_SIZE,
    }),
    next_cursor: optionalSchema(cursorSchema),
  });
