import type { ReactNode } from "react";
import { installMarkdownCopy } from "@/features/chat/message/ui/markdown/markdownSelectionCopy";
import { ApplicationSurface } from "@/app/ApplicationSurface";
import { createTheme } from "@/features/theme/adapters/theme";
import { createAppearancePlugins } from "@/features/theme/index";
import { ThemeProvider } from "@/features/theme/public/theme";
import { defaultAppearance } from "@/features/theme/domain/appearance";
import { i18nPlugin } from "@/features/i18n/index";
import { LOCALE } from "@/features/i18n/public/extensionPoints";
import { selectLocale } from "@/features/i18n/application/localeSelection";
import { followLanguage } from "@/lib/i18n/index";
import { lookupExtensionByKey } from "@/extensions/selectors/extensions";
import { loadPluginsForTest, resetKernelForTest } from "@/test/kernel";
import { visualLocalePackages } from "./scenarios/localePackages";
import type { LabAppearance } from "./address";

type EnvironmentAppearance = Omit<LabAppearance, "locale"> & { readonly locale: string };

export async function createLabEnvironment(initial: EnvironmentAppearance) {
  const theme = createTheme(document, window);
  theme.store.setState({
    ...defaultAppearance(),
    theme: initial.theme,
    fontSize: initial.fontSize,
    motionScale: initial.motion === "off" ? 0 : 1,
  });
  await loadPluginsForTest(i18nPlugin, visualLocalePackages, ...createAppearancePlugins(theme));
  let disposed = false;

  async function update(next: EnvironmentAppearance) {
    if (disposed) return;
    const locale = lookupExtensionByKey(LOCALE, next.locale === "zh-CN" ? "zh" : next.locale);
    if (!locale) throw new Error(`Lab locale is unavailable: ${next.locale}`);
    theme.store.setState({
      theme: next.theme,
      motionScale: next.motion === "off" ? 0 : 1,
      fontSize: next.fontSize,
    });
    await selectLocale(locale);
  }

  await update(initial);
  const forgetLanguage = followLanguage(document);
  const disposeMarkdownCopy = installMarkdownCopy(document);

  return {
    update,
    Wrapper({ children }: { children: ReactNode }) {
      return (
        <ThemeProvider value={theme.access}>
          <ApplicationSurface>{children}</ApplicationSurface>
        </ThemeProvider>
      );
    },
    async dispose() {
      if (disposed) return;
      disposed = true;
      forgetLanguage();
      disposeMarkdownCopy();
      theme.dispose();
      await resetKernelForTest();
    },
  };
}

export type LabEnvironment = Awaited<ReturnType<typeof createLabEnvironment>>;
