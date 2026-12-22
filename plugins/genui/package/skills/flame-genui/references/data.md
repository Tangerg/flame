# Explore records

Keep source records in `$/data` and user choices in `$/draft`. Give a shared
expression or selection a name and reference it from all linked components in
one block. Express expands these names into bindings. Never initialize a data
path with a function or copy a result back into the draft.

Use a threshold for highlighting. Use `filter` when a condition determines
which rows are included. Derive changing conclusions and metrics from that
same set. Search is in `references/forms.md`, metrics and arithmetic are in
`references/calculations.md`.

```a2ui render
root = Column([query, minimum, count, table, chart, detail, send])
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
chart = BarChart("Distance (m)", "site", "distance", matches, selection)
detail = Facts([{label:"Site",value:get(current,"site")}, {label:"Distance (m)",value:get(current,"distance")}], required(current))
send = Button(caption, _, Event("followup", {message:"Compare this route", payload:{site:get(current,"site")}}), ?required(current, "Select a matching site."))
caption = Text("Compare selected route")
```

- Use a unique nonempty string field for selection. Omit selection entirely
  on a read-only view. Filtering preserves the key until changed or cleared.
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
  chronological order. Use LineChart for ordered points, Sparkline for a
  compact trend and BarChart for signed comparisons.
- Use Evidence for a verified quotation with a real source title and location.
  Cite it in Markdown. Never invent figures, quotes or locations. Only results
  of user-triggered operations can populate `$/data/operations`.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - label: Represents a string
  - selection: Map with keys:
    * field - Unique, nonempty string key within each record.
    * value - The selected key. Bind below /draft in a view.
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• BarChart(label, categoryField (static), valueField (static), rows, selection? (static), threshold?, visible?)
  - categoryField: A JSON Pointer within each row, such as measurement/value.
  - valueField: A JSON Pointer within each row, such as measurement/value.
  - rows: Ordered records. Missing values leave gaps.
  - threshold: Highlight values at or above this number or exact decimal string.
• DataTable(label, columns (static), rows, selection? (static), visible?)
  - columns: List of maps with keys:
    * field - A JSON Pointer within each row, such as measurement/value.
    * label - Represents a string
    * kind - Use rowHeader for the row identity, or quantity for numbers and exact decimal strings. Name the quantity's unit in the label.
  - rows: An array of records or a binding to rows in the data model.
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
• LineChart(label, categoryField (static), valueField (static), rows, selection? (static), threshold?, visible?)
  - categoryField: A JSON Pointer within each row, such as measurement/value.
  - valueField: A JSON Pointer within each row, such as measurement/value.
  - rows: Ordered records. Missing values leave gaps.
  - threshold: Highlight values at or above this number or exact decimal string.
• Sparkline(label, categoryField (static), valueField (static), rows, selection? (static), threshold?, visible?)
  - categoryField: A JSON Pointer within each row, such as measurement/value.
  - valueField: A JSON Pointer within each row, such as measurement/value.
  - rows: Ordered records. Missing values leave gaps.
  - threshold: Highlight values at or above this number or exact decimal string.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
• contains(items, value)
  - Description: Check whether the array contains the exact value.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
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
• get(record, field)
  - Description: Read a row-relative field, or null if the record or field is missing.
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
