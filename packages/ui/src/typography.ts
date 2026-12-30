export const UI_FONT_SIZE_DEFAULT_PX = 14;
export const UI_FONT_SIZE_MIN_PX = 11;
export const UI_FONT_SIZE_MAX_PX = 18;

const LEGIBLE_PX = 9;
const TYPE_SCALE = {
  "ui-2xs": 10,
  "ui-xs": 12,
  "ui-sm": 13,
  "ui-md": UI_FONT_SIZE_DEFAULT_PX,
  prose: 16,
  code: 13,
  "display-sm": 18,
  "display-md": 20,
  "display-lg": 24,
};

export type TypeStep = keyof typeof TYPE_SCALE;

export function normalizeUiFontSize(value: number | null | undefined): number {
  if (typeof value !== "number" || !Number.isFinite(value)) {
    return UI_FONT_SIZE_DEFAULT_PX;
  }
  return Math.min(
    UI_FONT_SIZE_MAX_PX,
    Math.max(UI_FONT_SIZE_MIN_PX, Math.round(value)),
  );
}

/** A step of the type scale at the interface size that a reader chose. */
export function typeSizePx(
  step: TypeStep,
  fontSize: number | null | undefined,
): number {
  const scale = normalizeUiFontSize(fontSize) / UI_FONT_SIZE_DEFAULT_PX;
  return Math.max(LEGIBLE_PX, Math.round(TYPE_SCALE[step] * scale));
}

/** The type sizes of the theme at the interface size that a reader chose. */
export function typeScaleVariables(
  fontSize: number | null | undefined,
): Readonly<Record<string, string>> {
  return Object.fromEntries(
    (Object.keys(TYPE_SCALE) as TypeStep[]).map((step) => [
      `--fs-${step}`,
      `${typeSizePx(step, fontSize)}px`,
    ]),
  );
}
