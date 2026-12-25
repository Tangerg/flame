import type { CustomThemeEditorInput } from "@flame/component-sdk";
import {
  CUSTOM_THEME,
  DEFAULT_CUSTOM_THEME,
  previewCustomTheme,
  useAppearance,
  useAppearanceEdit,
  WCAG_AA_TEXT,
} from "@/features/theme/public/appearance";
import { useT } from "@/lib/i18n/index";
import { SettingGroup } from "@flame/ui";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

export function InstalledCustomThemeEditor(props: InstalledComponentProps) {
  const preference = useAppearance((value) => value);
  const { setCustomTheme } = useAppearanceEdit();
  const t = useT();
  if (preference.theme !== CUSTOM_THEME) return null;

  const input: CustomThemeEditorInput = {
    colors: Object.freeze({ ...preference.customTheme }),
    defaults: Object.freeze({ ...DEFAULT_CUSTOM_THEME }),
    minimumContrast: WCAG_AA_TEXT,
    preview: (colors) => previewCustomTheme(colors, preference),
    apply: (colors) => !props.resources.aborted && setCustomTheme(colors),
  };
  return (
    <SettingGroup label={t("settings.customColors")}>
      <RenderingComponent {...props} input={input} />
    </SettingGroup>
  );
}
