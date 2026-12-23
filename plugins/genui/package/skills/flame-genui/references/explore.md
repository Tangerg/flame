# Explore records

Keep source records in `$/data` and user choices in `$/draft`. Give a shared
expression or selection a name and reference it from all linked components in
one block. Express expands these names into bindings. Never initialize a data
path with a function or copy a result back into the draft.

Use a threshold for highlighting. Use `filter` when a condition determines
which rows are included. Derive changing conclusions and metrics from that
same set. Keep follow-up optional. Use a button only to continue a task.

```a2ui render
root = Column([query, minimum, count, table, detail, send])
$/data/sites = [{site:"North", distance:"421.50"}, {site:"South", distance:"310.00"}]
$/draft/query = ""
$/draft/min = 300
$/draft/site = ""
query = Search("Find a site", $/draft/query)
minimum = Slider("Minimum distance (m)", 0, 500, $/draft/min, 500)
matches = filter(search($/data/sites, $/draft/query), "distance", "gte", $/draft/min)
selection = {field:"site", value:$/draft/site}
current = lookup(matches, selection)
count = Metric("Matching sites", aggregate(matches, "count"))
table = DataTable("Routes", [{field:"site", label:"Site", kind:"rowHeader"}, {field:"distance", label:"Distance (m)", kind:"quantity"}], matches, selection)
detail = Facts([{label:"Site",value:get(current,"site")}, {label:"Distance (m)",value:get(current,"distance")}], required(current))
send = Button(caption, _, Event("followup", {message:"Compare this route", payload:{site:get(current,"site")}}), ?required(current, "Select a matching site."))
caption = Text("Compare selected route")
```

- Use unique nonempty text keys for IDs or safe integers for samples.
  Initialize the draft with the same type. Only text keys can be cleared.
  Omit selection on a read-only view. Filtering preserves the key.
  For actions on visible records, use `lookup` against those rows, gate the
  button with `?required` and send only the intended fields of that record.
  A missing or ambiguous record stops an action that uses the lookup.
- Use row-relative fields such as `measurement/value`. Keep identifiers and
  exact decimals as strings. Give quantities a unit. Missing values differ
  from zero. Use `is` for exact equality, `in` with selected choices, and
  `gt`, `gte`, `lt`, `lte`, `eq`, `neq` for numeric comparisons.
- For a ranked subset use `slice(sort(matches, "distance", "desc", "quantity"), 0, 3)`.
  Compute totals before slicing unless the question concerns only the subset.
  Sorting a table header changes only its presentation. Keep time series in
  chronological order. Use the same selection for linked views.
- Use Evidence for a verified quotation with a real source title and location.
  Cite it in Markdown. Never invent figures, quotes or locations. Only results
  of user-triggered operations can populate `$/data/operations`.

To compare weighted quantities, derive a fresh numeric field from two
operands with add, subtract, multiply, divide or power. Pass a row field as
`{field:"price"}` and a common value as a number or binding. Group by a
nonempty text field. Each group has a unique text `key` and a numeric `value`.
Group and aggregate accept count, sum, avg, min or max.

```a2ui render
root = Column([days, byTeam])
$/draft/days = 2
days = Slider("Days", 1, 7, $/draft/days, 6)
$/data/shifts = [{team:"Blue",hours:4},{team:"Red",hours:3},{team:"Blue",hours:2}]
hours = derive($/data/shifts,"total","multiply",{field:"hours"},$/draft/days)
groups = groupBy(hours,"team","sum","total")
byTeam = DataTable("Coverage", [{field:"key",label:"Team",kind:"rowHeader"},{field:"value",label:"Hours",kind:"quantity"}], sort(groups,"value","desc","quantity"))
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• ChoicePicker(label?, variant? (static), options (static), value, displayStyle? (static), filterable? (static), weight? (static), disabled?, visible?, checks? (static))
  - label: The label for the group of options.
  - variant: A hint for how the choice picker should be displayed and behave. Must be one of: 'multipleSelection', 'mutuallyExclusive'
  - options: The list of available options to choose from.
    List of maps keys:
    * label - The text to display for this option.
    * value - The stable value associated with this option.
  - value: The list of currently selected values. This should be bound to a string array in the data model.
  - displayStyle: The display style of the component. Must be one of: 'checkbox', 'chips'
  - filterable: If true, displays a search input to filter the options.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• DataTable(label, columns (static), rows, selection? (static), visible?)
  - label: Represents a string
  - columns: List of maps with keys:
    * field - A JSON Pointer within each row, such as measurement/value.
    * label - Represents a string
    * kind - Use rowHeader for the row identity, or quantity for numbers and exact decimal strings. Name the quantity's unit in the label.
  - rows: An array of records or a binding to rows in the data model.
  - selection: Map with keys:
    * field - Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.
    * value - Bind below /draft. Empty text clears a text key. A numeric key stays selected.
• Evidence(title, location, excerpt, child? (static), visible?)
  - title: Represents a string
  - location: Where to find the excerpt in the cited source, including its revision when available.
  - excerpt: Text quoted from the source.
  - child: An optional child, such as a button for a declared query.
• Facts(entries (static), visible?)
  - entries: Labeled scalar values for a record detail.
    List of maps keys:
    * label - Represents a string
    * value - A value that can be a literal, a path, or a function call returning any type.
• NumberField(label, value, min (static), max (static), weight? (static), disabled?, visible?, checks? (static))
  - label: Represents a string
  - value: A bounded whole-number count below /draft.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.
• Search(label, value, placeholder?, weight? (static), disabled?, visible?, checks? (static))
  - label: The text label for the input field.
  - value: The value of the text field.
  - placeholder: The placeholder text for the input field.
  - weight: The relative weight of this component within a Row or Column. This is similar to the CSS 'flex-grow' property. Note: this may ONLY be set when the component is a direct descendant of a Row or Column.
  - disabled: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - checks: A list of validation check rules to perform on the component.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• contains(items, value)
  - Description: Check whether the array contains the exact value.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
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
• get(record, field)
  - Description: Read a row-relative field, or null if the record or field is missing.
• groupBy(items, by, op, field?, weightField?)
  - Description: Group by a nonempty text field in first-seen order. Returns key and value per group.
  - items: A value that can be a literal, a path, or a function call returning any type.
• lookup(items, selection)
  - Description: Resolve the unique selected record within these rows. Missing selections block actions using them.
  - items: A value that can be a literal, a path, or a function call returning any type.
• search(items, query)
  - Description: Match text in any field, ignoring case. An empty query keeps every row.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - query: Represents a string
• slice(items, start, end?)
  - Description: Zero-based nonnegative start, exclusive end. Slice after sorting for top results.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - start: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
  - end: Represents a value that can be either a literal number, a path to a number in the data model, or a function call returning a number.
• sort(items, field, direction, kind)
  - Description: Stable order. Use quantity for numbers or exact decimals. Missing values sort last.
  - items: A value that can be a literal, a path, or a function call returning any type.
