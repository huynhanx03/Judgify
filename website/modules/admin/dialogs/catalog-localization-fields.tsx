"use client";

import { useEffect, useState } from "react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ADMIN_TEXT } from "@/constants/admin-text";
import {
  findCatalogTranslation,
  type CatalogI18nDomain,
  type CatalogLocale,
  type CatalogTextTranslations,
  type CatalogTranslations,
} from "@/services/catalog-i18n.service";

export interface CatalogLocalizedEntity {
  id: string;
  name: string;
  name_key?: string;
  description?: string;
  description_key?: string;
}

interface CatalogLocalizationDraft {
  nameKey: string;
  descriptionKey: string;
  translations: CatalogTranslations;
}

function initialDraft(editing: CatalogLocalizedEntity | null): CatalogLocalizationDraft {
  return {
    nameKey: editing?.name_key ?? "",
    descriptionKey: editing?.description_key ?? "",
    translations: {
      name: { vi: editing?.name ?? "", en: "" },
      description: { vi: editing?.description ?? "", en: "" },
    },
  };
}

export function useCatalogLocalization(
  domain: CatalogI18nDomain,
  namespace: string,
  editing: CatalogLocalizedEntity | null,
) {
  const [draft, setDraft] = useState(() => initialDraft(editing));
  const [isLoading, setIsLoading] = useState(Boolean(editing));
  const [loadFailed, setLoadFailed] = useState(false);

  useEffect(() => {
    let active = true;
    setDraft(initialDraft(editing));
    setLoadFailed(false);
    setIsLoading(Boolean(editing));
    if (!editing) return () => { active = false; };
    if (!editing.name_key) {
      setLoadFailed(true);
      setIsLoading(false);
      return () => { active = false; };
    }

    const load = async () => {
      try {
        const locales: readonly CatalogLocale[] = ["vi", "en"];
        const nameValues = await Promise.all(
          locales.map((locale) => findCatalogTranslation(domain, editing.name_key!, locale)),
        );
        const descriptionValues = editing.description_key
          ? await Promise.all(
              locales.map((locale) => findCatalogTranslation(domain, editing.description_key!, locale)),
            )
          : ["", ""];
        if (!active) return;
        setDraft((current) => ({
          ...current,
          translations: {
            name: {
              vi: nameValues[0] || editing.name,
              en: nameValues[1],
            },
            description: {
              vi: descriptionValues[0] || editing.description || "",
              en: descriptionValues[1],
            },
          },
        }));
      } catch {
        if (active) setLoadFailed(true);
      } finally {
        if (active) setIsLoading(false);
      }
    };
    void load();
    return () => { active = false; };
  }, [domain, editing?.id, editing?.name_key, editing?.description_key, editing?.name, editing?.description]);

  const nameKeyValid = new RegExp(
    `^${namespace}\\.[a-z0-9_-]+(?:\\.[a-z0-9_-]+)*\\.name$`,
  ).test(draft.nameKey);
  const descriptionKeyValid =
    draft.descriptionKey === "" ||
    new RegExp(`^${namespace}\\.[a-z0-9_-]+(?:\\.[a-z0-9_-]+)*\\.description$`).test(
      draft.descriptionKey,
    );
  const descriptionHasText = Object.values(draft.translations.description).some(
    (value) => value.trim() !== "",
  );
  const valid =
    nameKeyValid &&
    descriptionKeyValid &&
    (!descriptionHasText || draft.descriptionKey !== "") &&
    draft.translations.name.vi.trim() !== "" &&
    !isLoading &&
    !loadFailed;

  function setKey(field: "nameKey" | "descriptionKey", value: string) {
    setDraft((current) => ({ ...current, [field]: value.trim().toLowerCase() }));
  }

  function setText(
    field: "name" | "description",
    locale: CatalogLocale,
    value: string,
  ) {
    setDraft((current) => ({
      ...current,
      translations: {
        ...current.translations,
        [field]: { ...current.translations[field], [locale]: value },
      },
    }));
  }

  return {
    draft,
    isLoading,
    loadFailed,
    valid,
    setKey,
    setText,
  };
}

interface CatalogLocalizationFieldsProps {
  localization: ReturnType<typeof useCatalogLocalization>;
  editing: boolean;
  disabled?: boolean;
}

export function CatalogLocalizationFields({
  localization,
  editing,
  disabled = false,
}: CatalogLocalizationFieldsProps) {
  const inputDisabled = disabled || localization.isLoading;
  return (
    <section className="space-y-4 rounded-md border p-4" aria-label={ADMIN_TEXT.CATALOG_I18N.SECTION}>
      <div className="space-y-1">
        <h3 className="text-sm font-semibold">{ADMIN_TEXT.CATALOG_I18N.SECTION}</h3>
        <p className="text-xs text-muted-foreground">
          {editing
            ? ADMIN_TEXT.CATALOG_I18N.UPDATE_HELP
            : ADMIN_TEXT.CATALOG_I18N.CREATE_HELP}
        </p>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-2">
          <Label htmlFor="catalog-name-key">{ADMIN_TEXT.CATALOG_I18N.NAME_KEY}</Label>
          <Input
            id="catalog-name-key"
            value={localization.draft.nameKey}
            onChange={(event) => localization.setKey("nameKey", event.target.value)}
            readOnly={editing}
            disabled={inputDisabled}
            maxLength={128}
            aria-invalid={!editing && localization.draft.nameKey !== "" && !localization.valid}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="catalog-description-key">{ADMIN_TEXT.CATALOG_I18N.DESCRIPTION_KEY}</Label>
          <Input
            id="catalog-description-key"
            value={localization.draft.descriptionKey}
            onChange={(event) => localization.setKey("descriptionKey", event.target.value)}
            readOnly={editing}
            disabled={inputDisabled}
            maxLength={128}
          />
        </div>
      </div>
      {localization.loadFailed && (
        <p role="alert" className="text-sm text-destructive">
          {ADMIN_TEXT.CATALOG_I18N.LOAD_ERROR}
        </p>
      )}
      <div className="grid gap-4 sm:grid-cols-2">
        <TranslationFields
          title={ADMIN_TEXT.CATALOG_I18N.NAME_TRANSLATION}
          values={localization.draft.translations.name}
          onChange={(locale, value) => localization.setText("name", locale, value)}
          disabled={inputDisabled}
          required
        />
        <TranslationFields
          title={ADMIN_TEXT.CATALOG_I18N.DESCRIPTION_TRANSLATION}
          values={localization.draft.translations.description}
          onChange={(locale, value) => localization.setText("description", locale, value)}
          disabled={inputDisabled || !localization.draft.descriptionKey}
        />
      </div>
    </section>
  );
}

function TranslationFields({
  title,
  values,
  onChange,
  disabled,
  required = false,
}: {
  title: string;
  values: CatalogTextTranslations;
  onChange: (locale: CatalogLocale, value: string) => void;
  disabled: boolean;
  required?: boolean;
}) {
  return (
    <fieldset className="space-y-3">
      <legend className="text-sm font-medium">{title}</legend>
      <div className="space-y-2">
        <Label htmlFor={`translation-vi-${title}`}>{ADMIN_TEXT.CATALOG_I18N.VIETNAMESE}</Label>
        <Input
          id={`translation-vi-${title}`}
          value={values.vi}
          onChange={(event) => onChange("vi", event.target.value)}
          disabled={disabled}
          required={required}
        />
      </div>
      <div className="space-y-2">
        <Label htmlFor={`translation-en-${title}`}>{ADMIN_TEXT.CATALOG_I18N.ENGLISH}</Label>
        <Input
          id={`translation-en-${title}`}
          value={values.en}
          onChange={(event) => onChange("en", event.target.value)}
          disabled={disabled}
        />
      </div>
    </fieldset>
  );
}
