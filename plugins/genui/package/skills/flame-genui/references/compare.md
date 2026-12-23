# Compare alternatives under a shared assumption

Show the decision next to one control. Keep the original rates once. Use
the same units, quantities and duration for both costs. For one alternative,
subtract its cost from the cost it replaces. A positive saving favors the
alternative. Verify at zero usage and at the starting value. A flat fee
cannot save money at zero usage if the other plan is pay as you go.

For example, switching from a metered rate of 2 per job to a flat fee of
30 saves 10 at 20 jobs, ties at 15 and costs 30 more at zero.

```a2ui render
root = Column([jobs, costs, recommendation])
$/draft/jobs = 20
$/data/flat = 30
jobs = Slider("Monthly jobs", 0, 50, $/draft/jobs, 50)
metered = multiply(2,$/draft/jobs)
saving = subtract(metered,$/data/flat)
costs = Grid([usage, fixed, difference])
usage = Metric("Metered", metered, "USD")
fixed = Metric("Flat fee", $/data/flat, "USD")
difference = Metric("Savings with flat fee", saving, "USD")
recommendation = Text(select(compare(saving,0,"gt"),"Choose the flat fee.",select(compare(saving,0,"lt"),"Pay per job.","Both cost the same.")))
```

For multiple options, compare hourly usage against the annual offer for
each instance. State the 365-day assumption in the answer.

```a2ui render
root = Column([hours, best, plot])
$/draft/hours = 12
hours = Slider("Hours per day", 0, 24, $/draft/hours, 24)
$/data/plans = [{plan:"A",rate:0.5,offer:2400},{plan:"B",rate:0.8,offer:3000}]
usage = derive($/data/plans,"annual","multiply",{field:"rate"},multiply(365,$/draft/hours))
savings = derive(usage,"saved","subtract",{field:"annual"},{field:"offer"})
best = Metric("Largest annual saving", round(aggregate(savings,"max","saved"),2), "USD")
plot = Plot("Annual savings (USD)", "plan", [{kind:"bar",field:"saved",label:"Savings"}], sort(savings,"saved","desc","quantity"))
```

Use `derive` with a fresh simple name, one of add, subtract, multiply, divide,
power, and two operands. Use `{field:"name"}` for a row field. A scalar or
live binding applies to all rows. Missing inputs and division by zero leave
a gap. Never overwrite an original field. Use `aggregate` with count, sum,
avg, min or max. Filter before sorting and slice only for a requested top set.
If all savings are negative, explain that each offer costs more.

For exact columns use DataTable with `[{field:"plan",label:"Plan",kind:"rowHeader"},{field:"saved",label:"Savings (USD)",kind:"quantity"}]`.
A Plot already includes its data table. Use Grid for a few comparable metrics
and Disclosure for secondary assumptions. A shared selection like
`{field:"plan",value:$/draft/plan}` uses a unique string key. Initialize the
draft key and use lookup on the visible rows for details.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - label: Represents a string
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• DataTable(label, columns (static), rows, selection? (static), visible?)
  - columns: List of maps with keys:
    * field - A JSON Pointer within each row, such as measurement/value.
    * label - Represents a string
    * kind - Use rowHeader for the row identity, or quantity for numbers and exact decimal strings. Name the quantity's unit in the label.
  - rows: An array of records or a binding to rows in the data model.
  - selection: Map with keys:
    * field - Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.
    * value - Bind below /draft. Empty text clears a text key. A numeric key stays selected.
• Disclosure(label, child (component ID), expanded? (static), visible?)
  - child: The unique identifier for a component, used for both definitions and references within the same surface.
• Facts(entries (static), visible?)
  - entries: Labeled scalar values for a record detail.
    List of maps keys:
    * label - Represents a string
    * value - A value that can be a literal, a path, or a function call returning any type.
• Grid(children, columns? (static), visible?)
• NumberField(label, value, min (static), max (static), weight? (static), disabled?, visible?, checks? (static))
  - value: A bounded whole-number count below /draft.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Plot(label, xField (static), series (static), rows, axis? (static), selection? (static), threshold?, band? (static), visible?)
  - xField: A JSON Pointer within each row, such as measurement/value.
  - series: Shared units. A range spans field to endField.
    List of maps keys:
    * label - Represents a string
    * field - A JSON Pointer within each row, such as measurement/value.
    * kind
  - rows: Records with gaps for missing quantities.
  - axis: Category order, proportional number, or ISO dates and instants. Must be one of: 'category', 'number', 'time'
  - selection: Map with keys:
    * field - Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.
    * value - Bind below /draft. Empty text clears a text key. A numeric key stays selected.
  - threshold: Reference rule. Highlight values at or above this level.
  - band: Map with keys:
    * from
    * to
    * label - Represents a string

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• add(a, b)
  - Description: A numeric estimate or null when unavailable.
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• clamp(value, min?, max?)
• compare(a, b, op)
• derive(items, name, op, a, b)
  - Description: Append a new numeric field per row. Operands are numbers, bindings or {field:"price"}.
  - items: A value that can be a literal, a path, or a function call returning any type.
• divide(a, b)
  - Description: A numeric estimate or null when unavailable.
• filter(items, field, op, value)
  - Description: Match a field by exact value (is), choice membership (in), or numeric comparison.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
• formatCurrency(value, currency, decimals?, grouping?)
  - Description: Formats a number as a currency string.
  - value: The monetary amount.
  - currency: The ISO 4217 currency code (e.g., 'USD', 'EUR').
  - decimals: Optional. The number of decimal places to show. Defaults to 0 or 2 depending on locale.
  - grouping: Optional. If true, uses locale-specific grouping separators (e.g. '1,000'). If false, returns raw digits (e.g. '1000'). Defaults to true.
• get(record, field)
  - Description: Read a row-relative field, or null if the record or field is missing.
• lookup(items, selection)
  - Description: Resolve the unique selected record within these rows. Missing selections block actions using them.
  - items: A value that can be a literal, a path, or a function call returning any type.
• power(a, b)
  - Description: A numeric estimate or null when unavailable.
• sequence(start, end, step?)
  - Description: Sample integers from start through end by a nonzero step. Returns records with a numeric value.
  - start: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
  - end: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
  - step: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
• slice(items, start, end?)
  - Description: Zero-based nonnegative start, exclusive end. Slice after sorting for top results.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - start: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
  - end: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
• sort(items, field, direction, kind)
  - Description: Stable order. Use quantity for numbers or exact decimals. Missing values sort last.
  - items: A value that can be a literal, a path, or a function call returning any type.
• sqrt(value)
• subtract(a, b)
  - Description: A numeric estimate or null when unavailable.
