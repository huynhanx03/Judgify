import { api } from "@/lib/api/client";
import { USER_API } from "@/constants/api/identity";
import type { Paginated, QueryOptions } from "@/types/api";
import type {
  AdminUser,
  ReviewedUserLifecycleCommand,
  ReviewedUserRoleCommand,
  UserLifecycleAction,
  UserLifecycleCommandInput,
  UserLifecyclePreviewResponse,
  UserLifecycleReceipt,
  UserRoleCommandInput,
  UserRoleMutationReceipt,
  UserRolePreviewResponse,
} from "@/types/admin";
import {
  adminUserPageSchema,
  userLifecycleCommandInputSchema,
  userLifecyclePreviewResponseSchema,
  userLifecycleReceiptSchema,
  userRoleCommandInputSchema,
  userRoleMutationReceiptSchema,
  userRolePreviewResponseSchema,
} from "@/lib/admin/identity-schema";
import { profileSchema } from "@/lib/auth/profile-schema";
import { profileAttributesResponseSchema } from "@/lib/profile/profile-attribute-schema";
import type {
  ProfileAttributesResponse,
  UserProfile,
  UpdateProfileAttributesRequest,
} from "@/types/user";
import { entityIDSchema } from "@/lib/api/contracts";
import { ApiError } from "@/lib/api/error";
import { commandAttemptStore } from "@/lib/api/idempotency";
import { commandPurpose } from "@/lib/api/command-purpose";
import { USER_LIFECYCLE_ACTIONS } from "@/types/admin";

export const userService = {
  // Profile (public)
  async getProfile(signal?: AbortSignal): Promise<UserProfile> {
    return api<UserProfile, never>(USER_API.PROFILE, {
      method: "GET",
      signal,
      schema: profileSchema,
    });
  },

  async getProfileAttributes(
    signal?: AbortSignal,
  ): Promise<ProfileAttributesResponse> {
    return api<ProfileAttributesResponse, never>(USER_API.PROFILE_ATTRIBUTES, {
      method: "GET",
      signal,
      schema: profileAttributesResponseSchema,
    });
  },

  async updateProfileAttributes(
    request: UpdateProfileAttributesRequest,
  ): Promise<ProfileAttributesResponse> {
    return api<ProfileAttributesResponse, UpdateProfileAttributesRequest>(
      USER_API.PROFILE_ATTRIBUTES,
      {
        method: "PUT",
        body: request,
        schema: profileAttributesResponseSchema,
      },
    );
  },

  // User management (admin)
  async find(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<AdminUser>> {
    return api<Paginated<AdminUser>, QueryOptions>(
      USER_API.FIND,
      {
        method: "POST",
        body: query ?? { pagination: { page: 1, page_size: 200 } },
        signal,
        schema: adminUserPageSchema,
      },
    );
  },

  async previewRoles(
    id: string,
    input: UserRoleCommandInput,
  ): Promise<ReviewedUserRoleCommand> {
    const userID = entityIDSchema.parse(id);
    const commandInput = canonicalUserRoleInput(input);
    const purpose = userRoleCommandPurpose(userID);
    const attempt = commandAttemptStore.getOrCreate(purpose);
    try {
      const review = await api<
        UserRolePreviewResponse,
        UserRoleCommandInput & { command_id: string }
      >(USER_API.ROLES_PREVIEW(userID), {
        method: "POST",
        body: { ...commandInput, command_id: attempt.attempt_id },
        idempotencyKey: attempt.attempt_id,
        schema: userRolePreviewResponseSchema,
      });
      if (!validUserRoleReview(review, userID, commandInput)) {
        throw invalidUserRoleResponse();
      }
      return {
        user_id: userID,
        command_id: attempt.attempt_id,
        input: commandInput,
        review,
      };
    } catch (error) {
      resolveDefinitiveUserRoleFailure(purpose, attempt.attempt_id, error);
      throw error;
    }
  },

  async applyRoles(
    reviewed: ReviewedUserRoleCommand,
  ): Promise<UserRoleMutationReceipt> {
    const userID = entityIDSchema.parse(reviewed.user_id);
    const commandID = entityIDSchema.parse(reviewed.command_id);
    const purpose = userRoleCommandPurpose(userID);
    if (commandAttemptStore.getOrCreate(purpose).attempt_id !== commandID) {
      throw new TypeError("authorization command identity expired");
    }
    try {
      const receipt = await api<
        UserRoleMutationReceipt,
        UserRoleCommandInput & {
          command_id: string;
          confirmation_token: string;
        }
      >(USER_API.ROLES_APPLY(userID), {
        method: "POST",
        body: {
          ...reviewed.input,
          command_id: commandID,
          confirmation_token: reviewed.review.confirmation_token,
        },
        idempotencyKey: commandID,
        schema: userRoleMutationReceiptSchema,
      });
      if (
        receipt.command_id !== commandID ||
        receipt.event_id !== commandID ||
        receipt.user_id !== userID ||
        receipt.snapshot.revision !== reviewed.input.expected_revision + 1 ||
        !stringListsEqual(receipt.snapshot.roles, reviewed.input.roles)
      ) {
        throw invalidUserRoleResponse();
      }
      commandAttemptStore.resolve(purpose, commandID);
      return receipt;
    } catch (error) {
      resolveDefinitiveUserRoleFailure(purpose, commandID, error);
      throw error;
    }
  },

  abandonRoleCommand(id: string, commandId?: string): void {
    const userID = entityIDSchema.parse(id);
    commandAttemptStore.resolve(
      userRoleCommandPurpose(userID),
      commandId ? entityIDSchema.parse(commandId) : undefined,
    );
  },

  async previewLifecycle(
    user: AdminUser,
    action: UserLifecycleAction,
    input: UserLifecycleCommandInput,
  ): Promise<ReviewedUserLifecycleCommand> {
    const userID = entityIDSchema.parse(user.id);
    const canonicalAction = canonicalUserLifecycleAction(action);
    const commandInput = canonicalUserLifecycleInput(input);
    if (commandInput.expected_version !== user.version) {
      throw new TypeError("user lifecycle command uses a stale version");
    }
    const purpose = await userLifecycleCommandPurpose(
      userID,
      canonicalAction,
      commandInput,
    );
    const attempt = commandAttemptStore.getOrCreate(purpose);
    try {
      const review = await api<
        UserLifecyclePreviewResponse,
        UserLifecycleCommandInput & { command_id: string }
      >(USER_API.LIFECYCLE_PREVIEW(userID, canonicalAction), {
        method: "POST",
        body: { ...commandInput, command_id: attempt.attempt_id },
        idempotencyKey: attempt.attempt_id,
        schema: userLifecyclePreviewResponseSchema,
      });
      if (
        !validUserLifecycleReview(
          review,
          user,
          canonicalAction,
          commandInput,
        )
      ) {
        throw invalidUserLifecycleResponse();
      }
      return {
        user_id: userID,
        command_id: attempt.attempt_id,
        attempt_purpose: purpose,
        action: canonicalAction,
        input: commandInput,
        review,
      };
    } catch (error) {
      resolveDefinitiveUserLifecycleFailure(
        purpose,
        attempt.attempt_id,
        error,
      );
      throw error;
    }
  },

  async applyLifecycle(
    reviewed: ReviewedUserLifecycleCommand,
  ): Promise<UserLifecycleReceipt> {
    const userID = entityIDSchema.parse(reviewed.user_id);
    const commandID = entityIDSchema.parse(reviewed.command_id);
    const action = canonicalUserLifecycleAction(reviewed.action);
    const input = canonicalUserLifecycleInput(reviewed.input);
    const purpose = await userLifecycleCommandPurpose(userID, action, input);
    if (purpose !== reviewed.attempt_purpose) {
      throw new TypeError("user lifecycle command purpose changed");
    }
    const retainedAttempt = commandAttemptStore.getOrCreate(purpose);
    if (retainedAttempt.attempt_id !== commandID) {
      commandAttemptStore.resolve(purpose, retainedAttempt.attempt_id);
      throw new TypeError("user lifecycle command identity expired");
    }
    try {
      const receipt = await api<
        UserLifecycleReceipt,
        UserLifecycleCommandInput & {
          command_id: string;
          confirmation_token: string;
        }
      >(USER_API.LIFECYCLE_APPLY(userID, action), {
        method: "POST",
        body: {
          ...input,
          command_id: commandID,
          confirmation_token: reviewed.review.confirmation_token,
        },
        idempotencyKey: commandID,
        schema: userLifecycleReceiptSchema,
      });
      if (!validUserLifecycleReceipt(receipt, reviewed)) {
        throw invalidUserLifecycleResponse();
      }
      commandAttemptStore.resolve(purpose, commandID);
      return receipt;
    } catch (error) {
      resolveDefinitiveUserLifecycleFailure(purpose, commandID, error);
      throw error;
    }
  },

  abandonLifecycleCommand(reviewed: ReviewedUserLifecycleCommand): void {
    commandAttemptStore.resolve(
      reviewed.attempt_purpose,
      entityIDSchema.parse(reviewed.command_id),
    );
  },
};

function userRoleCommandPurpose(userID: string): string {
  return `authorization-user-roles-${userID}`;
}

function canonicalUserRoleInput(
  input: UserRoleCommandInput,
): UserRoleCommandInput {
  const parsed = userRoleCommandInputSchema.parse({
    ...input,
    reason: input.reason.trim(),
    roles: [...input.roles].sort(),
  });
  return { ...parsed, roles: [...parsed.roles].sort() };
}

function validUserRoleReview(
  review: UserRolePreviewResponse,
  userID: string,
  input: UserRoleCommandInput,
): boolean {
  const preview = review.preview;
  const before = [...preview.before.roles].sort();
  const after = [...preview.after.roles].sort();
  return (
    preview.user_id === userID &&
    preview.expected_revision === input.expected_revision &&
    preview.resulting_revision === input.expected_revision + 1 &&
    preview.before.revision === input.expected_revision &&
    preview.after.revision === input.expected_revision + 1 &&
    Date.parse(review.expires_at) > Date.now() &&
    stringListsEqual(after, input.roles) &&
    stringListsEqual(
      [...preview.added].sort(),
      stringDifference(after, before),
    ) &&
    stringListsEqual(
      [...preview.removed].sort(),
      stringDifference(before, after),
    )
  );
}

function stringDifference(left: string[], right: string[]): string[] {
  const rightValues = new Set(right);
  return left.filter((value) => !rightValues.has(value));
}

function stringListsEqual(left: string[], right: string[]): boolean {
  return (
    left.length === right.length &&
    left.every((value, index) => value === right[index])
  );
}

function resolveDefinitiveUserRoleFailure(
  purpose: string,
  commandID: string,
  error: unknown,
): void {
  if (
    error instanceof ApiError &&
    !error.retryable &&
    error.status < 500 &&
    error.status !== 403
  ) {
    commandAttemptStore.resolve(purpose, commandID);
  }
}

function invalidUserRoleResponse(): TypeError {
  return new TypeError("invalid user role response");
}

function canonicalUserLifecycleAction(
  action: UserLifecycleAction,
): UserLifecycleAction {
  if (!USER_LIFECYCLE_ACTIONS.includes(action)) {
    throw new TypeError("invalid user lifecycle action");
  }
  return action;
}

function canonicalUserLifecycleInput(
  input: UserLifecycleCommandInput,
): UserLifecycleCommandInput {
  return userLifecycleCommandInputSchema.parse({
    ...input,
    reason: input.reason.trim(),
  });
}

async function userLifecycleCommandPurpose(
  userID: string,
  action: UserLifecycleAction,
  input: UserLifecycleCommandInput,
): Promise<string> {
  return commandPurpose("user-lifecycle", {
    user_id: entityIDSchema.parse(userID),
    action: canonicalUserLifecycleAction(action),
    ...canonicalUserLifecycleInput(input),
  });
}

function validUserLifecycleReview(
  response: UserLifecyclePreviewResponse,
  user: AdminUser,
  action: UserLifecycleAction,
  input: UserLifecycleCommandInput,
): boolean {
  const preview = response.preview;
  return (
    preview.action === action &&
    preview.user_id === user.id &&
    preview.expected_version === input.expected_version &&
    preview.resulting_version === input.expected_version + 1 &&
    preview.before.id === user.id &&
    preview.before.username === user.username &&
    preview.before.status === user.status &&
    preview.before.version === user.version &&
    preview.after.id === user.id &&
    preview.after.username === user.username &&
    Date.parse(response.expires_at) > Date.now()
  );
}

function validUserLifecycleReceipt(
  receipt: UserLifecycleReceipt,
  reviewed: ReviewedUserLifecycleCommand,
): boolean {
  const expectedStatus =
    reviewed.action === "suspend"
      ? "suspended"
      : reviewed.action === "reactivate"
        ? "active"
        : "deleted";
  return (
    receipt.command_id === reviewed.command_id &&
    receipt.event_id === reviewed.command_id &&
    receipt.action === reviewed.action &&
    receipt.user.id === reviewed.user_id &&
    receipt.user.username === reviewed.review.preview.after.username &&
    receipt.user.status === expectedStatus &&
    receipt.user.version === reviewed.input.expected_version + 1
  );
}

function resolveDefinitiveUserLifecycleFailure(
  purpose: string,
  commandID: string,
  error: unknown,
): void {
  if (
    error instanceof ApiError &&
    !error.retryable &&
    error.status < 500 &&
    !isRecentAuthenticationRequired(error)
  ) {
    commandAttemptStore.resolve(purpose, commandID);
  }
}

export function isRecentAuthenticationRequired(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.status === 403 &&
    error.params?.reason === "reauthentication_required"
  );
}

function invalidUserLifecycleResponse(): TypeError {
  return new TypeError("invalid user lifecycle response");
}
