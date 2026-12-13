import { ELEMENT_API } from "@/constants/api/cultivation";
import { api } from "@/lib/api/client";
import { entityIDSchema } from "@/lib/api/contracts";
import { voidSchema } from "@/lib/api/schema";
import {
  elementListSchema,
  elementPageSchema,
  elementSchema,
} from "@/lib/cultivation/catalog-schema";
import type { Paginated, QueryOptions } from "@/types/api";
import type { ElementResponse } from "@/types/cultivation";
import {
  saveCatalogTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

type CreateElementInput = {
  name_key: string;
  description_key?: string;
  translations: CatalogTranslations;
  code: string;
};

type UpdateElementInput = {
  translations: CatalogTranslations;
  code?: string;
};

export const elementService = {
  find(
    query: QueryOptions,
    signal?: AbortSignal,
  ): Promise<Paginated<ElementResponse>> {
    return api<Paginated<ElementResponse>, QueryOptions>(ELEMENT_API.FIND, {
      method: "POST",
      body: query,
      signal,
      schema: elementPageSchema,
    });
  },

  getAll(signal?: AbortSignal): Promise<ElementResponse[]> {
    return api<ElementResponse[], never>(ELEMENT_API.FIND_ALL, {
      method: "GET",
      auth: "none",
      signal,
      schema: elementListSchema,
    });
  },

  async create(data: CreateElementInput): Promise<ElementResponse> {
    const { translations, ...body } = data;
    const created = await api<ElementResponse, typeof body>(ELEMENT_API.CREATE, {
      method: "POST",
      body,
      schema: elementSchema,
    });
    await saveCatalogTranslations("cultivation", {
      name: created.name_key ?? body.name_key,
      description: created.description_key ?? body.description_key,
    }, translations, false);
    return created;
  },

  async update(id: string, data: UpdateElementInput): Promise<ElementResponse> {
    const { translations, ...body } = data;
    const updated = await api<ElementResponse, typeof body>(
      ELEMENT_API.UPDATE(entityIDSchema.parse(id)),
      {
        method: "PUT",
        body,
        schema: elementSchema,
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
      ELEMENT_API.DELETE(entityIDSchema.parse(id)),
      { method: "DELETE", schema: voidSchema },
    );
  },
};
