import { z } from "zod3";

const coordinate = z.number().finite();
const interval = { start: coordinate, end: coordinate };
export const sliderHandle = z.union([
  z.object({ axis: z.literal("x"), ...interval, y: coordinate }).strict(),
  z.object({ axis: z.literal("y"), ...interval, x: coordinate }).strict(),
  z
    .object({
      axis: z.enum(["x", "y", "radius"]),
      x: coordinate,
      y: coordinate,
      scale: coordinate.positive().optional(),
    })
    .strict(),
]);

function decimals(n: number) {
  const [digits, exponent] = String(n).split("e");
  return Math.max(
    0,
    (digits!.split(".")[1]?.length ?? 0) - Number(exponent ?? 0),
  );
}

export function sliderRange(min: number, max: number, steps = 1000) {
  const span = max - min;
  if (
    !(span > 0) ||
    !Number.isFinite(span) ||
    !Number.isSafeInteger(steps) ||
    steps < 1
  )
    return;
  // Interpolate on integer decimal endpoints when possible. A repeated addition
  // of the rounded step would drift across the same stops in the other direction.
  const unit = 10 ** Math.max(decimals(min), decimals(max));
  const low = Math.round(min * unit);
  const high = Math.round(max * unit);
  const exact =
    Number.isSafeInteger(low * steps) &&
    Number.isSafeInteger(high * steps) &&
    high > low &&
    low / unit === min &&
    high / unit === max;
  const step = exact ? (high - low) / steps / unit : span / steps;
  if (!step || min + step === min || max - step === max) return;
  function at(index: number) {
    if (index <= 0) return min;
    if (index >= steps) return max;
    return exact
      ? (low * (steps - index) + high * index) / steps / unit
      : min + span * (index / steps);
  }
  function index(value: number) {
    return Math.round(((value - min) / span) * steps);
  }
  return { min, max, steps, step, at, index };
}

export type SliderRange = NonNullable<ReturnType<typeof sliderRange>>;

export function handleTrack(
  handle: z.infer<typeof sliderHandle>,
  { min, max }: SliderRange,
) {
  const cross = handle.axis === "y" ? handle.x : handle.y;
  if ("start" in handle)
    return { axis: handle.axis, cross, start: handle.start, end: handle.end };
  const scale = handle.scale ?? 1;
  const origin = handle.axis === "y" ? handle.y : handle.x;
  const extent = {
    cross,
    start: origin + min * scale,
    end: origin + max * scale,
  };
  return handle.axis === "radius"
    ? ({ ...extent, axis: handle.axis, center: origin } as const)
    : { ...extent, axis: handle.axis };
}
