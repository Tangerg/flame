const UNITS = ["byte", "kilobyte", "megabyte", "gigabyte"] as const;

/** Decimal steps, as macOS and a disk's own label count them. */
export function formatBytes(locale: string, bytes: number): string {
  let unit = 0;
  let value = bytes;
  while (value >= 1000 && unit < UNITS.length - 1) {
    value /= 1000;
    unit++;
  }
  return new Intl.NumberFormat(locale, {
    style: "unit",
    unit: UNITS[unit],
    unitDisplay: unit ? "short" : "long",
    maximumFractionDigits: unit ? 1 : 0,
  }).format(value);
}
