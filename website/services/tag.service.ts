import { api } from "@/lib/api/client";
import { TAG_API } from "@/constants/api/problem";
import type { Paginated, QueryOptions } from "@/types/api";
import type { Tag } from "@/types/tag";
import { entityIDSchema } from "@/lib/api/contracts";
import { voidSchema } from "@/lib/api/schema";
import {
  tagListSchema,
  tagPageSchema,
  tagSchema,
} from "@/lib/problems/public-problem-schema";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

export const tagService = {
  async find(
    query?: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<Tag>> {
    return api<Paginated<Tag>, QueryOptions>(TAG_API.FIND, {
      method: "POST",
      body: query ?? { pagination: { page: 1, page_size: 20 } },
      signal,
      schema: tagPageSchema,
    });
  },
  async getAll(signal?: AbortSignal): Promise<Tag[]> {
    return api<Tag[], never>(TAG_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: tagListSchema,
    });
  },
  async create(data: {
    name_key: string;
    translations: CatalogTranslations;
    element_ids?: string[];
  }): Promise<Tag> {
    const { translations, ...input } = data;
    const created = await api<Tag, typeof input>(TAG_API.CREATE, {
      method: "POST",
      body: {
        ...input,
        element_ids: input.element_ids?.map((id) => entityIDSchema.parse(id)),
      },
      schema: tagSchema,
    });
    await saveCatalogTranslations(
      "problem",
      { name: created.name_key ?? input.name_key },
      translations,
      false,
    );
    return created;
  },
  async update(id: string, data: {
    translations: CatalogTranslations;
    element_ids?: string[];
  }): Promise<Tag> {
    const { translations, ...input } = data;
    const updated = await api<Tag, typeof input>(
      TAG_API.UPDATE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body: {
          ...input,
          element_ids: input.element_ids?.map((elementID) =>
            entityIDSchema.parse(elementID),
          ),
        },
        schema: tagSchema,
      },
    );
    await saveCatalogTranslations(
      "problem",
      { name: updated.name_key! },
      translations,
      true,
    );
    return updated;
  },
  async delete(id: string): Promise<void> {
    await api<void, never>(TAG_API.DELETE(entityIDSchema.parse(id)), {
      method: "DELETE",
      schema: voidSchema,
    });
  },
};
