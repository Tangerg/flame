import type { ColorThemeSpec, AccentSpec } from "./types";
import { defineExtensionPoint } from "@/extensions/contracts";
export const COLOR_THEME = defineExtensionPoint<ColorThemeSpec>({
  id: "flame.colorTheme",
  keying: "single",
});

export const ACCENT = defineExtensionPoint<AccentSpec>({
  id: "flame.accent",
  keying: "single",
});
