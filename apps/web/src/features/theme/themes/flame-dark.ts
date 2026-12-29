import type { AppearancePreferencePort } from "@/features/theme/application/appearancePreference";
import { paletteThemePlugin } from "./paletteThemePlugin";
export default function createThemePlugin(preference: AppearancePreferencePort) {
  return paletteThemePlugin(preference, "flame.builtin.color-theme-dark", () => ({
    id: "dark",
    label: "settings.theme.dark",
    scheme: "dark",
    order: 0,
    palette: {},
  }));
}
