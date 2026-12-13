import { ATTRIBUTE_DEFINITION_API } from "@/constants/api/identity";
import { api } from "@/lib/api/client";
import { entityIDSchema, type Paginated, type QueryOptions } from "@/lib/api/contracts";
import { ApiError } from "@/lib/api/error";
import { commandAttemptStore } from "@/lib/api/idempotency";
import { attributeDefinitionPageSchema, attributeDefinitionSchema } from "@/lib/admin/auxiliary-schema";
import type {
  AttributeDefinition,
  CreateAttributeDefinitionInput,
  UpdateAttributeDefinitionInput,
} from "@/types/admin-auxiliary";

export const attributeDefinitionService = {
  find(query: QueryOptions, signal?: AbortSignal): Promise<Paginated<AttributeDefinition>> {
    return api<Paginated<AttributeDefinition>, QueryOptions>(ATTRIBUTE_DEFINITION_API.FIND, {
      method: "POST",
      body: query,
      signal,
      schema: attributeDefinitionPageSchema,
    });
  },

  create(input: CreateAttributeDefinitionInput): Promise<AttributeDefinition> {
    return sendCommand(
      "attribute-definition-create",
      ATTRIBUTE_DEFINITION_API.CREATE,
      "POST",
      input,
    );
  },

  update(id: string, input: UpdateAttributeDefinitionInput): Promise<AttributeDefinition> {
    const definitionID = entityIDSchema.parse(id);
    return sendCommand(
      `attribute-definition-update-${definitionID}`,
      ATTRIBUTE_DEFINITION_API.UPDATE(definitionID),
      "PUT",
      input,
    );
  },

  archive(id: string, expectedVersion: number, reason: string): Promise<AttributeDefinition> {
    const definitionID = entityIDSchema.parse(id);
    return sendCommand(
      `attribute-definition-archive-${definitionID}`,
      ATTRIBUTE_DEFINITION_API.ARCHIVE(definitionID),
      "POST",
      { expected_version: expectedVersion, reason },
    );
  },
};

function sendCommand<TInput extends object>(
  purpose: string,
  path: string,
  method: "POST" | "PUT",
  input: TInput,
): Promise<AttributeDefinition> {
  const attempt = commandAttemptStore.getOrCreate(purpose);
  return api<AttributeDefinition, TInput & { command_id: string }>(path, {
    method,
    body: { ...input, command_id: attempt.attempt_id },
    idempotencyKey: attempt.attempt_id,
    schema: attributeDefinitionSchema,
  }).then((definition) => {
    commandAttemptStore.resolve(purpose, attempt.attempt_id);
    return definition;
  }).catch((error: unknown) => {
    resolveDefinitiveAttributeFailure(purpose, attempt.attempt_id, error);
    throw error;
  });
}

function resolveDefinitiveAttributeFailure(
  purpose: string,
  commandID: string,
  error: unknown,
): void {
  if (
    error instanceof ApiError &&
    !error.retryable &&
    error.status < 500 &&
    error.status !== 403 &&
    error.status !== 409
  ) {
    commandAttemptStore.resolve(purpose, commandID);
  }
}
