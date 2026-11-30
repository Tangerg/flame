import { useId } from "react";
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
import { SettingRow } from "@/ui/settings/SettingRow";
import { RenderingComponent, type InstalledComponentProps } from "./InstalledComponent";

export function InstalledCustomThemeEditor(props: InstalledComponentProps) {
  const preference = useAppearance((value) => value);
  const { setCustomTheme } = useAppearanceEdit();
  const t = useT();
  const labelId = useId();
  if (preference.theme !== CUSTOM_THEME) return null;

  const input: CustomThemeEditorInput = {
    labelId,
    colors: Object.freeze({ ...preference.customTheme }),
    defaults: Object.freeze({ ...DEFAULT_CUSTOM_THEME }),
    minimumContrast: WCAG_AA_TEXT,
    preview: (colors) => previewCustomTheme(colors, preference),
    apply: (colors) => !props.resources.aborted && setCustomTheme(colors),
  };
  return (
    <SettingRow label={t("settings.customColors")} labelId={labelId} align="start">
      <RenderingComponent {...props} input={input} />
    </SettingRow>
  );
}
