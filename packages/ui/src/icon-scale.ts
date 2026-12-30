import { normalizeUiFontSize } from "./typography";

export type IconSize = "xs" | "sm" | "md" | "lg" | "xl";
const OFFSETS = { xs: -2, sm: 0, md: 2, lg: 6 } as const;

export function iconSizePx(size: IconSize, fontSize: number): number {
  const base = normalizeUiFontSize(fontSize);
  return size === "xl" ? base * 2 : base + OFFSETS[size];
}
