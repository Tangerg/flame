import { createContext, use, useMemo } from "react";
import type {
  CodeActionLabels,
  EvidenceImageLabels,
  ImportFieldLabels,
  PageDirection,
} from "@flame/ui";
import { en } from "./locales/en";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { de } from "./locales/de";

export type Catalog = Readonly<Record<string, string>>;
type Catalogs = Readonly<Record<string, Catalog>>;

export type Translate = (
  key: string,
  params?: Readonly<Record<string, string | number>>,
) => string;

// Wordings that mean the same in every view, under common.* keys. A plugin's
// own catalog holds only what is particular to it.
const COMMON: Catalogs = { en, zh, "zh-TW": zhTW, ja, ko, es, fr, de };

/** The host's words for keys that no catalog has: the codes of the Runtime, as `rpcError.*`. */
export const HostWordings = createContext<(key: string) => string | undefined>(
  () => undefined,
);

const inLocale = <Entry>(
  entries: Readonly<Record<string, Entry>>,
  locale: string,
): Entry | undefined => entries[locale] ?? entries[locale.split("-")[0]!];

/** A title or description that its author also gave in other languages. */
export const localizedText = (
  text: string,
  translations: Readonly<Record<string, string>> | undefined,
  locale: string,
): string => (translations && inLocale(translations, locale)) ?? text;

/**
 * Mirrors the host i18next conventions: flat dotted keys, {{name}}
 * interpolation with numbers in the locale's digits (pass a string to keep a
 * value verbatim), _one/_other plural suffixes via Intl.PluralRules on
 * `count`, with en as reference and fallback.
 */
export function createTranslator(
  catalogs: Catalogs,
  locale: string,
  host?: (key: string) => string | undefined,
): Translate {
  const base = { ...COMMON.en, ...catalogs.en };
  const active: Catalog = {
    ...inLocale(COMMON, locale),
    ...inLocale(catalogs, locale),
  };
  const plural =
    typeof Intl !== "undefined" && "PluralRules" in Intl
      ? new Intl.PluralRules(locale)
      : undefined;
  const numbers =
    typeof Intl !== "undefined" ? new Intl.NumberFormat(locale) : undefined;
  return (key, params) => {
    let lookup = key;
    if (params && typeof params.count === "number") {
      const category = plural ? plural.select(params.count) : "other";
      const suffixed = `${key}_${category}`;
      lookup =
        active[suffixed] !== undefined || base[suffixed] !== undefined
          ? suffixed
          : `${key}_other`;
    }
    const template =
      active[lookup] ??
      base[lookup] ??
      active[key] ??
      base[key] ??
      host?.(key) ??
      key;
    return params
      ? template.replace(/\{\{(\w+)\}\}/g, (whole, name: string) => {
          if (!(name in params)) return whole;
          const value = params[name];
          return typeof value === "number" && numbers
            ? numbers.format(value)
            : String(value);
        })
      : template;
  };
}

export function useTranslator(catalogs: Catalogs, locale: string): Translate {
  const host = use(HostWordings);
  return useMemo(
    () => createTranslator(catalogs, locale, host),
    [catalogs, locale, host],
  );
}

export function codeLabels(
  t: Translate,
  copy = t("common.copyCode"),
): CodeActionLabels {
  return {
    copy,
    copied: t("common.copied"),
    wrap: t("common.wrap"),
    unwrap: t("common.unwrap"),
  };
}

export function importLabels(t: Translate): ImportFieldLabels {
  return {
    choose: t("common.chooseFile"),
    remove: t("common.removeFile"),
    drop: t("common.file.drop"),
    unavailable: t("common.file.unavailable"),
    single: t("common.file.single"),
    unsupported: t("common.file.unsupported"),
  };
}

/** Previous and next page controls in the current language. */
export function pageLabels(t: Translate): Record<PageDirection, string> {
  return { previous: t("common.previousPage"), next: t("common.nextPage") };
}

export function imageLabels(t: Translate): EvidenceImageLabels {
  return {
    view: t("common.image.view"),
    close: t("common.image.close"),
    fit: t("common.image.fit"),
    actualSize: t("common.image.actualSize"),
    zoomIn: t("common.image.zoomIn"),
    zoomOut: t("common.image.zoomOut"),
    description: t("common.image.description"),
  };
}
