import { NOTIFICATION_CAMPAIGN_API } from "@/constants/api/notification-campaign";
import {
  CAMPAIGN_AUDIENCES,
  CAMPAIGN_INTERACTION,
  CAMPAIGN_LIMITS,
  CAMPAIGN_STATUSES,
} from "@/constants/notification-campaign";
import { api } from "@/lib/api/client";
import { commandPurpose } from "@/lib/api/command-purpose";
import { entityIDSchema, isoDateTimeSchema } from "@/lib/api/contracts";
import { runIdempotentCommand } from "@/lib/api/idempotent-command";
import {
  campaignCancelResultSchema,
  campaignInteractionPageSchema,
  campaignPageSchema,
  campaignScheduleResultSchema,
  campaignSchema,
} from "@/lib/notifications/campaign-schema";
import type {
  CampaignCancelResult,
  CampaignInteractionListQuery,
  CampaignInteractionPage,
  CampaignListQuery,
  CampaignPage,
  CampaignScheduleResult,
  CreateCampaignInput,
  NotificationCampaign,
  ScheduleCampaignInput,
  UpdateCampaignInput,
} from "@/types/notification-campaign";

const encoder = new TextEncoder();

function boundedText(value: string, maximumBytes: number, label: string): string {
  const normalized = value.trim();
  if (
    !normalized ||
    encoder.encode(normalized).byteLength > maximumBytes ||
    /[\u0000]/.test(normalized)
  ) {
    throw new TypeError(`${label} is outside the supported boundary`);
  }
  return normalized;
}

function normalizeInput<T extends CreateCampaignInput>(value: T): T {
  const audience = value.audience;
  if (!CAMPAIGN_AUDIENCES.includes(audience.kind)) {
    throw new TypeError("unsupported campaign audience");
  }
  if (audience.kind === 0) {
    if (
      audience.experiment_id !== undefined ||
      audience.cohort !== undefined ||
      audience.cohort_percent !== undefined
    ) {
      throw new TypeError("all-account campaign audience cannot include cohort data");
    }
  } else {
    entityIDSchema.parse(audience.experiment_id);
    if (
      !Number.isSafeInteger(audience.cohort) ||
      audience.cohort === undefined ||
      !Number.isSafeInteger(audience.cohort_percent) ||
      audience.cohort_percent === undefined ||
      audience.cohort_percent < 1 ||
      audience.cohort_percent > 99
    ) {
      throw new TypeError("experiment campaign audience is incomplete");
    }
  }
  const actionPath = value.action_path?.trim();
  if (
    actionPath &&
    (encoder.encode(actionPath).byteLength > CAMPAIGN_LIMITS.ACTION_PATH_BYTES ||
      /[\u0000-\u001f\u007f]/.test(actionPath))
  ) {
    throw new TypeError("campaign action path is outside the supported boundary");
  }
  return {
    ...value,
    title: boundedText(value.title, CAMPAIGN_LIMITS.TITLE_BYTES, "campaign title"),
    body_markdown: boundedText(
      value.body_markdown,
      CAMPAIGN_LIMITS.BODY_BYTES,
      "campaign body",
    ),
    category: boundedText(value.category, 64, "notification category"),
    ...(actionPath ? { action_path: actionPath } : { action_path: undefined }),
    audience: {
      kind: audience.kind,
      ...(audience.kind === 1
        ? {
            experiment_id: entityIDSchema.parse(audience.experiment_id),
            cohort: audience.cohort,
            cohort_percent: audience.cohort_percent,
          }
        : {}),
    },
  };
}

function campaignQuery(query: CampaignListQuery): string {
  const parameters = new URLSearchParams();
  const limit = query.limit ?? CAMPAIGN_LIMITS.PAGE_SIZE;
  if (
    !Number.isSafeInteger(limit) ||
    limit < 1 ||
    limit > CAMPAIGN_LIMITS.MAXIMUM_PAGE_SIZE
  ) {
    throw new RangeError("campaign page size is invalid");
  }
  parameters.set("limit", String(limit));
  if (query.status !== undefined) {
    if (!CAMPAIGN_STATUSES.includes(query.status)) {
      throw new TypeError("campaign status is invalid");
    }
    parameters.set("status", String(query.status));
  }
  if (query.cursor) {
    if (query.cursor.length > CAMPAIGN_LIMITS.CURSOR_LENGTH) {
      throw new TypeError("campaign cursor is invalid");
    }
    parameters.set("cursor", query.cursor);
  }
  return parameters.toString();
}

function interactionQuery(query: CampaignInteractionListQuery): string {
  const parameters = new URLSearchParams();
  const limit = query.limit ?? CAMPAIGN_LIMITS.PAGE_SIZE;
  if (
    !Number.isSafeInteger(limit) ||
    limit < 1 ||
    limit > CAMPAIGN_LIMITS.MAXIMUM_PAGE_SIZE
  ) {
    throw new RangeError("interaction page size is invalid");
  }
  parameters.set("limit", String(limit));
  if (query.type !== undefined) {
    if (!Object.values(CAMPAIGN_INTERACTION).includes(query.type)) {
      throw new TypeError("campaign interaction type is invalid");
    }
    parameters.set("type", String(query.type));
  }
  if (query.cursor) {
    if (query.cursor.length > CAMPAIGN_LIMITS.CURSOR_LENGTH) {
      throw new TypeError("interaction cursor is invalid");
    }
    parameters.set("cursor", query.cursor);
  }
  return parameters.toString();
}

function assertNextCursor(next: string | undefined, current: string | undefined) {
  if (next && next === current) {
    throw new TypeError("campaign cursor did not advance");
  }
}

export const notificationCampaignService = {
  async find(
    query: CampaignListQuery = {},
    signal?: AbortSignal,
  ): Promise<CampaignPage> {
    const page = await api<CampaignPage, never>(
      NOTIFICATION_CAMPAIGN_API.LIST(campaignQuery(query)),
      { method: "GET", signal, schema: campaignPageSchema },
    );
    assertNextCursor(page.next_cursor, query.cursor);
    return page;
  },

  get(id: string, signal?: AbortSignal): Promise<NotificationCampaign> {
    const campaignID = entityIDSchema.parse(id);
    return api<NotificationCampaign, never>(
      NOTIFICATION_CAMPAIGN_API.GET(campaignID),
      { method: "GET", signal, schema: campaignSchema },
    );
  },

  create(input: CreateCampaignInput): Promise<NotificationCampaign> {
    const body = normalizeInput(input);
    return api<NotificationCampaign, CreateCampaignInput>(
      NOTIFICATION_CAMPAIGN_API.CREATE,
      {
        method: "POST",
        body,
        idempotencyKey: crypto.randomUUID(),
        schema: campaignSchema,
      },
    );
  },

  update(
    id: string,
    input: UpdateCampaignInput,
  ): Promise<NotificationCampaign> {
    const campaignID = entityIDSchema.parse(id);
    if (!Number.isSafeInteger(input.expected_version) || input.expected_version < 1) {
      throw new TypeError("campaign version is invalid");
    }
    const body = normalizeInput(input);
    return api<NotificationCampaign, UpdateCampaignInput>(
      NOTIFICATION_CAMPAIGN_API.UPDATE(campaignID),
      {
        method: "PUT",
        body,
        idempotencyKey: crypto.randomUUID(),
        schema: campaignSchema,
      },
    );
  },

  async schedule(
    id: string,
    input: ScheduleCampaignInput,
  ): Promise<CampaignScheduleResult> {
    const campaignID = entityIDSchema.parse(id);
    if (!Number.isSafeInteger(input.expected_version) || input.expected_version < 1) {
      throw new TypeError("campaign version is invalid");
    }
    const body = {
      expected_version: input.expected_version,
      ...(input.scheduled_for
        ? { scheduled_for: isoDateTimeSchema.parse(input.scheduled_for) }
        : {}),
    };
    const purpose = await commandPurpose("campaign-schedule", {
      campaign_id: campaignID,
      ...body,
    });
    return runIdempotentCommand(purpose, (idempotencyKey) =>
      api<CampaignScheduleResult, typeof body>(
        NOTIFICATION_CAMPAIGN_API.SCHEDULE(campaignID),
        {
          method: "POST",
          body,
          idempotencyKey,
          schema: campaignScheduleResultSchema,
        },
      ),
    );
  },

  async cancel(
    id: string,
    expectedVersion: number,
  ): Promise<CampaignCancelResult> {
    const campaignID = entityIDSchema.parse(id);
    if (!Number.isSafeInteger(expectedVersion) || expectedVersion < 1) {
      throw new TypeError("campaign version is invalid");
    }
    const body = { expected_version: expectedVersion };
    const purpose = await commandPurpose("campaign-cancel", {
      campaign_id: campaignID,
      ...body,
    });
    return runIdempotentCommand(purpose, (idempotencyKey) =>
      api<CampaignCancelResult, typeof body>(
        NOTIFICATION_CAMPAIGN_API.CANCEL(campaignID),
        {
          method: "POST",
          body,
          idempotencyKey,
          schema: campaignCancelResultSchema,
        },
      ),
    );
  },

  async interactions(
    id: string,
    query: CampaignInteractionListQuery = {},
    signal?: AbortSignal,
  ): Promise<CampaignInteractionPage> {
    const campaignID = entityIDSchema.parse(id);
    const page = await api<CampaignInteractionPage, never>(
      NOTIFICATION_CAMPAIGN_API.INTERACTIONS(
        campaignID,
        interactionQuery(query),
      ),
      { method: "GET", signal, schema: campaignInteractionPageSchema },
    );
    assertNextCursor(page.next_cursor, query.cursor);
    return page;
  },

  recordInteraction(
    id: string,
    type: number,
  ): Promise<{ recorded: boolean }> {
    const campaignID = entityIDSchema.parse(id);
    if (!Object.values(CAMPAIGN_INTERACTION).includes(type as 0 | 1)) {
      throw new TypeError("campaign interaction type is invalid");
    }
    return api<{ recorded: boolean }, { type: number }>(
      NOTIFICATION_CAMPAIGN_API.RECORD_INTERACTION(campaignID),
      {
        method: "POST",
        body: { type },
        schema: {
          parse(value: unknown) {
            if (
              typeof value !== "object" ||
              value === null ||
              typeof (value as { recorded?: unknown }).recorded !== "boolean"
            ) {
              throw new TypeError("campaign interaction response is invalid");
            }
            return value as { recorded: boolean };
          },
        },
      },
    );
  },
};
