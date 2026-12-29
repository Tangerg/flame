import type { AppearanceProjection } from "@/lib/appearance";
import type { AppearancePreferencePort } from "./appearancePreference";
import type { SystemAppearance } from "./systemAppearance";
import type { FontAvailability } from "@/features/theme/application/preferences/systemFonts";
export interface ThemeAccess {
  preference: AppearancePreferencePort;
  system: SystemAppearance;
  fonts: FontAvailability;
  appearance: AppearanceProjection;
}
