import { SYSTEM_THEME } from "@/features/theme/kit/appearance";
import { type Scheme } from "@/lib/appearance";
import { type ColorThemeSpec } from "@/features/theme/public/types";
import { ThemeChoice } from "@flame/ui";
import { labelText, useT } from "@/lib/i18n/index";
import { COLOR_THEME } from "@/features/theme/public/extensionPoints";
import { useExtensionPoint } from "@/extensions/selectors/extensions";
import { DEFAULT_ACCENT } from "@/features/theme/public/appearance";
import { solidFill } from "@/features/theme/kit/scale";
import { APPEARANCE_FIELDS, useSettingsField } from "@/features/settings/public/fieldFocus";
import { useAppearance, useAppearanceEdit } from "@/features/theme/public/appearance";

// A theme paints over its scheme's built-in theme, the one the System choice paints.
function schemeTokens(themes: readonly ColorThemeSpec[], scheme: Scheme) {
  return themes.find((spec) => spec.id === scheme)?.tokens;
}

function previewTokens(spec: ColorThemeSpec, themes: readonly ColorThemeSpec[]) {
  const tokens = { ...schemeTokens(themes, spec.scheme), ...spec.tokens };
  return {
    background: tokens.background,
    surface: tokens.surface,
    accent: tokens.accent ?? solidFill(DEFAULT_ACCENT),
  };
}

export function ThemeSection() {
  const t = useT();
  const field = useSettingsField<HTMLButtonElement>(APPEARANCE_FIELDS.theme);
  const themes = useExtensionPoint(COLOR_THEME);
  const theme = useAppearance((s) => s.theme);
  const { setTheme } = useAppearanceEdit();

  return (
    <ThemeChoice
      {...field}
      value={themes.some(({ id }) => id === theme) ? theme : SYSTEM_THEME}
      onValueChange={setTheme}
      options={[
        {
          value: SYSTEM_THEME,
          label: t("settings.theme.system"),
          colors: {
            dark: schemeTokens(themes, "dark")?.background,
            light: schemeTokens(themes, "light")?.background,
          },
        },
        ...themes.map((spec) => ({
          value: spec.id,
          label: labelText(spec.label, t),
          colors: previewTokens(spec, themes),
        })),
      ]}
      search={{ label: t("settings.theme.search"), empty: t("settings.theme.search.none") }}
    />
  );
}
