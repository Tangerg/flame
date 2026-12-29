import { FLAME_ORANGE } from "@flame/brand-assets/color";
export type ColorThemeId = string;

export type VisualStyleId = string;

export const UI_DENSITY_MODES = ["compact", "comfortable", "spacious"] as const;

export type UiDensity = (typeof UI_DENSITY_MODES)[number];

export const DEFAULT_UI_DENSITY: UiDensity = "comfortable";

/** Islands inset the reading surfaces from a darker window floor; classic joins them at a seam. */
export const APP_LAYOUTS = ["islands", "classic"] as const;

export type AppLayout = (typeof APP_LAYOUTS)[number];

export const DEFAULT_APP_LAYOUT: AppLayout = "islands";

export const STREAM_REVEALS = ["smooth", "typewriter"] as const;

export type StreamReveal = (typeof STREAM_REVEALS)[number];

export const DEFAULT_CONTRAST = 25;

export const DEFAULT_CODE_FONT = "JetBrains Mono";

export const DEFAULT_ACCENT = FLAME_ORANGE;

export const DEFAULT_CUSTOM_THEME = { bg: "#0f1117", fg: "#e6e8ee" } as const;

export const PAPER_TEXTURES = ["off", "xuan", "cotton", "grain"] as const;

export type PaperTexture = (typeof PAPER_TEXTURES)[number];

const DEFAULT_PAPER_TEXTURE_STRENGTH = 3;

interface CustomTheme {
  bg: string;
  fg: string;
}

export interface AppearancePreference {
  theme: ColorThemeId;
  visualStyle: VisualStyleId;
  layout: AppLayout;
  accent: string;
  customTheme: CustomTheme;
  contrast: number;
  uiFont: string;
  codeFont: string;
  fontSize: number | null;
  codeFontSize: number | null;
  fontSmoothing: boolean;
  density: UiDensity;
  showActivitySteps: boolean;
  streamReveal: StreamReveal;
  radiusScale: number;
  motionScale: number;
  paperTexture: PaperTexture;
  paperTextureStrength: number;
}

export interface AppearanceEdit {
  setTheme: (theme: ColorThemeId) => void;
  setVisualStyle: (visualStyle: VisualStyleId) => void;
  setLayout: (layout: AppLayout) => void;
  setAccent: (accent: string) => void;
  setCustomTheme: (colors: Readonly<CustomTheme>) => boolean;
  setContrast: (contrast: number) => void;
  setUiFont: (font: string) => void;
  setCodeFont: (font: string) => void;
  setFontSize: (size: number | null) => void;
  setCodeFontSize: (size: number | null) => void;
  setFontSmoothing: (on: boolean) => void;
  setDensity: (density: UiDensity) => void;
  setShowActivitySteps: (show: boolean) => void;
  setStreamReveal: (mode: StreamReveal) => void;
  setRadiusScale: (scale: number) => void;
  setMotionScale: (scale: number) => void;
  setPaperTexture: (texture: PaperTexture) => void;
  setPaperTextureStrength: (strength: number) => void;
}

/** The theme that follows the operating system's light or dark scheme. */
export const SYSTEM_THEME = "system";

export function defaultAppearance(): AppearancePreference {
  return {
    theme: SYSTEM_THEME,
    visualStyle: "flame",
    layout: DEFAULT_APP_LAYOUT,
    accent: DEFAULT_ACCENT,
    customTheme: { ...DEFAULT_CUSTOM_THEME },
    contrast: DEFAULT_CONTRAST,
    uiFont: "",
    codeFont: "",
    fontSize: null,
    codeFontSize: null,
    fontSmoothing: true,
    density: DEFAULT_UI_DENSITY,
    showActivitySteps: false,
    streamReveal: "smooth",
    radiusScale: 1,
    motionScale: 1,
    paperTexture: "off",
    paperTextureStrength: DEFAULT_PAPER_TEXTURE_STRENGTH,
  };
}
