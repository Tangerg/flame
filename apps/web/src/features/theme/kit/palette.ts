import { type Scheme } from "@/lib/appearance";
import { type Label } from "@/lib/i18n/index";
import { type ColorThemeSpec } from "@/features/theme/public/types";
import { type AppLayout, type AppearancePreference } from "@/features/theme/kit/appearance";
import { interpolate, rgbColor } from "@/features/theme/kit/color";
import {
  WCAG_AA_TEXT,
  compositeColor,
  contrastRatio,
  controlEdge,
  focusRing,
  legibleMix,
  relativeLuminance,
  type ContrastColor,
  type RgbColor,
} from "@/features/theme/kit/legibility";
import { mixOklab } from "@/features/theme/kit/oklab";
import { paperTextureBackgrounds } from "@/features/theme/kit/paperTexture";
import {
  hueScale,
  neutralScale,
  solidFill,
  solidInk,
  step,
  type Scale,
} from "@/features/theme/kit/scale";
import {
  SCHEME_ICON,
  depthStep,
  inkTrackingMix,
  inkTracksLadder,
} from "@/features/theme/kit/tokens";
interface ThemePalette {
  background?: string;
  foreground?: string;
  accent?: string;
  muted?: string;
  border?: string;
}

export interface PaletteTheme {
  id: string;
  label: Label;
  scheme: Scheme;
  icon?: string;
  order?: number;
  palette: ThemePalette;
}

const SCHEME_BASE: Record<Scheme, { background: string; foreground: string }> = {
  dark: { background: "#0f0f0f", foreground: "#eeeeee" },
  light: { background: "#f5f5f5", foreground: "#1b1b1b" },
};

// Accent inks must also read on a light accent wash, such as inline code's 9% tint.
const WASH_OPACITY = 0.1;
const SELECTION_MIX = { selected: 10, selectedHover: 15 } as const;
const DARK_SEGMENT_TRACK_SHARE = 80;
const selectionPaint = (percent: number) =>
  `color-mix(in srgb, var(--accent) ${percent}%, var(--color-canvas))`;

function selectionStrength(
  accent: string,
  canvas: string,
  planes: readonly ContrastColor[],
): number {
  const luminances = planes.map(relativeLuminance);
  const min = Math.min(...luminances);
  const max = Math.max(...luminances);
  // Opaque state fills stay inside the qualified reading planes' luminance interval.
  for (let strength = 100; strength > 0; strength -= 1) {
    if (
      Object.values(SELECTION_MIX).every((mix) => {
        const percent = (mix * strength) / 100;
        const luminance = relativeLuminance(compositeColor(accent, canvas, percent / 100));
        return luminance >= min && luminance <= max;
      })
    )
      return strength;
  }
  return 0;
}

// Retained CSS ink stays fractional; rounding it here can falsely admit a control fill.
function trackedInk(text: string, ink: string, tracking: number): RgbColor {
  const color = rgbColor(interpolate([ink, text], "oklab")(tracking / 100))!;
  return { r: color.r * 255, g: color.g * 255, b: color.b * 255 };
}

// HeroUI's default fill lifts the surface one depth step toward the text, at the strongest lift
// that keeps every ink painted on it legible; when none qualifies it stays on the surface.
function controlPlane(
  surface: string,
  text: string,
  depth: number,
  inks: readonly ContrastColor[],
): string {
  const lift = (strength: number) => mixOklab(text, surface, (depth * strength) / 100);
  for (let strength = 100; strength > 0; strength -= 1) {
    const plane = lift(strength);
    if (inks.every((ink) => contrastRatio(ink, plane) >= WCAG_AA_TEXT)) return plane;
  }
  return lift(0);
}

const PLANE_STEP: Record<
  Scheme,
  Record<"surface" | "sunken" | "divider" | "border" | "borderStrong", number>
> = {
  light: { surface: 2, sunken: 3, divider: 4, border: 5, borderStrong: 7 },
  dark: { surface: 3, sunken: 4, divider: 4, border: 5, borderStrong: 7 },
};

function liftedPlane(scheme: Scheme, neutral: Scale): string {
  return scheme === "light" ? mixOklab("#ffffff", step(neutral, 1), 85) : step(neutral, 2);
}

// The declared background is the window floor. Islands lift the reading plane one plane toward
// the light so content outranks the floor the drawer shares; classic reads on the floor itself
// and recedes the drawer by a plane in light.
function shellPlanes(layout: AppLayout, scheme: Scheme, neutral: Scale) {
  const floor = step(neutral, 1);
  return layout === "islands"
    ? { floor, canvas: liftedPlane(scheme, neutral), drawer: floor }
    : { floor, canvas: floor, drawer: step(neutral, scheme === "light" ? 2 : 1) };
}

// Islands mark navigation's current row with neutral surface-2 and keep a hovered neighbour
// below it; classic marks it with the accent selection.
const NAVIGATION_WASH: Record<AppLayout, Record<string, string>> = {
  islands: {
    "wash-nav-hover": "color-mix(in srgb, var(--wash-hover) 50%, transparent)",
    "wash-nav-current": "var(--default)",
    "wash-nav-current-hover": "var(--default)",
  },
  classic: {
    "wash-nav-hover": "var(--wash-hover)",
    "wash-nav-current": "var(--wash-selected)",
    "wash-nav-current-hover": "var(--wash-selected-hover)",
  },
};

// Classic recedes an attached Dock slightly below the reading plane it borders.
const DOCK_PLANE: Record<AppLayout, string> = {
  islands: "var(--color-canvas)",
  classic: "color-mix(in oklab, var(--color-canvas) 25%, var(--surface-secondary))",
};

function elevatedPlane(scheme: Scheme, neutral: Scale): string {
  return scheme === "light" ? liftedPlane(scheme, neutral) : step(neutral, PLANE_STEP.dark.surface);
}

export function paletteThemeContribution(
  ...args: Parameters<typeof paletteThemePreview>
): ColorThemeSpec {
  return paletteThemePreview(...args).contribution;
}

export function paletteThemePreview(
  theme: PaletteTheme,
  preferredAccent: string,
  contrast: number,
  preference: Pick<AppearancePreference, "layout" | "paperTexture" | "paperTextureStrength">,
) {
  const { scheme, palette } = theme;
  const background = palette.background ?? SCHEME_BASE[scheme].background;
  const foreground = palette.foreground ?? SCHEME_BASE[scheme].foreground;
  const seed = palette.accent ?? preferredAccent;
  const separation = 0.6 + 1.6 * (Math.min(100, Math.max(0, contrast)) / 100);
  const planes = PLANE_STEP[scheme];
  const neutral = neutralScale(background, foreground, scheme, separation, planes.sunken);
  const { floor, canvas, drawer } = shellPlanes(preference.layout, scheme, neutral);
  const surface = step(neutral, planes.surface);
  const elevated = elevatedPlane(scheme, neutral);
  const sunken = step(neutral, planes.sunken);
  // Only the canvas, drawer and surface carry paper; their worst-case painted planes join the
  // legibility checks so every ink derived below stays readable over the texture.
  const paperPlanes = paperTextureBackgrounds(
    preference.paperTexture,
    preference.paperTextureStrength,
    scheme,
    [canvas, drawer, surface],
  );
  const textPlanes = [sunken, elevated, ...paperPlanes];
  const backgrounds = [canvas, drawer, surface, elevated, sunken, ...paperPlanes];
  const scale = (color: string) => {
    const solid = solidFill(color);
    const washedPlanes = backgrounds.map((plane) => compositeColor(solid, plane, WASH_OPACITY));
    return hueScale(solid, scheme, canvas, [...textPlanes, ...washedPlanes]);
  };
  const accent = scale(seed);
  const solid = step(accent, 9);
  const selection = selectionStrength(solid, canvas, backgrounds);
  const onSolid = solidInk(solid);
  const text = step(neutral, 12);
  const restingInk = (declared: string) =>
    paperPlanes.length > 0
      ? mixOklab(text, declared, legibleMix(text, declared, backgrounds, 0, WCAG_AA_TEXT))
      : declared;
  const soft = restingInk(mixOklab(text, step(neutral, 11), 55));
  const muted = restingInk(palette.muted ?? step(neutral, 11));
  const tracking = inkTrackingMix(scheme, contrast);
  const trackedSoft = trackedInk(text, soft, tracking);
  const surface2 = controlPlane(surface, text, Number.parseFloat(depthStep(scheme, contrast)), [
    text,
    trackedSoft,
    trackedInk(text, muted, tracking),
  ]);
  const controlBackgrounds = [...backgrounds, surface2];
  // A dark selection lifts out of its track while keeping the theme's text readable.
  const segment =
    scheme === "light"
      ? elevated
      : mixOklab(
          sunken,
          text,
          legibleMix(sunken, text, [text], DARK_SEGMENT_TRACK_SHARE, WCAG_AA_TEXT),
        );

  const contribution: ColorThemeSpec = {
    id: theme.id,
    label: theme.label,
    scheme,
    icon: theme.icon ?? SCHEME_ICON[scheme],
    order: theme.order,
    // Overrides HeroUI's default theme variables, whose derived and status colors keep HeroUI's
    // formulas, alongside Flame's own shell planes and reading inks.
    tokens: {
      accent: solid,
      "accent-foreground": onSolid,
      "accent-line": step(accent, 7),
      "accent-strong": step(accent, 12),

      background: floor,
      "color-canvas": canvas,
      surface: elevated,
      "surface-secondary": surface,
      "surface-tertiary": sunken,
      overlay: elevated,
      segment,
      "segment-foreground": text,
      default: surface2,
      "default-foreground": text,
      "field-background": elevated,
      "field-foreground": text,
      "color-drawer": drawer,
      "color-dock": DOCK_PLANE[preference.layout],
      "wash-hover": sunken,
      "wash-selected": selectionPaint((SELECTION_MIX.selected * selection) / 100),
      "wash-selected-hover": selectionPaint((SELECTION_MIX.selectedHover * selection) / 100),
      ...NAVIGATION_WASH[preference.layout],

      foreground: text,
      "foreground-bright": mixOklab(text, scheme === "dark" ? "#ffffff" : "#000000", 80),
      "foreground-soft": inkTracksLadder(scheme, soft),
      muted: inkTracksLadder(scheme, muted),
      "foreground-faint": inkTracksLadder(scheme, restingInk(step(neutral, 10))),

      focus: focusRing(solid, text, [...controlBackgrounds, segment]),
      "color-control-edge": controlEdge(text, canvas, controlBackgrounds),
      separator: step(neutral, planes.divider),
      border: palette.border ?? step(neutral, planes.border),
      "border-strong": step(neutral, planes.borderStrong),
    },
  };
  return {
    contribution,
    textContrast: Math.min(...backgrounds.map((plane) => contrastRatio(text, plane))),
  };
}
