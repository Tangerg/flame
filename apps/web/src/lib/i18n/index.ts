import i18next, { type FormatterModule } from "i18next";
import { useCallback } from "react";
import { initReactI18next, useTranslation } from "react-i18next";
import { en } from "@/lib/i18n/locales/en";
import { withLocalStorage } from "@/lib/localStorage";
import { initialLocale, localeToBcp47, LOCALE_STORAGE_KEY, type Locale } from "./locale";
import { forgetStoredDictionary, readStoredDictionary, storeDictionary } from "./dictionaryStorage";
export { Trans } from "react-i18next";
export { browserLocale, localeToBcp47 } from "./locale";
export type { Locale } from "./locale";

const initial = initialLocale();
// The selected dictionary stays provisional when its package inventory is unknown,
// including at startup and during a Runtime interruption.
const stored = readStoredDictionary(initial);
let provisional: Locale | undefined = stored?.locale;
const mountedSources = new Map<Locale, string>();
const builtInDictionaries = import.meta.glob<Record<string, string>>(
  "../../../../../plugins/locale-*/package/io.github.tangerg.flame/messages.json",
  { import: "default" },
);

const numberFormats = new Map<string, Intl.NumberFormat>();

// Numbers read in the locale's digits; a caller passes a string to keep a value verbatim.
const numberFormatter: FormatterModule = {
  type: "formatter",
  init() {},
  add() {},
  addCached() {},
  format(value, _format, lng) {
    if (typeof value !== "number") return value;
    const locale = localeToBcp47(lng ?? getLocale());
    let format = numberFormats.get(locale);
    if (!format) {
      format = new Intl.NumberFormat(locale);
      numberFormats.set(locale, format);
    }
    return format.format(value);
  },
};

void i18next
  .use(numberFormatter)
  .use(initReactI18next)
  .init({
    resources: {
      en: { translation: en },
      ...(stored ? { [stored.locale]: { translation: stored.messages } } : {}),
    },
    lng: initial,
    fallbackLng: "en",
    react: { bindI18nStore: "added removed" },
    keySeparator: false,
    nsSeparator: false,
    interpolation: { escapeValue: false, alwaysFormat: true },
    returnNull: false,
  });

/**
 * Languages come from the Runtime's packages, and a window that has never reached one
 * has none. It starts from the copy its own build took of them.
 */
export async function prepareLanguage(): Promise<void> {
  if (stored || initial === "en") return;
  const folder = `/locale-${initial.toLowerCase()}/`;
  const path = Object.keys(builtInDictionaries).find((path) => path.includes(folder));
  if (!path) return;
  const messages = await builtInDictionaries[path]!();
  provisional = initial;
  i18next.addResourceBundle(initial, "translation", messages);
}

/** The page says which language it is in, now and after each change of it. */
export function followLanguage({ documentElement }: Document): () => void {
  const say = () => {
    documentElement.lang = localeToBcp47(getLocale());
  };
  say();
  i18next.on("languageChanged", say);
  return () => i18next.off("languageChanged", say);
}

function getLocale(): Locale {
  return i18next.language ?? i18next.resolvedLanguage ?? "en";
}

export function activeLocale(): Locale {
  return getLocale();
}

export function setLocale(loc: Locale): void {
  // Choosing the detected language is still a choice that outlives a change of it.
  withLocalStorage((storage) => storage.setItem(LOCALE_STORAGE_KEY, loc));
  if (loc === getLocale()) return;
  void i18next.changeLanguage(loc);
  dropProvisionalLocale();
  rememberActiveDictionary(loc);
}

function rememberActiveDictionary(locale: Locale): void {
  const source = mountedSources.get(locale);
  if (source === undefined) {
    forgetStoredDictionary();
    return;
  }
  storeDictionary({
    locale,
    source,
    messages: i18next.getResourceBundle(locale, "translation") as Record<string, string>,
  });
}

type CatalogKey = keyof typeof en;
type PluralForm = "zero" | "one" | "two" | "few" | "many" | "other";
export type MessageKey = CatalogKey extends infer K
  ? K extends `${infer Base}_${PluralForm}`
    ? Base
    : K
  : never;

export function t(key: MessageKey, params?: Record<string, string | number>): string {
  return params === undefined ? i18next.t(key) : i18next.t(key, params);
}

export function isMessageKey(key: string): key is MessageKey {
  return Object.hasOwn(en, key);
}

/**
 * Built-in contributions name a catalog message; installed packages supply text
 * they already localized.
 */
export type Label = MessageKey | { readonly text: string };

export function labelText(label: Label, translate: Translate = t): string {
  return typeof label === "string" ? translate(label) : label.text;
}

export type Translate = typeof t;

export function useLocale(): Locale {
  const { i18n } = useTranslation();
  return i18n.language ?? i18n.resolvedLanguage ?? "en";
}

export function useT(): typeof t {
  const { t: translate } = useTranslation();
  return useCallback<typeof t>(
    (key, params) => (params === undefined ? translate(key) : translate(key, params)),
    [translate],
  );
}

export function mountLocaleBundle(
  locale: Locale,
  source: string,
  dict: Record<string, string>,
): () => void {
  if (locale === provisional) dropProvisionalLocale();
  if (i18next.hasResourceBundle(locale, "translation")) {
    throw new Error(`locale "${locale}" already has a dictionary`);
  }
  i18next.addResourceBundle(locale, "translation", dict);
  mountedSources.set(locale, source);
  if (locale === getLocale()) rememberActiveDictionary(locale);
  return () => {
    mountedSources.delete(locale);
    if (locale === getLocale()) {
      provisional = locale;
    } else {
      i18next.removeResourceBundle(locale, "translation");
    }
  };
}

export function retireProvisionalLocale(available: ReadonlySet<Locale>): void {
  if (provisional === undefined || available.has(provisional)) return;
  forgetStoredDictionary();
  dropProvisionalLocale();
}

function dropProvisionalLocale(): void {
  const locale = provisional;
  if (locale === undefined) return;
  provisional = undefined;
  i18next.removeResourceBundle(locale, "translation");
}
