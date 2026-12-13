"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useSyncExternalStore, type ReactNode } from "react";
import { textForLocale } from "@/i18n/text";
import type { TextArguments, TextKey } from "@/i18n/types";

export type AppLanguage = "vi" | "en";
const STORAGE_KEY = "judgify-language";
const LANGUAGE_CHANGE_EVENT = "judgify:language-change";

function subscribeToLanguage(onChange: () => void) {
  window.addEventListener("storage", onChange);
  window.addEventListener(LANGUAGE_CHANGE_EVENT, onChange);
  return () => {
    window.removeEventListener("storage", onChange);
    window.removeEventListener(LANGUAGE_CHANGE_EVENT, onChange);
  };
}

function getStoredLanguage(): AppLanguage {
  return window.localStorage.getItem(STORAGE_KEY) === "en" ? "en" : "vi";
}

function getServerLanguage(): AppLanguage {
  return "vi";
}

function updateLanguage(language: AppLanguage) {
  window.localStorage.setItem(STORAGE_KEY, language);
  window.dispatchEvent(new Event(LANGUAGE_CHANGE_EVENT));
}

type LocaleContextValue = {
  language: AppLanguage;
  setLanguage: (language: AppLanguage) => void;
  t: <Key extends TextKey>(key: Key, ...args: TextArguments<Key>) => string;
};
const LocaleContext = createContext<LocaleContextValue | null>(null);

export function LocaleProvider({ children }: { children: ReactNode }) {
  const language = useSyncExternalStore(
    subscribeToLanguage,
    getStoredLanguage,
    getServerLanguage,
  );
  const setLanguage = useCallback((nextLanguage: AppLanguage) => {
    updateLanguage(nextLanguage);
  }, []);
  useEffect(() => {
    document.documentElement.lang = language;
  }, [language]);
  const t = useCallback(<Key extends TextKey>(key: Key, ...args: TextArguments<Key>) =>
    textForLocale(language, key, ...args), [language]);
  const value = useMemo(() => ({ language, setLanguage, t }), [language, setLanguage, t]);
  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

export function useLocale() {
  const value = useContext(LocaleContext);
  if (!value) throw new Error("useLocale must be used inside LocaleProvider");
  return value;
}
