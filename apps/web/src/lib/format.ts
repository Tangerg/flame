import { activeLocale, localeToBcp47, type Translate } from "@/lib/i18n/index";
const formatters = new Map<string, Intl.NumberFormat>();

function secondsText(value: number): string {
  const locale = localeToBcp47(activeLocale());
  let formatter = formatters.get(locale);
  if (!formatter) {
    formatter = new Intl.NumberFormat(locale, {
      useGrouping: false,
      maximumFractionDigits: 1,
    });
    formatters.set(locale, formatter);
  }
  return formatter.format(value);
}

// The catalogs own each locale's units and spacing; whole seconds keep a ticking clock steady.
function clockText(t: Translate, seconds: number): string {
  if (seconds < 60) return t("duration.seconds", { sec: seconds });
  const min = Math.floor(seconds / 60);
  if (min < 60) return t("duration.minutes", { min, sec: seconds % 60 });
  const hr = Math.floor(min / 60);
  return t("duration.hours", { hr, min: min % 60 });
}

export function fmtDuration(t: Translate, ms: number): string {
  if (ms < 1000) return t("duration.milliseconds", { ms: Math.round(ms) });
  if (ms < 10_000) return t("duration.seconds", { sec: secondsText(ms / 1000) });
  const seconds = Math.round(ms / 1000);
  const min = Math.floor(seconds / 60);
  if (min >= 60 && min % 60 === 0) return t("duration.wholeHours", { hr: min / 60 });
  if (min > 0 && min < 60 && seconds % 60 === 0) return t("duration.wholeMinutes", { min });
  return clockText(t, seconds);
}

export function durationText(t: Translate, start: number, end: number | null): string {
  if (end === null) return "—";
  return clockText(t, Math.round((end - start) / 1000));
}

export function fileRangeText(
  t: Translate,
  { startLine, endLine, totalLines }: { startLine: number; endLine: number; totalLines?: number },
): string {
  if (startLine === endLine) {
    return totalLines === undefined
      ? t("file.range.single.noTotal", { line: startLine })
      : t("file.range.single", { line: startLine, total: totalLines });
  }
  return totalLines === undefined
    ? t("file.range.noTotal", { start: startLine, end: endLine })
    : t("file.range", { start: startLine, end: endLine, total: totalLines });
}
