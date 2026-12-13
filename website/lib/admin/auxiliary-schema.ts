import {
  entityIDSchema,
  isoDateTimeSchema,
  paginatedSchema,
} from "@/lib/api/contracts";
import {
  booleanSchema,
  integerSchema,
  jsonValueSchema,
  optionalSchema,
  strictObjectSchema,
  stringSchema,
  type Schema,
} from "@/lib/api/schema";
import { PROFILE_ATTRIBUTE_LIMITS } from "@/constants/profile-attributes";
import { ATTRIBUTE_DEFINITION_STATUS } from "@/constants/identity";
import { parseProfileAttributeValidation } from "@/lib/profile/profile-validation-schema";
import {
  ATTRIBUTE_DATA_TYPES,
  type AttributeDefinition,
} from "@/types/admin-auxiliary";

const rawAttributeDefinitionSchema = strictObjectSchema({
  id: entityIDSchema,
  kind: {
    parse(value: unknown, path = "$"): AttributeDefinition["kind"] {
      if (value !== "system" && value !== "custom") {
        throw new TypeError(`${path}: invalid attribute kind`);
      }
      return value;
    },
  } satisfies Schema<AttributeDefinition["kind"]>,
  required: booleanSchema,
  status_id: integerSchema({
    minimum: ATTRIBUTE_DEFINITION_STATUS.ACTIVE,
    maximum: ATTRIBUTE_DEFINITION_STATUS.ARCHIVED,
    label: "attribute status id",
  }),
  version: integerSchema({ minimum: 1, label: "attribute version" }),
  data_type: {
    parse(value: unknown, path = "$"): AttributeDefinition["data_type"] {
      if (!ATTRIBUTE_DATA_TYPES.includes(value as (typeof ATTRIBUTE_DATA_TYPES)[number])) {
        throw new TypeError(`${path}: invalid attribute data type`);
      }
      return value as AttributeDefinition["data_type"];
    },
  } satisfies Schema<AttributeDefinition["data_type"]>,
  label: stringSchema({ minimumLength: 2, maximumLength: 128 }),
  description: optionalSchema(stringSchema({ maximumLength: 1024 })),
  visibility: {
    parse(value: unknown, path = "$"): AttributeDefinition["visibility"] {
      if (value !== "public" && value !== "private" && value !== "admin") {
        throw new TypeError(`${path}: invalid attribute visibility`);
      }
      return value;
    },
  } satisfies Schema<AttributeDefinition["visibility"]>,
  user_editable: booleanSchema,
  display_order: integerSchema({
    minimum: PROFILE_ATTRIBUTE_LIMITS.DISPLAY_ORDER_MIN,
    maximum: PROFILE_ATTRIBUTE_LIMITS.DISPLAY_ORDER_MAX,
    label: "attribute display order",
  }),
  validation: jsonValueSchema,
  created_at: isoDateTimeSchema,
  updated_at: isoDateTimeSchema,
});

export const attributeDefinitionSchema: Schema<AttributeDefinition> = {
  parse(value: unknown, path = "$") {
    const definition = rawAttributeDefinitionSchema.parse(value, path);
    const validation = parseProfileAttributeValidation(
      definition.validation,
      definition.data_type,
      `${path}.validation`,
    );
    if (
      (definition.kind === "system" && !definition.required) ||
      (definition.required &&
        (!definition.user_editable || definition.visibility === "admin"))
    ) {
      throw new TypeError(`${path}: invalid profile attribute definition`);
    }
    return {
      ...definition,
      description: definition.description ?? "",
      validation,
    };
  },
};

export const attributeDefinitionPageSchema = paginatedSchema(attributeDefinitionSchema);
