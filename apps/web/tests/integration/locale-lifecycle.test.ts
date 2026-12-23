import { afterEach, beforeEach, expect, it, onTestFinished, vi } from "vitest";
import { startKernel, stopKernel } from "@/extensions/bootstrap";
import { definePlugin } from "@/extensions/definePlugin";
import { contributionsTo } from "@/extensions/kernel";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { createLocaleReconciler } from "@/features/i18n/public/locales";
import {
  activeLocale,
  mountLocaleBundle,
  retireProvisionalLocale,
  setLocale,
  t,
} from "@/lib/i18n/index";
import { readStoredDictionary } from "@/lib/i18n/dictionaryStorage";
import { LOCALE_STORAGE_KEY } from "@/lib/i18n/locale";

const chinese = { "common.copied": "已复制" };
const revisedChinese = { "common.copied": "复制完成" };
const french = { "common.copied": "Copié" };
const chineseOffered = new Set(["zh"]);

beforeEach(() => {
  vi.stubGlobal("localStorage", sessionStorage);
});

afterEach(() => {
  setLocale("en");
  retireProvisionalLocale(new Set());
  sessionStorage.clear();
  vi.unstubAllGlobals();
});

it("remembers a chosen language that is already active", () => {
  setLocale("en");
  sessionStorage.clear();
  setLocale("en");
  expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe("en");
});

it("keeps the chosen translation through withdrawal until the package catalog is known", () => {
  setLocale("zh");
  mountLocaleBundle("zh", "first", chinese)();
  expect(t("common.copied")).toBe(chinese["common.copied"]);

  retireProvisionalLocale(chineseOffered);
  expect(t("common.copied")).toBe(chinese["common.copied"]);

  const release = mountLocaleBundle("zh", "revised", revisedChinese);
  try {
    expect(t("common.copied")).toBe(revisedChinese["common.copied"]);
    expect(readStoredDictionary("zh")?.source).toBe("revised");
  } finally {
    release();
  }

  retireProvisionalLocale(new Set());
  expect(t("common.copied")).toBe("Copied");
  expect(activeLocale()).toBe("zh");
  expect(localStorage.getItem(LOCALE_STORAGE_KEY)).toBe("zh");
  expect(readStoredDictionary("zh")).toBeUndefined();
});

it("discards an inactive remembered translation and keeps the new selection's stored dictionary", () => {
  setLocale("zh");
  mountLocaleBundle("zh", "first", chinese)();
  const releaseFrench = mountLocaleBundle("fr", "french", french);
  try {
    setLocale("fr");
    retireProvisionalLocale(new Set(["fr"]));
    expect(t("common.copied")).toBe(french["common.copied"]);
    expect(readStoredDictionary("fr")?.source).toBe("french");
  } finally {
    setLocale("zh");
    releaseFrench();
  }
  expect(t("common.copied")).toBe("Copied");
  setLocale("fr");
  expect(t("common.copied")).toBe("Copied");
});

it("withdraws a retained dictionary when two sources are admitted for its language", async () => {
  setLocale("zh");
  let reconcile!: ReturnType<typeof createLocaleReconciler>;
  const reports: Error[] = [];
  const host = await startKernel([
    definePlugin({
      name: "test.locale-lifecycle",
      setup({ contributions }) {
        reconcile = createLocaleReconciler(contributions, (error) => {
          reports.push(error);
        });
      },
    }),
  ]);
  onTestFinished(() => stopKernel(host));
  const first = {
    key: "first",
    tag: "zh",
    title: "简体中文",
    load: async () => chinese,
  };
  await reconcile([first], chineseOffered);
  const locale = contributionsTo(LOCALE)
    .get()
    .find(({ value }) => value.id === "zh");
  if (!locale) throw new Error("locale source was not published");
  await locale.value.activate();
  expect(t("common.copied")).toBe(chinese["common.copied"]);

  const conflict = [first, { ...first, key: "duplicate", load: async () => revisedChinese }];
  await reconcile(conflict, chineseOffered);
  await reconcile(conflict, chineseOffered);
  expect(t("common.copied")).toBe("Copied");
  expect(activeLocale()).toBe("zh");
  expect(readStoredDictionary("zh")).toBeUndefined();
  expect(reports).toHaveLength(1);
});
