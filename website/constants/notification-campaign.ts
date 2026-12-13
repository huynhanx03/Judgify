export const CAMPAIGN_STATUS = {
  DRAFT: 0,
  SCHEDULED: 1,
  PUBLISHED: 2,
  CANCELLED: 3,
} as const;

export const CAMPAIGN_STATUSES = Object.values(CAMPAIGN_STATUS);

export const CAMPAIGN_AUDIENCE = {
  ALL: 0,
  EXPERIMENT: 1,
} as const;

export const CAMPAIGN_AUDIENCES = Object.values(CAMPAIGN_AUDIENCE);

export const CAMPAIGN_COHORT = {
  A: 0,
  B: 1,
} as const;

export const CAMPAIGN_INTERACTION = {
  VIEW: 0,
  CLICK: 1,
} as const;

export const CAMPAIGN_LIMITS = {
  TITLE_BYTES: 160,
  BODY_BYTES: 64 * 1024,
  ACTION_PATH_BYTES: 512,
  PAGE_SIZE: 25,
  MAXIMUM_PAGE_SIZE: 100,
  CURSOR_LENGTH: 128,
  SCHEDULE_AHEAD_DAYS: 365,
} as const;
