import { COLOR_SCHEMES, type Scheme } from "@/lib/appearance";
import {
  UI_FONT_SIZE_DEFAULT_PX,
  UI_FONT_SIZE_MAX_PX,
  UI_FONT_SIZE_MIN_PX,
} from "@flame/ui/typography";
import {
  LAB_KINDS,
  type LabLocale,
  type LabMotion,
  type LabShelf,
  type SceneVariant,
} from "./story";

export const LAB_PATH = "/lab/";
export const SCENE_REQUEST = "flame.lab.scene";
export const FIXTURE_DEFAULT_LOCALE = "en";
export const LAB_FONT_SIZES = Array.from(
  { length: UI_FONT_SIZE_MAX_PX - UI_FONT_SIZE_MIN_PX + 1 },
  (_, index) => UI_FONT_SIZE_MIN_PX + index,
);

/** `system` follows the desktop's scheme. */
export type LabTheme = Scheme | "system";

export interface LabAppearance {
  readonly theme: LabTheme;
  readonly locale: LabLocale;
  readonly motion: LabMotion;
  readonly fontSize: number;
}

export interface LabAddress extends LabAppearance {
  readonly shelf: LabShelf;
  readonly storyId: string | null;
  readonly variantId: string | null;
}

const DEFAULTS: LabAppearance = {
  theme: "system",
  locale: "zh-CN",
  motion: "full",
  fontSize: UI_FONT_SIZE_DEFAULT_PX,
};

const LAB_LOCALES: Readonly<Record<string, LabLocale>> = {
  en: "en",
  zh: "zh-CN",
  "zh-CN": "zh-CN",
};

export function readAppearance(query: URLSearchParams): LabAppearance {
  const fontSize = Number(query.get("font-size"));
  return {
    theme: COLOR_SCHEMES.find((scheme) => scheme === query.get("theme")) ?? DEFAULTS.theme,
    locale: LAB_LOCALES[query.get("locale") ?? ""] ?? DEFAULTS.locale,
    motion: query.get("motion") === "off" ? "off" : DEFAULTS.motion,
    fontSize: LAB_FONT_SIZES.includes(fontSize) ? fontSize : DEFAULTS.fontSize,
  };
}

export function readAddress({ search, hash }: Pick<URL, "search" | "hash">): LabAddress {
  const query = new URLSearchParams(search);
  return {
    ...readAppearance(query),
    shelf: LAB_KINDS.find((kind) => kind === query.get("shelf")) ?? "all",
    storyId: query.get("story"),
    variantId: hash.slice(1) || null,
  };
}

/** Names only what differs from the defaults, so a copied link stays short. */
export function addressURL({ shelf, storyId, variantId, ...appearance }: LabAddress): string {
  const query = new URLSearchParams();
  if (storyId) query.set("story", storyId);
  if (shelf !== "all") query.set("shelf", shelf);
  if (appearance.theme !== DEFAULTS.theme) query.set("theme", appearance.theme);
  if (appearance.locale !== DEFAULTS.locale) query.set("locale", appearance.locale);
  if (appearance.motion !== DEFAULTS.motion) query.set("motion", appearance.motion);
  if (appearance.fontSize !== DEFAULTS.fontSize) {
    query.set("font-size", String(appearance.fontSize));
  }
  const search = query.size ? `?${query}` : "";
  return `${LAB_PATH}${search}${variantId ? `#${variantId}` : ""}`;
}

export function sceneURL(
  { target }: SceneVariant,
  { locale, motion, fontSize }: LabAppearance,
  scheme: Scheme,
): string {
  const query = new URLSearchParams({
    fixture: target.fixture,
    state: target.state,
    theme: scheme,
    locale: locale === "zh-CN" ? "zh" : "en",
    motion,
    "font-size": String(fontSize),
  });
  if (target.fixture === "agent" && target.fileList) query.set("file-list", target.fileList);
  if (target.fixture === "workspace" && target.pane) query.set("pane", target.pane);
  return `${LAB_PATH}fixture.html?${query}`;
}

export function fixtureTheme(value: string | null): Scheme {
  return value === "dark" ? "dark" : "light";
}

export function fixtureColors(query: URLSearchParams) {
  const hex = (name: string) => {
    const value = query.get(name);
    return value !== null && /^#[\da-f]{6}$/i.test(value) ? value : undefined;
  };
  const accent = hex("accent");
  const contrastValue = query.get("contrast");
  const contrast =
    contrastValue !== null && Number.isFinite(Number(contrastValue))
      ? Math.min(100, Math.max(0, Number(contrastValue)))
      : undefined;
  const bg = hex("custom-bg");
  const fg = hex("custom-fg");
  return {
    ...(accent !== undefined ? { accent } : {}),
    ...(contrast !== undefined ? { contrast } : {}),
    ...(bg !== undefined && fg !== undefined
      ? { theme: "custom" as const, customTheme: { bg, fg } }
      : {}),
  };
}

/**
 * Only appearance follows a standalone scenario link. Inputs such as
 * stream-arrival or resume-ready are valid for specific snapshots.
 */
export function scenarioSearch(query: URLSearchParams, fixture: "agent" | "workspace") {
  const next = new URLSearchParams({ fixture });
  for (const key of [
    "locale",
    "theme",
    "motion",
    "font-size",
    "ui-font",
    "smoothing",
    "radius",
    "density",
    "layout",
    "stream-reveal",
    "accent",
    "contrast",
    "custom-bg",
    "custom-fg",
  ]) {
    const value = query.get(key);
    if (value !== null) next.set(key, value);
  }
  return next.toString();
}
