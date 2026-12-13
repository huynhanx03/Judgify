import { MATERIAL_API } from "@/constants/api/material";
import { commandPurpose } from "@/lib/api/command-purpose";
import { entityIDSchema } from "@/lib/api/contracts";
import { api } from "@/lib/api/client";
import { runIdempotentCommand } from "@/lib/api/idempotent-command";
import { voidSchema, type Schema } from "@/lib/api/schema";
import {
  adminMaterialSearchRequestSchema,
  adminMaterialSearchResponseSchema,
  createMaterialRequestSchema,
  materialArticleListSchema,
  materialArticleSchema,
  materialMutationReceiptSchema,
  materialSearchResponseSchema,
  materialVersionPageSchema,
  materialVersionResponseSchema,
  recordMaterialViewResponseSchema,
  updateMaterialRequestSchema,
} from "@/lib/materials/public-material-schema";
import type { Paginated, QueryOptions } from "@/types/api";
import type {
  AdminMaterialSearchRequest,
  CreateMaterialRequest,
  MaterialArticle,
  MaterialMutationReceipt,
  MaterialSearchRequest,
  MaterialSearchResponse,
  MaterialVersion,
  MaterialVersionPage,
  UpdateMaterialRequest,
} from "@/types/material";

const maximumCursorQueries = 32;
const adminCursors = new Map<string, string[]>();

async function mutate<TBody extends object>(
  namespace: string,
  path: string,
  method: "POST" | "PUT",
  body: TBody,
): Promise<MaterialMutationReceipt> {
  const purpose = await commandPurpose(namespace, [path, method, body]);
  return runIdempotentCommand(purpose, (commandID) => {
    const command = { ...body, command_id: commandID };
    return api<MaterialMutationReceipt, typeof command>(path, {
      method,
      body: command,
      idempotencyKey: commandID,
      schema: materialMutationReceiptSchema,
    });
  });
}

async function findAdminCursorPage(
  request: AdminMaterialSearchRequest,
  signal?: AbortSignal,
): Promise<MaterialSearchResponse> {
  return api<MaterialSearchResponse, AdminMaterialSearchRequest>(MATERIAL_API.FIND_ADMIN, {
    method: "POST",
    body: adminMaterialSearchRequestSchema.parse(request),
    signal,
    schema: adminMaterialSearchResponseSchema,
  });
}

export const materialService = {
  async findForPublic(
    request: MaterialSearchRequest,
    signal?: AbortSignal,
  ): Promise<MaterialSearchResponse> {
    return api<MaterialSearchResponse, MaterialSearchRequest>(MATERIAL_API.FIND, {
      method: "POST",
      body: request,
      signal,
      schema: materialSearchResponseSchema,
      auth: "none",
    });
  },

  async getPublic(id: string, signal?: AbortSignal): Promise<MaterialArticle> {
    return api<MaterialArticle, never>(MATERIAL_API.GET(entityIDSchema.parse(id)), {
      method: "GET",
      signal,
      schema: materialArticleSchema,
      auth: "none",
    });
  },

  async related(id: string, signal?: AbortSignal): Promise<MaterialArticle[]> {
    return api<MaterialArticle[], never>(MATERIAL_API.RELATED(entityIDSchema.parse(id)), {
      method: "GET",
      signal,
      schema: materialArticleListSchema,
      auth: "none",
    });
  },

  async recordView(id: string, signal?: AbortSignal): Promise<{ counted: boolean }> {
    return api<{ counted: boolean }, never>(MATERIAL_API.RECORD_VIEW(entityIDSchema.parse(id)), {
      method: "POST",
      signal,
      schema: recordMaterialViewResponseSchema,
    });
  },

  async findForAdmin(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<MaterialArticle>> {
    const filters = query?.filters ?? [];
    const text = filters.find((filter) => filter.type === "search")?.value;
    const tagID = filters.find((filter) => filter.key === "tag_id")?.value;
    const difficultyID = filters.find((filter) => filter.key === "difficulty_id")?.value;
    const rawStatus = filters.find((filter) => filter.key === "status")?.value;
    const status = rawStatus === "0" || rawStatus === 0
      ? 0
      : rawStatus === "1" || rawStatus === 1
        ? 1
        : undefined;
    const page = query?.pagination?.page ?? 1;
    const pageSize = query?.pagination?.page_size ?? 10;
    const key = JSON.stringify({
      text: typeof text === "string" ? text.trim() : "",
      tagID: typeof tagID === "string" ? tagID : "",
      difficultyID: typeof difficultyID === "string" ? difficultyID : "",
      status,
      pageSize,
    });
    if (page === 1) adminCursors.delete(key);
    const cursors = adminCursors.get(key) ?? [""];
    const cursor = cursors[page - 1];
    if (cursor === undefined) throw new TypeError("admin material cursor is unavailable");

    const response = await findAdminCursorPage({
      ...(typeof text === "string" && text.trim() ? { text: text.trim() } : {}),
      ...(typeof tagID === "string" && tagID ? { tag_ids: [entityIDSchema.parse(tagID)] } : {}),
      ...(typeof difficultyID === "string" && difficultyID
        ? { difficulty_id: entityIDSchema.parse(difficultyID) }
        : {}),
      ...(status === undefined ? {} : { status }),
      ...(cursor ? { cursor } : {}),
      limit: pageSize,
    }, signal);

    if (response.next_cursor) cursors[page] = response.next_cursor;
    else cursors.length = page;
    adminCursors.set(key, cursors);
    if (adminCursors.size > maximumCursorQueries) {
      const oldest = adminCursors.keys().next().value;
      if (oldest !== undefined) adminCursors.delete(oldest);
    }
    const hasNext = Boolean(response.next_cursor);
    return {
      records: response.records,
      pagination: {
        current_page: page,
        page_size: pageSize,
        total_pages: hasNext ? page + 1 : page,
        total_items: (page - 1) * pageSize + response.records.length + (hasNext ? 1 : 0),
        has_next: hasNext,
        has_prev: page > 1,
      },
    };
  },

  async getAdmin(id: string, signal?: AbortSignal): Promise<MaterialArticle> {
    return api<MaterialArticle, never>(MATERIAL_API.GET_ADMIN(entityIDSchema.parse(id)), {
      method: "GET",
      signal,
      schema: materialArticleSchema,
    });
  },

  async findVersions(id: string, cursor?: string, signal?: AbortSignal): Promise<MaterialVersionPage> {
    const params = new URLSearchParams({ limit: "100" });
    if (cursor) params.set("cursor", cursor);
    const materialID = entityIDSchema.parse(id);
    return api<MaterialVersionPage, never>(`${MATERIAL_API.VERSIONS(materialID)}?${params}`, {
      method: "GET",
      signal,
      schema: materialVersionPageSchema,
    });
  },

  async getVersion(id: string, versionID: string, signal?: AbortSignal): Promise<MaterialVersion> {
    return api<MaterialVersion, never>(MATERIAL_API.VERSION(
      entityIDSchema.parse(id), entityIDSchema.parse(versionID),
    ), { method: "GET", signal, schema: materialVersionResponseSchema });
  },

  async create(data: CreateMaterialRequest): Promise<MaterialMutationReceipt> {
    const body = createMaterialRequestSchema.parse(data);
    return mutate("material-create", MATERIAL_API.CREATE, "POST", body);
  },

  async update(id: string, data: UpdateMaterialRequest): Promise<MaterialMutationReceipt> {
    const body = updateMaterialRequestSchema.parse(data);
    return mutate("material-save", MATERIAL_API.UPDATE(entityIDSchema.parse(id)), "PUT", body);
  },

  async archive(id: string, expectedVersion: number): Promise<MaterialMutationReceipt> {
    return mutate("material-archive", MATERIAL_API.ARCHIVE(entityIDSchema.parse(id)), "POST", {
      expected_version: expectedVersion,
    });
  },

  async restore(id: string, expectedVersion: number): Promise<MaterialMutationReceipt> {
    return mutate("material-restore", MATERIAL_API.RESTORE(entityIDSchema.parse(id)), "POST", {
      expected_version: expectedVersion,
    });
  },

  async rollback(
    id: string,
    versionID: string,
    expectedVersion: number,
  ): Promise<MaterialMutationReceipt> {
    return mutate("material-rollback", MATERIAL_API.ROLLBACK(entityIDSchema.parse(id)), "POST", {
      version_id: entityIDSchema.parse(versionID),
      expected_version: expectedVersion,
    });
  },
};
