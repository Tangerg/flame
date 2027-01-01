import type { AppearancePreferencePort } from "@/features/theme/application/appearancePreference";
import { customPalette } from "@/features/theme/domain/customPalette";
import { paletteThemePlugin } from "./paletteThemePlugin";
export default function createThemePlugin(preference: AppearancePreferencePort) {
  return paletteThemePlugin(preference, "flame.builtin.custom-theme", ({ customTheme }) =>
    customPalette(customTheme),
  );
}
