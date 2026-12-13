import type { Cursor, EntityID, ISODateTime } from "@/types/api";
import type { NotificationCategory } from "@/constants/notification";

export type NotificationKind = 0 | 1;
export type NotificationParameter = string | number | boolean | null;
export type NotificationParameters = Readonly<
  Record<string, NotificationParameter>
>;

export interface Notification {
  id: EntityID;
  kind: NotificationKind;
  type: string;
  category: NotificationCategory;
  title_key?: string;
  body_key?: string;
  params?: NotificationParameters;
  title?: string;
  sanitized_html?: string;
  action_path?: string;
  version: number;
  created_at: ISODateTime;
  read_at?: ISODateTime;
}

export interface NotificationListQuery {
  cursor?: string;
  limit?: number;
}

export interface NotificationListResponse {
  items: Notification[];
  next_cursor?: Cursor;
  unread_count: number;
  inbox_version: number;
}

export interface NotificationUnreadResponse {
  count: number;
  version: number;
}

export interface NotificationMutationResponse {
  notification?: Notification;
  unread_count: number;
  inbox_version: number;
  changed: boolean;
}

export interface NotificationPreference {
  category: NotificationCategory;
  in_app: boolean;
  required: boolean;
  version: number;
}

export interface UpdateNotificationPreferenceRequest {
  in_app: boolean;
  expected_version: number;
}

export interface NotificationLivePayload {
  user_id: EntityID;
  notification?: Notification;
  unread_count: number;
  inbox_version: number;
}
