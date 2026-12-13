import { api } from "@/lib/api/client";
import { DIFFICULTY_API } from "@/constants/api/problem";
import type { Paginated, QueryOptions } from "@/types/api";
import type { DifficultyResponse } from "@/types/difficulty";
import { entityIDSchema } from "@/lib/api/contracts";
import {
  difficultyListSchema,
  difficultyPageSchema,
  difficultySchema,
} from "@/lib/problems/public-problem-schema";
import { voidSchema } from "@/lib/api/schema";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

export const difficultyService = {
  async find(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<DifficultyResponse>> {
    return api<Paginated<DifficultyResponse>, QueryOptions>(
      DIFFICULTY_API.FIND,
      {
        method: "POST",
        body: query ?? { pagination: { page: 1, page_size: 20 } },
        signal,
        schema: difficultyPageSchema,
      },
    );
  },
  async getAll(signal?: AbortSignal): Promise<DifficultyResponse[]> {
    return api<DifficultyResponse[], never>(DIFFICULTY_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: difficultyListSchema,
    });
  },
  async create(data: {
    name_key: string;
    description_key?: string;
    translations: CatalogTranslations;
    level: number;
    exp_reward?: number;
  }): Promise<DifficultyResponse> {
    const { translations, ...body } = data;
    const created = await api<DifficultyResponse, typeof body>(DIFFICULTY_API.CREATE, {
      method: "POST",
      body,
      schema: difficultySchema,
    });
    await saveCatalogTranslations("problem", {
      name: created.name_key ?? body.name_key,
      description: created.description_key ?? body.description_key,
    }, translations, false);
    return created;
  },
  async update(
    id: string,
    data: {
      translations: CatalogTranslations;
      level?: number;
      exp_reward?: number;
    }
  ): Promise<DifficultyResponse> {
    const { translations, ...body } = data;
    const updated = await api<DifficultyResponse, typeof body>(
      DIFFICULTY_API.UPDATE(entityIDSchema.parse(id)),
      { method: "PUT", body, schema: difficultySchema },
    );
    await saveCatalogTranslations("problem", {
      name: updated.name_key!,
      description: updated.description_key,
    }, translations, true);
    return updated;
  },
  async delete(id: string): Promise<void> {
    await api<void, never>(DIFFICULTY_API.DELETE(entityIDSchema.parse(id)), {
      method: "DELETE",
      schema: voidSchema,
    });
  },
};
