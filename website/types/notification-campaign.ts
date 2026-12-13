import type { Cursor, EntityID, ISODateTime } from "@/types/api";
import {
  CAMPAIGN_AUDIENCE,
  CAMPAIGN_COHORT,
  CAMPAIGN_INTERACTION,
  CAMPAIGN_STATUS,
} from "@/constants/notification-campaign";

export type CampaignStatus =
  (typeof CAMPAIGN_STATUS)[keyof typeof CAMPAIGN_STATUS];
export type CampaignAudienceKind =
  (typeof CAMPAIGN_AUDIENCE)[keyof typeof CAMPAIGN_AUDIENCE];
export type CampaignCohort =
  (typeof CAMPAIGN_COHORT)[keyof typeof CAMPAIGN_COHORT];
export type CampaignInteractionType =
  (typeof CAMPAIGN_INTERACTION)[keyof typeof CAMPAIGN_INTERACTION];

export interface CampaignAudience {
  kind: CampaignAudienceKind;
  experiment_id?: EntityID;
  cohort?: CampaignCohort;
  cohort_percent?: number;
}

export interface CampaignVersion {
  id: EntityID;
  number: number;
  title: string;
  body_markdown: string;
  sanitized_html: string;
  category: string;
  action_path?: string;
  audience_kind: CampaignAudienceKind;
  experiment_id?: EntityID;
  cohort?: CampaignCohort;
  cohort_percent?: number;
  author_id: EntityID;
  created_at: ISODateTime;
}

export interface CampaignStats {
  viewers: number;
  clickers: number;
}

export interface NotificationCampaign {
  id: EntityID;
  current_version: CampaignVersion;
  status: CampaignStatus;
  version: number;
  scheduled_for?: ISODateTime;
  published_at?: ISODateTime;
  stats: CampaignStats;
  created_by: EntityID;
  created_at: ISODateTime;
  updated_at: ISODateTime;
}

export interface CampaignPage {
  items: NotificationCampaign[];
  next_cursor?: Cursor;
}

export interface CampaignAudienceInput {
  kind: CampaignAudienceKind;
  experiment_id?: EntityID;
  cohort?: CampaignCohort;
  cohort_percent?: number;
}

export interface CreateCampaignInput {
  title: string;
  body_markdown: string;
  category: string;
  action_path?: string;
  audience: CampaignAudienceInput;
}

export interface UpdateCampaignInput extends CreateCampaignInput {
  expected_version: number;
}

export interface CampaignListQuery {
  status?: CampaignStatus;
  cursor?: Cursor;
  limit?: number;
}

export interface ScheduleCampaignInput {
  expected_version: number;
  scheduled_for?: ISODateTime;
}

export interface CampaignScheduleResult {
  campaign: NotificationCampaign;
  replayed: boolean;
}

export interface CancelCampaignInput {
  expected_version: number;
}

export interface CampaignCancelResult {
  campaign: NotificationCampaign;
  replayed: boolean;
}

export interface CampaignInteraction {
  user_id: EntityID;
  type: CampaignInteractionType;
  occurred_at: ISODateTime;
}

export interface CampaignInteractionPage {
  items: CampaignInteraction[];
  next_cursor?: Cursor;
}

export interface CampaignInteractionListQuery {
  type?: CampaignInteractionType;
  cursor?: Cursor;
  limit?: number;
}
