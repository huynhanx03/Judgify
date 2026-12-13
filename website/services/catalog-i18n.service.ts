import { api, ApiError } from "@/lib/api/client";
import {
  arraySchema,
  optionalSchema,
  strictObjectSchema,
  stringSchema,
} from "@/lib/api/schema";

export type CatalogI18nDomain = "cultivation" | "problem";
export type CatalogLocale = "vi" | "en";

export interface CatalogTextTranslations {
  vi: string;
  en: string;
}

export interface CatalogTranslations {
  name: CatalogTextTranslations;
  description: CatalogTextTranslations;
}

interface TranslationEntry {
  domain: CatalogI18nDomain;
  key: string;
  locale: CatalogLocale;
  form: "other";
  value: string;
}

const translationEntrySchema = strictObjectSchema({
  domain: stringSchema({ minimumLength: 1, maximumLength: 64 }),
  key: stringSchema({ minimumLength: 1, maximumLength: 256 }),
  locale: stringSchema({ minimumLength: 2, maximumLength: 16 }),
  form: stringSchema({ minimumLength: 1, maximumLength: 16 }),
  value: stringSchema({ maximumLength: 16_384 }),
});

const translationPageSchema = strictObjectSchema({
  entries: arraySchema(translationEntrySchema, { maximumLength: 500 }),
  next: optionalSchema(stringSchema({ maximumLength: 512 })),
});

const localeValues: readonly CatalogLocale[] = ["vi", "en"];

function entriesPath(domain: CatalogI18nDomain): string {
  return `/v1/i18n/domains/${encodeURIComponent(domain)}/entries`;
}

export async function findCatalogTranslation(
  domain: CatalogI18nDomain,
  key: string,
  locale: CatalogLocale,
): Promise<string> {
  const query = new URLSearchParams({ locale, search: key, limit: "100" });
  const page = await api<ReturnType<typeof translationPageSchema.parse>, never>(
    `${entriesPath(domain)}?${query.toString()}`,
    {
      responseMode: "raw",
      schema: translationPageSchema,
    },
  );
  return page.entries.find(
    (entry) => entry.key === key && entry.locale === locale && entry.form === "other",
  )?.value ?? "";
}

export async function saveCatalogTranslations(
  domain: CatalogI18nDomain,
  keys: { name: string; description?: string },
  translations: CatalogTranslations,
  removeEmpty: boolean,
): Promise<void> {
  const entries = localeValues.flatMap((locale) => {
    const values: TranslationEntry[] = [{
      domain,
      key: keys.name,
      locale,
      form: "other",
      value: translations.name[locale].trim(),
    }];
    if (keys.description) {
      values.push({
        domain,
        key: keys.description,
        locale,
        form: "other",
        value: translations.description[locale].trim(),
      });
    }
    return values;
  });

  await Promise.all(entries.map((entry) => saveEntry(entry, removeEmpty)));
}

async function saveEntry(entry: TranslationEntry, removeEmpty: boolean): Promise<void> {
  if (entry.value === "") {
    if (!removeEmpty) return;
    const path = `${entriesPath(entry.domain)}/${encodeURIComponent(entry.key)}/${entry.locale}/${entry.form}`;
    try {
      await api<void, never>(path, {
        method: "DELETE",
        expectedStatus: 204,
      });
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) return;
      throw error;
    }
    return;
  }

  await api<void, TranslationEntry>(entriesPath(entry.domain), {
    method: "PUT",
    body: entry,
    expectedStatus: 204,
  });
}
