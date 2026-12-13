import type { EntityID, ISODateTime } from "@/types/api";

export const ATTRIBUTE_DATA_TYPES = [
  "string",
  "number",
  "boolean",
  "date",
] as const;

export type AttributeDataType = (typeof ATTRIBUTE_DATA_TYPES)[number];
export type AttributeVisibility = "public" | "private" | "admin";

export interface AttributeDefinition {
  id: EntityID;
  kind: "system" | "custom";
  required: boolean;
  status_id: number;
  version: number;
  data_type: AttributeDataType;
  label: string;
  description: string;
  visibility: AttributeVisibility;
  user_editable: boolean;
  display_order: number;
  validation: Record<string, unknown>;
  created_at: ISODateTime;
  updated_at: ISODateTime;
}

export interface CreateAttributeDefinitionInput {
  display_order: number;
  data_type: AttributeDataType;
  label: string;
  description: string;
  visibility: AttributeVisibility;
  user_editable: boolean;
  required: boolean;
  validation: Record<string, unknown>;
  reason: string;
}

export interface UpdateAttributeDefinitionInput {
  expected_version: number;
  display_order?: number;
  data_type?: AttributeDataType;
  label?: string;
  description?: string;
  visibility?: AttributeVisibility;
  user_editable?: boolean;
  required?: boolean;
  validation?: Record<string, unknown>;
  reason: string;
}
