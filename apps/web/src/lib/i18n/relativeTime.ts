import {
  formatClock as clockText,
  formatDay as dayText,
  formatRelative as relativeText,
} from "@flame/ui";
import { activeLocale, localeToBcp47 } from "@/lib/i18n/index";

export { dayKey } from "@flame/ui";

export function formatClock(
  input: Parameters<typeof clockText>[1],
  precision?: Parameters<typeof clockText>[2],
): string {
  return clockText(localeToBcp47(activeLocale()), input, precision);
}

export function formatDay(input: Parameters<typeof dayText>[1]): string {
  return dayText(localeToBcp47(activeLocale()), input);
}

export function formatRelative(input: Parameters<typeof relativeText>[1]): string {
  return relativeText(localeToBcp47(activeLocale()), input);
}
