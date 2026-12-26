const page = (number: number) =>
  number === 3 || number === 7
    ? ""
    : number === 5
      ? `Revenue by region

Region          2024 (EUR m)   2025 (EUR m)   Change
Europe                  41.2           48.9   +18.7 %
North America           28.5           27.9    -2.1 %
Asia                     9.8           14.3   +45.9 %
Total                   79.5           91.1   +14.6 %

The growth in Asia comes from two large customers in Singapore. Without them it is 11 %.
`
      : `Annual report 2025, page ${String(number)}

This part describes how the business went in the ${number < 7 ? "first" : "second"} half of the year.
Costs grew more slowly than revenue. The company employed 312 people at the end of the year.
`;
export const REPORT_PAGES = Array.from({ length: 12 }, (_, index) => page(index + 1));
export const REPORT = `${REPORT_PAGES.join("\f")}\f`;
