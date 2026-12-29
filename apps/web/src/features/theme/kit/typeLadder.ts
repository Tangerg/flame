import {
  normalizeUiFontSize,
  UI_FONT_SIZE_MIN_PX,
  UI_TYPE_STEPS,
  type UiTypeStep,
} from "@flame/ui/typography";
type UiTypeLadder = Readonly<Record<UiTypeStep, number>>;

const STEPS: Readonly<
  Record<
    UiTypeStep,
    { readonly ratio: number; readonly floorPx: number; readonly aboveProse?: true }
  >
> = {
  "ui-2xs": { ratio: 0.714, floorPx: 9 },
  "ui-xs": { ratio: 0.857, floorPx: 9 },
  "ui-sm": { ratio: 0.929, floorPx: 10 },
  "ui-md": { ratio: 1, floorPx: UI_FONT_SIZE_MIN_PX },
  prose: { ratio: 1.143, floorPx: 0 },
  code: { ratio: 0.929, floorPx: 10 },
  "display-sm": { aboveProse: true, ratio: 1.286, floorPx: 0 },
  "display-md": { aboveProse: true, ratio: 1.429, floorPx: 0 },
  "display-lg": { aboveProse: true, ratio: 1.714, floorPx: 0 },
};

export function uiTypeLadder(basePx: number | null | undefined): UiTypeLadder {
  const base = normalizeUiFontSize(basePx);
  function sizeOf(step: UiTypeStep, floor = 0): number {
    const { ratio, floorPx } = STEPS[step];
    return Math.max(floor, floorPx, ratio > 1 ? base : 0, Math.round(base * ratio));
  }
  const prose = sizeOf("prose");
  // The loop below names every step.
  const ladder = {} as Record<UiTypeStep, number>;
  for (const step of UI_TYPE_STEPS) {
    ladder[step] = sizeOf(step, STEPS[step].aboveProse ? prose + 1 : 0);
  }
  return ladder;
}

export function uiTypeLadderCssVariables(
  basePx: number | null | undefined,
): Readonly<Record<string, string>> {
  const ladder = uiTypeLadder(basePx);
  return {
    "--fs-ui-2xs": `${ladder["ui-2xs"]}px`,
    "--fs-ui-xs": `${ladder["ui-xs"]}px`,
    "--fs-ui-sm": `${ladder["ui-sm"]}px`,
    "--fs-ui-md": `${ladder["ui-md"]}px`,
    "--fs-prose": `${ladder.prose}px`,
    "--fs-code": `${ladder.code}px`,
    "--fs-display-sm": `${ladder["display-sm"]}px`,
    "--fs-display-md": `${ladder["display-md"]}px`,
    "--fs-display-lg": `${ladder["display-lg"]}px`,
  };
}
