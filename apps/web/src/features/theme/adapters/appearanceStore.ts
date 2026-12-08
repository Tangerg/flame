import { z } from "zod";
import { createStore } from "zustand/vanilla";
import { createJSONStorage, persist } from "zustand/middleware";
import { rehydrateOrDefault } from "@/lib/persistedStore";
import { type Paired } from "@/lib/persistedStore";
import {
  APP_LAYOUTS,
  DEFAULT_APP_LAYOUT,
  DEFAULT_CODE_FONT,
  defaultAppearance,
  PAPER_TEXTURES,
  STREAM_REVEALS,
  UI_DENSITY_MODES,
  type AppearanceEdit,
  type AppearancePreference,
} from "@/features/theme/kit/appearance";
import { APPEARANCE_STORAGE_KEY } from "@/features/theme/kit/documentTheme";
import { CUSTOM_THEME, previewCustomTheme } from "@/features/theme/kit/customPalette";

const HEX_COLOUR = z.string().regex(/^#[0-9a-fA-F]{6}$/);
const themeColors = z.object({ bg: HEX_COLOUR, fg: HEX_COLOUR });
const streamRevealMode = z.enum(STREAM_REVEALS);
const oldStreamReveal = z.object({ state: z.object({ streamReveal: streamRevealMode }) });

function readLegacyStreamReveal(storage: () => Storage) {
  try {
    const saved = storage().getItem("flame.stream-reveal");
    return oldStreamReveal.safeParse(JSON.parse(saved ?? "null")).data?.state.streamReveal;
  } catch (error) {
    if (
      error instanceof SyntaxError ||
      (error instanceof DOMException && error.name === "SecurityError")
    )
      return undefined;
    throw error;
  }
}

function normalizeCodeFont(family: string): string {
  return family === DEFAULT_CODE_FONT ? "" : family;
}

const appearancePersistSchema = z.object({
  theme: z.string(),
  visualStyle: z.string(),
  // Preferences stored before the layout choice existed keep the rest of their settings.
  layout: z.enum(APP_LAYOUTS).default(DEFAULT_APP_LAYOUT),
  accent: HEX_COLOUR,
  customTheme: themeColors,
  contrast: z.number(),
  uiFont: z.string(),
  codeFont: z.string().transform(normalizeCodeFont),
  fontSize: z.number().nullable(),
  codeFontSize: z.number().nullable(),
  fontSmoothing: z.boolean(),
  density: z.enum(UI_DENSITY_MODES),
  showActivitySteps: z.boolean().default(false),
  streamReveal: streamRevealMode.optional(),
  radiusScale: z.number(),
  motionScale: z.number(),
  paperTexture: z.enum(PAPER_TEXTURES),
  paperTextureStrength: z.number().int().min(1).max(5),
});

const _paired: Paired<AppearancePreference, z.infer<typeof appearancePersistSchema>> = true;

void _paired;

export function createAppearanceStore(storage: () => Storage) {
  const initial = defaultAppearance();
  initial.streamReveal = readLegacyStreamReveal(storage) ?? initial.streamReveal;
  return createStore<AppearancePreference & AppearanceEdit>()(
    persist(
      (set, get) => ({
        ...initial,

        setTheme: (theme) => set({ theme }),
        setVisualStyle: (visualStyle) => set({ visualStyle }),
        setLayout: (layout) => set({ layout }),
        setAccent: (accent) => set({ accent }),
        setCustomTheme: (requested) => {
          const colors = themeColors.parse(requested);
          const current = get();
          if (current.theme !== CUSTOM_THEME || !previewCustomTheme(colors, current).readable)
            return false;
          set({ customTheme: colors });
          return true;
        },
        setContrast: (contrast) => set({ contrast }),
        setUiFont: (uiFont) => set({ uiFont }),
        setCodeFont: (codeFont) => set({ codeFont: normalizeCodeFont(codeFont) }),
        setFontSize: (fontSize) => set({ fontSize }),
        setCodeFontSize: (codeFontSize) => set({ codeFontSize }),
        setFontSmoothing: (fontSmoothing) => set({ fontSmoothing }),
        setDensity: (density) => set({ density }),
        setShowActivitySteps: (showActivitySteps) => set({ showActivitySteps }),
        setStreamReveal: (streamReveal) => set({ streamReveal }),
        setRadiusScale: (radiusScale) => set({ radiusScale }),
        setMotionScale: (motionScale) => set({ motionScale }),
        setPaperTexture: (paperTexture) => set({ paperTexture }),
        setPaperTextureStrength: (paperTextureStrength) => set({ paperTextureStrength }),
      }),
      {
        name: APPEARANCE_STORAGE_KEY,
        storage: createJSONStorage(storage),
        merge: rehydrateOrDefault(
          APPEARANCE_STORAGE_KEY,
          appearancePersistSchema,
          ({ streamReveal, ...preferences }) => ({
            ...preferences,
            streamReveal: streamReveal ?? initial.streamReveal,
          }),
        ),
      },
    ),
  );
}
