# Local calculations and actions

Pass a function directly as a button action. The first argument of a
write is a quoted path. Never use writes in a display expression, validation
or event payload. Only the current block's draft is writable. The example
uses ButtonGroup from `references/forms.md` and Banner from
`references/layout.md`.

```a2ui render
root = Column([seats, price, controls, high])
$/draft/seats = 3
$/data/rate = 12
seats = Slider("Seats", 1, 20, $/draft/seats, 19)
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD")
controls = ButtonGroup([more, reset], "Seats")
more = Button(addLabel, _, adjustValue("/draft/seats", 1, 1, 20))
addLabel = Text("Add one")
reset = Button(resetLabel, _, Event("resetDraft"))
resetLabel = Text("Reset")
high = Banner("Review the team plan", "warning", _, compare($/draft/seats, 10, "gte"))
```

Use `select(condition, then, else)` for a derived value and `equals` for
string or structural equality. Numeric comparisons accept `gt`, `gte`,
`lt`, `lte`, `eq` and `neq`. Use `sum`, `count`, `avg`, `min` or `max`
with an array and optional field path. Arithmetic makes floating point
estimates. Missing inputs, division by zero, unrepresentable values and
reductions without any usable observations yield no estimate. Count on
an empty list returns zero. Show estimates with Metric, which displays
a dash when unavailable. Compare and sort exact decimals as strings.

Initialize each adjustment target. Use a number for a Slider and a numeric
string for a number TextField. `adjustValue` preserves that type. Guard
adjustments with input checks and never adjust identifiers or exact amounts.
For a weighted sum use
`aggregate($/draft/items, "sum", "price", "quantity")`.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - label: Represents a string
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Metric(label, value, unit?, visible?)
  - value: A value that can be a literal, a path, or a function call returning any type.
  - unit: Represents a string
• ProgressIndicator(label, value, max? (static), visible?)
  - value: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• add(a, b)
  - Description: A numeric estimate or null when unavailable.
• adjustValue(path, delta, min?, max?)
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• and(values)
  - Description: Performs a logical AND operation on a list of boolean values.
  - values: The list of boolean values to evaluate.
• clamp(value, min?, max?)
• compare(a, b, op)
• divide(a, b)
  - Description: A numeric estimate or null when unavailable.
• equals(a, b)
  - a: A value that can be a literal, a path, or a function call returning any type.
  - b: A value that can be a literal, a path, or a function call returning any type.
• multiply(a, b)
  - Description: A numeric estimate or null when unavailable.
• not(value)
  - Description: Performs a logical NOT operation on a boolean value.
  - value: The boolean value to negate.
• or(values)
  - Description: Performs a logical OR operation on a list of boolean values.
  - values: The list of boolean values to evaluate.
• round(value, decimals?)
• select(condition, then, else)
  - condition: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - then: A value that can be a literal, a path, or a function call returning any type.
  - else: A value that can be a literal, a path, or a function call returning any type.
• setValue(path, value)
  - value: A value that can be a literal, a path, or a function call returning any type.
• subtract(a, b)
  - Description: A numeric estimate or null when unavailable.
• toggleValue(path)
