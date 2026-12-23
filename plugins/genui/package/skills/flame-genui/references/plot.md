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

Link records with unique nonempty text keys or unique safe integers.
Initialize a matching draft value. Use text for IDs. For a numeric sample
linked to a slider, the step and bounds must match the available samples. Resolve the selected record against the visible rows. Keep the full
series when filtering a separate ranking.

```a2ui render
root = Plot("Available hours (UTC)", "city", [{kind:"range",field:"start",endField:"end",label:"Hours"}], $/data/hours, _, _, _, {from:13,to:16,label:"Overlap"})
$/data/hours = [{city:"London",start:8,end:16},{city:"Boston",start:13,end:21}]
```

For an explanatory curve choose a small integer range and a nonzero integer
step. Sequence includes the end when reachable and yields one numeric
`value` per row. Derive a fresh numeric field with add, subtract, multiply,
divide or power. Use `{field:"value"}` for a row operand, a numeric literal
or live binding for a common operand. Keep measurements separate from
simulations. For grouped measurements, `groupBy(rows,"team","avg","ms")`
returns a text `key` and numeric `value` for each team.

```a2ui render
root = Column([rate, curve, hours, total])
$/draft/rate = 2
rate = Slider("Units per hour", 1, 5, $/draft/rate, 4)
samples = sequence(0, 24, 2)
output = derive(samples,"units","multiply",{field:"value"},$/draft/rate)
$/draft/hours = 12
sample = {field:"value",value:$/draft/hours}
curve = Plot("Estimated output over 24 hours", "value", [{kind:"line",field:"units",label:"Units"}], output, "number", sample)
hours = Slider("Hours", 0, 24, $/draft/hours, 12)
total = Metric("At the selected hour", get(lookup(output,sample),"units"), "units")
```

## Common Component Properties

Properties shared across components (listed in component signatures below when supported; component-specific notes override these):
  - label: Represents a string
  - rows: Records with gaps for missing quantities.
  - selection: Map with keys:
    * field - Unique keys matching the selection type. Use nonempty text for IDs or safe integers for samples.
    * value - Bind below /draft. Empty text clears a text key. A numeric key stays selected.
  - threshold: Reference rule. Highlight values at or above this level.
  - visible: A boolean value that can be a literal, a path, or a function call returning a boolean or a validation result object (coerced to its 'valid' boolean).
  - xField: A JSON Pointer within each row, such as measurement/value.

## Positional Component Signatures

Use these exact positional signatures to instantiate components. Do not output property keys:
• Facts(entries (static), visible?)
  - entries: Labeled scalar values for a record detail.
    List of maps keys:
    * label - Represents a string
    * value - A value that can be a literal, a path, or a function call returning any type.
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
• add(a, b)
  - Description: A numeric estimate or null when unavailable.
• aggregate(items, op, field?, weightField?)
  - Description: Reduce items by row-relative field. Count truthy fields or multiply numeric values by weightField. Booleans count as 1 or 0.
  - items: A value that can be a literal, a path, or a function call returning any type.
• derive(items, name, op, a, b)
  - Description: Append a new numeric field per row. Operands are numbers, bindings or {field:"price"}.
  - items: A value that can be a literal, a path, or a function call returning any type.
• divide(a, b)
  - Description: A numeric estimate or null when unavailable.
• filter(items, field, op, value)
  - Description: Match a field by exact value (is), choice membership (in), or numeric comparison.
  - items: A value that can be a literal, a path, or a function call returning any type.
  - value: A value that can be a literal, a path, or a function call returning any type.
• get(record, field)
  - Description: Read a row-relative field, or null if the record or field is missing.
• groupBy(items, by, op, field?, weightField?)
  - Description: Group by a nonempty text field in first-seen order. Returns key and value per group.
  - items: A value that can be a literal, a path, or a function call returning any type.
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
• sort(items, field, direction, kind)
  - Description: Stable order. Use quantity for numbers or exact decimals. Missing values sort last.
  - items: A value that can be a literal, a path, or a function call returning any type.
• sqrt(value)
• subtract(a, b)
  - Description: A numeric estimate or null when unavailable.
