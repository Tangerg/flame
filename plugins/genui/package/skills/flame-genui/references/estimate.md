# Adjust an estimate

Use a Slider for quick exploration, NumberField for bounded whole numbers and
a number TextField bound to a string for decimal entry. Label the initial
settings and rate. Show the main estimate before secondary detail. An optional
Metric baseline has a label and a value in the same unit. The signed change
is current minus baseline. A positive change can be a cost increase.

```a2ui render
root = Column([seats, price, controls, high])
$/draft/seats = 3
$/data/rate = 12
seats = NumberField("Seats", $/draft/seats, 1, 20)
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD", {label:"Change from last month",value:48})
controls = ButtonGroup([more, reset], "Seats")
more = Button(addLabel, _, adjustValue("/draft/seats", 1, 1, 20))
addLabel = Text("Add one")
reset = Button(resetLabel, _, Event("resetDraft"))
resetLabel = Text("Reset")
high = Banner("Review the team plan", "warning", _, compare($/draft/seats, 10, "gte"))
```

Pass writes directly to buttons with a quoted path to an initialized draft
field. Adjustments preserve numeric strings. Numeric comparisons use gt, gte,
lt, lte, eq and neq. Use strings for exact decimal comparisons. Arithmetic
gives floating point estimates. Round at display time. Missing inputs,
division by zero, negative square roots and reductions without observations
produce no estimate. A Metric shows a dash. Counting an empty list gives zero.
Use count, sum, avg, min or max. For a weighted sum use
`aggregate($/draft/items, "sum", "price", "quantity")`.

For elapsed calendar days use YYYY-MM-DD. The end date is excluded.
Time zones and times of day are outside these two calendar calculations.

```a2ui render
root = Column([start, length, end])
$/draft/start = "2028-02-28"
$/draft/length = 2
start = DateTimeInput($/draft/start, true, false, _, _, "Start date")
length = NumberField("Duration in days", $/draft/length, 1, 90)
end = Metric("End date", addDays($/draft/start, $/draft/length))
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Banner(text, tone? (static), title?, visible?)
  - text: Represents a string
  - tone: Must be one of: 'default', 'accent', 'success', 'warning', 'danger'
  - title: Represents a string
• ButtonGroup(children, label, visible?)
  - label: Represents a string
• DateTimeInput(value, enableDate (static), enableTime (static), min?, max?, label?, weight? (static), disabled?, visible?, checks? (static))
  - value: The selected date and/or time value in ISO 8601 format. If not yet set, initialize with an empty string.
  - enableDate: Enable a date. At least one of enableDate and enableTime must be true.
  - enableTime: Enable a local time.
  - min: The minimum allowed date/time in ISO 8601 format.
  - max: The maximum allowed date/time in ISO 8601 format.
  - label: The text label for the input field.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• NumberField(label, value, min (static), max (static), weight? (static), disabled?, visible?, checks? (static))
  - label: Represents a string
  - value: A bounded whole-number count below /draft.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• ProgressIndicator(label, value, max? (static), visible?)
  - label: Represents a string
  - value: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
• TextField(label, value, placeholder?, variant? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - variant: Number inputs edit strings. Never request secrets. Must be one of: 'longText', 'number', 'shortText'
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• add(a, b)
  - Description: A numeric estimate or null when unavailable.
• addDays(date, days)
  - Description: Shift an ISO calendar date by a whole number of days.
  - date: Represents a string
• adjustValue(path, delta, min?, max?)
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• clamp(value, min?, max?)
• compare(a, b, op)
• dateEquals(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• dateIsBefore(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• dateIsBeforeOrEqual(a, b)
  - Description: Compare ISO calendar dates (YYYY-MM-DD).
  - a: Represents a string
  - b: Represents a string
• daysBetween(a, b)
  - Description: Signed calendar days from a to b, or null for invalid dates.
  - a: Represents a string
  - b: Represents a string
• divide(a, b)
  - Description: A numeric estimate or null when unavailable.
• formatCurrency(value, currency, decimals?, grouping?)
  - Description: Formats a number as a currency string.
  - value: The monetary amount.
  - currency: The ISO 4217 currency code (e.g., 'USD', 'EUR').
  - decimals: Optional. The number of decimal places to show. Defaults to 0 or 2 depending on locale.
  - grouping: Optional. If true, uses locale-specific grouping separators (e.g. '1,000'). If false, returns raw digits (e.g. '1000'). Defaults to true.
• formatDate(value, format)
  - Description: Formats a timestamp into a string using a pattern.
  - value: The date to format.
  - format: A Unicode TR35 date pattern string.

Token Reference:
- Year: 'yy' (26), 'yyyy' (2026)
- Month: 'M' (1), 'MM' (01), 'MMM' (Jan), 'MMMM' (January)
- Day: 'd' (1), 'dd' (01), 'E' (Tue), 'EEEE' (Tuesday)
- Hour (12h): 'h' (1-12), 'hh' (01-12) - requires 'a' for AM/PM
- Hour (24h): 'H' (0-23), 'HH' (00-23) - Military Time
- Minute: 'mm' (00-59)
- Second: 'ss' (00-59)
- Period: 'a' (AM/PM)

Examples:
- 'MMM dd, yyyy' -> 'Jan 16, 2026'
- 'HH:mm' -> '14:30' (Military)
- 'h:mm a' -> '2:30 PM'
- 'EEEE, d MMMM' -> 'Friday, 16 January'
• formatNumber(value, decimals?, grouping?)
  - Description: Formats a number with the specified grouping and decimal precision.
  - value: The number to format.
  - decimals: Optional. The number of decimal places to show. Defaults to 0 or 2 depending on locale.
  - grouping: Optional. If true, uses locale-specific grouping separators (e.g. '1,000'). If false, returns raw digits (e.g. '1000'). Defaults to true.
• numeric(value, min?, max?)
  - Description: Checks numeric range constraints.
  - min: The minimum allowed value.
  - max: The maximum allowed value.
• power(a, b)
  - Description: A numeric estimate or null when unavailable.
• sqrt(value)
• subtract(a, b)
  - Description: A numeric estimate or null when unavailable.
