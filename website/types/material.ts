import type { EntityID, ISODateTime } from "@/types/api";
import type { Tag } from "./tag";

export type MaterialStatus = 0 | 1;

export interface MaterialDifficulty {
  id: EntityID;
  name: string;
  level: number;
  exp_reward: number;
  description: string;
  version: number;
}

export interface MaterialArticle {
  id: EntityID;
  title: string;
  description: string;
  content?: string;
  sanitized_html?: string;
  difficulty: MaterialDifficulty | null;
  tags: Tag[];
  author_id: EntityID;
  status: MaterialStatus;
  visibility: "public" | "authenticated";
  view_count: number;
  estimated_read_minutes: number;
  version: number;
  render_artifact_id: EntityID;
  renderer_version: string;
  sanitizer_policy_version: string;
  created_at: ISODateTime;
  updated_at: ISODateTime;
}

export interface MaterialContentRequest {
  title: string;
  description: string;
  content: string;
  difficulty_id: EntityID;
  tag_ids: EntityID[];
  visibility: "public" | "authenticated";
}

export type CreateMaterialRequest = MaterialContentRequest;

export interface UpdateMaterialRequest extends MaterialContentRequest {
  expected_version: number;
}

export interface MaterialSearchRequest {
  text?: string;
  tag_ids?: EntityID[];
  difficulty_id?: EntityID;
  cursor?: string;
  limit?: number;
}

export interface MaterialSearchResponse {
  records: MaterialArticle[];
  next_cursor?: string;
}

export interface AdminMaterialSearchRequest extends MaterialSearchRequest {
  status?: MaterialStatus;
}

export type AdminMaterialSearchResponse = MaterialSearchResponse;

export interface MaterialVersion {
  id: EntityID;
  material_id: EntityID;
  version: number;
  title: string;
  description: string;
  content?: string;
  sanitized_html?: string;
  difficulty_id: EntityID;
  tag_ids: EntityID[];
  visibility: "public" | "authenticated";
  estimated_read_minutes: number;
  created_by: EntityID;
  created_at: ISODateTime;
  render_artifact_id: EntityID;
  renderer_version: string;
  sanitizer_policy_version: string;
}

export interface MaterialVersionPage {
  records: MaterialVersion[];
  next_cursor?: string;
}

export interface MaterialMutationReceipt {
  material_id: EntityID;
  action: string;
  command_id: EntityID;
  event_id: EntityID;
  version: number;
  committed_at: ISODateTime;
  idempotent_replay: boolean;
}

export interface MaterialOptimisticMutationRequest {
  expected_version: number;
}
