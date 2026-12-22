# Comparisons and evidence

Bind a table and chart to the same rows. Give quantities a unit, preserve
exact decimals as strings and keep missing observations distinct from zero.
Use row-relative field paths such as `measurement/value`. Give each view a
useful label. Search is covered in `references/forms.md`. For two known
observations in metres the linked views can share a single filter.

```a2ui render
root = Column([search, table, chart, trend])
$/draft/search = ""
$/draft/selected = ""
search = Search("Find a site", $/draft/search)
$/data/sites = [{site: "North", distance: "421.50"}, {site: "South", distance: "310.00"}]
table = DataTable("Routes", [{field: "site", label: "Site", kind: "rowHeader"}, {field: "distance", label: "Distance (m)", kind: "quantity"}], $/data/sites, "site", $/draft/selected, $/draft/search)
chart = BarChart("Distance (m)", "site", "distance", $/data/sites, "site", $/draft/selected, $/draft/search)
trend = LineChart("Distance by stop (m)", "site", "distance", $/data/sites, "site", $/draft/selected, $/draft/search)
```

Use `Evidence` for a verified quotation with a real source title and a
location the reader can find. Cite the original source in surrounding
Markdown. Separate interpretation from quoted text. Never invent figures,
quotes or locations. Only values actually returned by a user-triggered
action can populate `$/data/operations`.

Give each row a unique nonempty string key. Use the same key field,
selection binding and filter for all linked views. Selection is optional.
Table sort leaves source order and original row indices intact. The filter
matches any text or scalar value in a row. Filtering preserves selection.
A hidden selection remains in the draft until the user changes or clears it.
Include the selection in an action only if the user expects to send it. Chart thresholds highlight
values at or above the supplied number. Use LineChart for ordered points,
Sparkline for a compact trend, and BarChart for signed comparisons.

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - categoryField: A JSON Pointer within each row, such as measurement/value.
  - filter: Case-insensitive text filter for these rows.
  - keyField: Unique, stable string field for selection. Required with selected.
  - label: Represents a string
  - rows: Ordered records. Missing values leave gaps.
  - selected: Selected row key bound below /draft. Requires keyField.
  - threshold: Highlight values at or above this number or exact decimal string.
  - valueField: A JSON Pointer within each row, such as measurement/value.
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• BarChart(label, categoryField (static), valueField (static), rows, keyField? (static), selected?, filter?, threshold?, visible?)
• DataTable(label, columns (static), rows, keyField? (static), selected?, filter?, visible?)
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
• LineChart(label, categoryField (static), valueField (static), rows, keyField? (static), selected?, filter?, threshold?, visible?)
• Sparkline(label, categoryField (static), valueField (static), rows, keyField? (static), selected?, filter?, threshold?, visible?)

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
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
