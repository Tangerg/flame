// Runtime sends RFC 3339 instants with up to nine fractional digits. Date
// resolves the calendar second and UTC offset; its millisecond precision would
// discard the ordering of events within the same millisecond.
const fraction = /\.(\d+)/;

function nanoseconds(instant: string): number {
  const digits = fraction.exec(instant)?.[1] ?? "";
  return Number(digits.padEnd(9, "0"));
}

export function compareRuntimeInstants(left: string, right: string): number {
  if (left === right) return 0;
  const seconds = Date.parse(left.replace(fraction, "")) - Date.parse(right.replace(fraction, ""));
  return seconds === 0 ? nanoseconds(left) - nanoseconds(right) : seconds;
}
