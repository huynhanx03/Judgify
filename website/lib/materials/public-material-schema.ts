import {
  arraySchema,
  booleanSchema,
  enumSchema,
  integerSchema,
  nullableSchema,
  optionalSchema,
  strictObjectSchema,
  stringSchema,
  type Schema,
} from "@/lib/api/schema";
import { entityIDSchema, isoDateTimeSchema } from "@/lib/api/contracts";
import { tagSchema } from "@/lib/problems/public-problem-schema";
import type {
  AdminMaterialSearchRequest,
  MaterialArticle,
  MaterialMutationReceipt,
  MaterialSearchResponse,
  MaterialStatus,
  MaterialVersion,
  MaterialVersionPage,
} from "@/types/material";

const maximumPageSize = 100;
const maximumTags = 64;
const maximumContentLength = 2 * 1024 * 1024;

const materialStatusSchema: Schema<MaterialStatus> = {
  parse(value, path = "$") {
    const status = integerSchema({ minimum: 0, maximum: 1 }).parse(value, path);
    return status as MaterialStatus;
  },
};

const difficultySchema = strictObjectSchema({
  id: entityIDSchema,
  name: stringSchema({ minimumLength: 1, maximumLength: 50 }),
  level: integerSchema({ minimum: 1, maximum: 100 }),
  exp_reward: integerSchema({ minimum: 0 }),
  description: stringSchema({ maximumLength: 255 }),
  version: integerSchema({ minimum: 0 }),
});

export const materialArticleSchema: Schema<MaterialArticle> = strictObjectSchema({
  id: entityIDSchema,
  title: stringSchema({ minimumLength: 1, maximumLength: 255 }),
  description: stringSchema({ maximumLength: 1_000 }),
  content: optionalSchema(stringSchema({ maximumLength: maximumContentLength })),
  sanitized_html: optionalSchema(stringSchema({ maximumLength: maximumContentLength })),
  difficulty: nullableSchema(difficultySchema),
  tags: arraySchema(tagSchema, { maximumLength: maximumTags }),
  author_id: entityIDSchema,
  status: materialStatusSchema,
  visibility: enumSchema(["public", "authenticated"] as const),
  view_count: integerSchema({ minimum: 0 }),
  estimated_read_minutes: integerSchema({ minimum: 1, maximum: 24 * 60 }),
  version: integerSchema({ minimum: 1 }),
  render_artifact_id: entityIDSchema,
  renderer_version: stringSchema({ maximumLength: 128 }),
  sanitizer_policy_version: stringSchema({ maximumLength: 128 }),
  created_at: isoDateTimeSchema,
  updated_at: isoDateTimeSchema,
});

export const materialArticleListSchema = arraySchema(materialArticleSchema, {
  maximumLength: maximumPageSize,
});

const materialSearchResponseSchema: Schema<MaterialSearchResponse> = strictObjectSchema({
  records: materialArticleListSchema,
  next_cursor: optionalSchema(stringSchema({ maximumLength: 512 })),
});

export { materialSearchResponseSchema };
export const adminMaterialSearchResponseSchema = materialSearchResponseSchema;

export const adminMaterialSearchRequestSchema: Schema<AdminMaterialSearchRequest> = strictObjectSchema({
  text: optionalSchema(stringSchema({ maximumLength: 256 })),
  tag_ids: optionalSchema(arraySchema(entityIDSchema, { maximumLength: maximumTags })),
  difficulty_id: optionalSchema(entityIDSchema),
  status: optionalSchema(materialStatusSchema),
  cursor: optionalSchema(stringSchema({ maximumLength: 36 })),
  limit: optionalSchema(integerSchema({ minimum: 1, maximum: maximumPageSize })),
});

export const materialSearchRequestSchema: Schema<import("@/types/material").MaterialSearchRequest> = strictObjectSchema({
  text: optionalSchema(stringSchema({ maximumLength: 256 })),
  tag_ids: optionalSchema(arraySchema(entityIDSchema, { maximumLength: maximumTags })),
  difficulty_id: optionalSchema(entityIDSchema),
  cursor: optionalSchema(stringSchema({ maximumLength: 36 })),
  limit: optionalSchema(integerSchema({ minimum: 1, maximum: maximumPageSize })),
});

const materialVersionSchema: Schema<MaterialVersion> = strictObjectSchema({
  id: entityIDSchema,
  material_id: entityIDSchema,
  version: integerSchema({ minimum: 1 }),
  title: stringSchema({ minimumLength: 1, maximumLength: 255 }),
  description: stringSchema({ maximumLength: 1_000 }),
  content: optionalSchema(stringSchema({ maximumLength: maximumContentLength })),
  sanitized_html: optionalSchema(stringSchema({ maximumLength: maximumContentLength })),
  difficulty_id: entityIDSchema,
  tag_ids: arraySchema(entityIDSchema, { maximumLength: maximumTags }),
  visibility: enumSchema(["public", "authenticated"] as const),
  estimated_read_minutes: integerSchema({ minimum: 1, maximum: 24 * 60 }),
  created_by: entityIDSchema,
  created_at: isoDateTimeSchema,
  render_artifact_id: entityIDSchema,
  renderer_version: stringSchema({ maximumLength: 128 }),
  sanitizer_policy_version: stringSchema({ maximumLength: 128 }),
});

export const materialVersionPageSchema: Schema<MaterialVersionPage> = strictObjectSchema({
  records: arraySchema(materialVersionSchema, { maximumLength: maximumPageSize }),
  next_cursor: optionalSchema(stringSchema({ maximumLength: 20 })),
});

export const materialVersionResponseSchema = materialVersionSchema;

export const materialMutationReceiptSchema: Schema<MaterialMutationReceipt> = strictObjectSchema({
  material_id: entityIDSchema,
  action: stringSchema({ minimumLength: 1, maximumLength: 80 }),
  command_id: entityIDSchema,
  event_id: entityIDSchema,
  version: integerSchema({ minimum: 1 }),
  committed_at: isoDateTimeSchema,
  idempotent_replay: booleanSchema,
});

export const recordMaterialViewResponseSchema = strictObjectSchema({
  counted: booleanSchema,
});

export const createMaterialRequestSchema = strictObjectSchema({
  title: stringSchema({ minimumLength: 1, maximumLength: 255 }),
  description: stringSchema({ minimumLength: 1, maximumLength: 1_000 }),
  content: stringSchema({ minimumLength: 1, maximumLength: maximumContentLength }),
  difficulty_id: entityIDSchema,
  tag_ids: arraySchema(entityIDSchema, { maximumLength: maximumTags }),
  visibility: enumSchema(["public", "authenticated"] as const),
});

export const updateMaterialRequestSchema = strictObjectSchema({
  title: stringSchema({ minimumLength: 1, maximumLength: 255 }),
  description: stringSchema({ minimumLength: 1, maximumLength: 1_000 }),
  content: stringSchema({ minimumLength: 1, maximumLength: maximumContentLength }),
  difficulty_id: entityIDSchema,
  tag_ids: arraySchema(entityIDSchema, { maximumLength: maximumTags }),
  visibility: enumSchema(["public", "authenticated"] as const),
  expected_version: integerSchema({ minimum: 1 }),
});
