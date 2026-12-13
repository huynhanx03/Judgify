import { RANK_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { entityIDSchema } from "@/lib/api/contracts";
import { voidSchema } from "@/lib/api/schema";
import {
  rankListSchema,
  rankPageSchema,
  rankSchema,
} from "@/lib/cultivation/catalog-schema";
import type { Paginated, QueryOptions } from "@/types/api";
import type { RankResponse } from "@/types/cultivation";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

type CreateRankInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  min_rating: number;
};

type UpdateRankInput = {
  translations: CatalogTranslations;
  min_rating?: number;
};

export const rankService = {
  find(
    query: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<RankResponse>> {
    return api<Paginated<RankResponse>, QueryOptions>(RANK_API.FIND, {
      method: "POST",
      body: query,
      signal,
      schema: rankPageSchema,
    });
  },

  getAll(signal?: AbortSignal): Promise<RankResponse[]> {
    return api<RankResponse[], never>(RANK_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: rankListSchema,
    });
  },

  async create(data: CreateRankInput): Promise<RankResponse> {
    const { translations, ...body } = data;
    const created = await api<RankResponse, typeof body>(RANK_API.CREATE, {
      method: "POST",
      body,
      schema: rankSchema,
    });
    await saveCatalogTranslations("cultivation", {
      name: created.name_key ?? body.name_key,
      description: created.description_key ?? body.description_key,
    }, translations, false);
    return created;
  },

  async update(id: string, data: UpdateRankInput): Promise<RankResponse> {
    const { translations, ...body } = data;
    const updated = await api<RankResponse, typeof body>(
      RANK_API.UPDATE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body,
        schema: rankSchema,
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
      RANK_API.DELETE(entityIDSchema.parse(id)),
      { method: "DELETE", schema: voidSchema },
    );
  },
};
