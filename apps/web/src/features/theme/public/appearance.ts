import { useSyncExternalStore } from "react";
import type { AppearanceEdit, AppearancePreference } from "@/features/theme/domain/appearance";
import { useTheme } from "./theme";
export function useAppearance<T>(select: (preference: AppearancePreference) => T): T {
  const { preference } = useTheme();
  return useSyncExternalStore(preference.subscribe, () => select(preference.read()));
}

export function useAppearanceEdit(): AppearanceEdit {
  return useTheme().preference.edit();
}
export {
  DEFAULT_ACCENT,
  DEFAULT_CUSTOM_THEME,
  PAPER_TEXTURES,
  STREAM_REVEALS,
} from "@/features/theme/domain/appearance";
export { retainThemeSelection } from "@/features/theme/application/themeScheme";
export { contributePaletteTheme } from "@/features/theme/application/paletteTheme";
export { CUSTOM_THEME, previewCustomTheme } from "@/features/theme/domain/customPalette";
export { WCAG_AA_TEXT } from "@/features/theme/domain/legibility";
