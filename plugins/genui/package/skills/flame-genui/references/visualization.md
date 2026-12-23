# Plot measurements

Use Plot to show relationships that a table alone would hide. Name the unit
and give every series a short label. Each series uses the same rows and unit.
Use one of these literal shapes in the series array.

- `{kind:"line",field:"latency",label:"Median"}` for a trend. Use `area` to
  fill to zero, `point` for independent observations, `bar` for grouped
  comparisons with a zero baseline.
- `{kind:"range",field:"start",endField:"end",label:"Working hours"}` spans two
  numbers per row, in ascending order. A category plot containing only ranges
  displays horizontal intervals. Use one consistent time zone and units.
- Omit the axis for ordered categories. Use `"number"` for proportional
  spacing or `"time"` for ISO dates or timestamps with a zone. Numeric and
  time axes sort observations by position. A missing measure leaves a gap.
- A threshold draws a rule and marks values at or above it. A band shades
  an interval. Neither removes observations. The reader can expand the exact
  values. Use Sparkline for a compact single trend.

```a2ui render
root = Column([target, trend, detail])
$/data/builds = [{date:"2026-05-01",p50:110,p95:180},{date:"2026-05-02",p50:95,p95:152},{date:"2026-05-21",p50:90,p95:139}]
$/draft/date = "2026-05-21"
$/draft/budget = 150
choice = {field:"date",value:$/draft/date}
target = Slider("Budget (ms)", 50, 250, $/draft/budget, 200)
trend = Plot("Request latency (ms)", "date", [{kind:"line",field:"p50",label:"Median"},{kind:"line",field:"p95",label:"P95"}], $/data/builds, "time", choice, $/draft/budget, {from:80,to:120,label:"Target range"})
selected = lookup($/data/builds, choice)
detail = Facts([{label:"Build",value:get(selected,"date")},{label:"P95 (ms)",value:get(selected,"p95")}], required(selected))
```

For a shared selection and record details see `references/data.md`.
Keep the full series when filtering a separate ranking.

```a2ui render
root = Plot("Available hours (UTC)", "city", [{kind:"range",field:"start",endField:"end",label:"Hours"}], $/data/hours, _, _, _, {from:13,to:16,label:"Overlap"})
$/data/hours = [{city:"London",start:8,end:16},{city:"Boston",start:13,end:21}]
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - label: Represents a string
  - rows: Records with gaps for missing quantities.
  - selection: Map with keys:
    * field - Unique, nonempty string key within each record.
    * value - The selected key. Bind below /draft in a view.
  - threshold: Reference rule. Highlight values at or above this level.
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - xField: A JSON Pointer within each row, such as measurement/value.

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Plot(label, xField (static), series (static), rows, axis? (static), selection? (static), threshold?, band? (static), visible?)
  - series: Shared units. A range spans field to endField.
    List of maps keys:
    * label - Represents a string
    * field - A JSON Pointer within each row, such as measurement/value.
    * kind
  - axis: Category order, proportional number, or ISO dates and instants. Must be one of: 'category', 'number', 'time'
  - band: Map with keys:
    * from
    * to
    * label - Represents a string
• Sparkline(label, xField (static), valueField (static), rows, selection? (static), threshold?, visible?)
  - valueField: A JSON Pointer within each row, such as measurement/value.

## Positional Function Signatures

Use these exact positional signatures to instantiate check rules or logic functions:
