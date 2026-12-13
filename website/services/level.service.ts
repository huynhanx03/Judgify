import { LEVEL_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { entityIDSchema } from "@/lib/api/contracts";
import { voidSchema } from "@/lib/api/schema";
import {
  levelListSchema,
  levelPageSchema,
  levelSchema,
} from "@/lib/cultivation/catalog-schema";
import type { Paginated, QueryOptions } from "@/types/api";
import type { LevelResponse } from "@/types/cultivation";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

type CreateLevelInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  min_exp: number;
};

type UpdateLevelInput = {
  translations: CatalogTranslations;
  min_exp?: number;
};

export const levelService = {
  find(
    query: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<LevelResponse>> {
    return api<Paginated<LevelResponse>, QueryOptions>(LEVEL_API.FIND, {
      method: "POST",
      body: query,
      signal,
      schema: levelPageSchema,
    });
  },

  getAll(signal?: AbortSignal): Promise<LevelResponse[]> {
    return api<LevelResponse[], never>(LEVEL_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: levelListSchema,
    });
  },

  async create(data: CreateLevelInput): Promise<LevelResponse> {
    const { translations, ...body } = data;
    const created = await api<LevelResponse, typeof body>(LEVEL_API.CREATE, {
      method: "POST",
      body,
      schema: levelSchema,
    });
    await saveCatalogTranslations("cultivation", {
      name: created.name_key ?? body.name_key,
      description: created.description_key ?? body.description_key,
    }, translations, false);
    return created;
  },

  async update(id: string, data: UpdateLevelInput): Promise<LevelResponse> {
    const { translations, ...body } = data;
    const updated = await api<LevelResponse, typeof body>(
      LEVEL_API.UPDATE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body,
        schema: levelSchema,
      },
    );
    await saveCatalogTranslations("cultivation", {
      name: updated.name_key!,
      description: updated.description_key,
    }, translations, true);
    return updated;
  },

  async delete(id: string): Promise<void> {
    await api<void, never>(
      LEVEL_API.DELETE(entityIDSchema.parse(id)),
      { method: "DELETE", schema: voidSchema },
    );
  },
};
