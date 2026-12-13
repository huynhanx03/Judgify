import { RARITY_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { entityIDSchema } from "@/lib/api/contracts";
import { voidSchema } from "@/lib/api/schema";
import {
  rarityListSchema,
  rarityPageSchema,
  raritySchema,
} from "@/lib/cultivation/catalog-schema";
import type { Paginated, QueryOptions } from "@/types/api";
import type { RarityResponse } from "@/types/cultivation";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

type CreateRarityInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  code: string;
  weight: number;
};

type UpdateRarityInput = {
  translations: CatalogTranslations;
  code?: string;
  weight?: number;
};

export const rarityService = {
  find(
    query: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<RarityResponse>> {
    return api<Paginated<RarityResponse>, QueryOptions>(RARITY_API.FIND, {
      method: "POST",
      body: query,
      signal,
      schema: rarityPageSchema,
    });
  },

  getAll(signal?: AbortSignal): Promise<RarityResponse[]> {
    return api<RarityResponse[], never>(RARITY_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: rarityListSchema,
    });
  },

  async create(data: CreateRarityInput): Promise<RarityResponse> {
    const { translations, ...body } = data;
    const created = await api<RarityResponse, typeof body>(RARITY_API.CREATE, {
      method: "POST",
      body,
      schema: raritySchema,
    });
    await saveCatalogTranslations("cultivation", {
      name: created.name_key ?? body.name_key,
      description: created.description_key ?? body.description_key,
    }, translations, false);
    return created;
  },

  async update(id: string, data: UpdateRarityInput): Promise<RarityResponse> {
    const { translations, ...body } = data;
    const updated = await api<RarityResponse, typeof body>(
      RARITY_API.UPDATE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body,
        schema: raritySchema,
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
      RARITY_API.DELETE(entityIDSchema.parse(id)),
      { method: "DELETE", schema: voidSchema },
    );
  },
};
