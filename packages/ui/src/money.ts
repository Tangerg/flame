/**
 * An amount in the digits its currency is counted in. A charge too small to
 * round up is still not free, and reads as less than the smallest one.
 */
export function formatMoney(
  locale: string,
  amount: number,
  currency: string,
): string {
  const format = new Intl.NumberFormat(locale, { style: "currency", currency });
  const least = 10 ** -format.resolvedOptions().maximumFractionDigits!;
  return amount > 0 && amount < least / 2
    ? "<" + format.format(least)
    : format.format(amount);
}

/** Every digit of an amount, as an account holds it. */
export function formatExactMoney(
  locale: string,
  amount: string,
  currency: string,
): string {
  return new Intl.NumberFormat(locale, {
    style: "currency",
    currency,
    maximumFractionDigits: 20,
  }).format(amount as Intl.StringNumericLiteral);
}
