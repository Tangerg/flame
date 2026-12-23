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
target = Slider("Budget (ms)", 50, 250, $/draft/budget, steps=200)
trend = Plot("Request latency (ms)", "date", [{kind:"line",field:"p50",label:"Median"},{kind:"line",field:"p95",label:"P95"}], $/data/builds, axis="time", selection=choice, threshold=$/draft/budget, band={from:80,to:120,label:"Target range"})
selected = lookup($/data/builds, choice)
detail = Facts([{label:"Build",value:get(selected,"date")},{label:"P95 (ms)",value:get(selected,"p95")}], visible=required(selected))
```

Plot already inspects points. With `selection` a number or time axis
also accepts horizontal dragging. Link other views to the same key. Use unique nonempty text keys or unique safe integers.
Initialize a matching draft value. Use text for IDs. For a numeric sample
linked to a slider, the step and bounds must match the available samples.
Resolve the selected record against the visible rows. Keep the full series
when filtering a separate ranking.

```a2ui render
root = Plot("Available hours (UTC)", "city", [{kind:"range",field:"start",endField:"end",label:"Hours"}], $/data/hours, band={from:13,to:16,label:"Overlap"})
$/data/hours = [{city:"London",start:8,end:16},{city:"Boston",start:13,end:21}]
```

Compute rows in a named expression, never assign derive to a data path.
For an explanatory curve choose a small integer range and a nonzero integer
step. Sequence includes the end when reachable and yields one numeric
`value` per row. Derive a fresh numeric field with add, subtract, multiply,
divide or power. Unary abs, sqrt, sinDeg and cosDeg take only one operand.
Angles use degrees. Use `{field:"value"}` for a direct row operand, a numeric literal
or live binding for a common operand. Keep measurements separate from
simulations. For grouped measurements, `groupBy(rows,"team","avg","ms")`
returns a text `key` and numeric `value` for each team.

```a2ui render
root = Column([rate, curve, hours, total])
$/draft/rate = 2
rate = Slider("Units per hour", 1, 5, $/draft/rate, steps=4)
samples = sequence(0, 24, 2)
output = derive(samples,"units","multiply",{field:"value"},$/draft/rate)
$/draft/hours = 12
sample = {field:"value",value:$/draft/hours}
curve = Plot("Estimated output over 24 hours", "value", [{kind:"line",field:"units",label:"Units"}], output, axis="number", selection=sample)
hours = Slider("Hours", 0, 24, $/draft/hours, steps=12)
total = Metric("At the selected hour", get(lookup(output,sample),"units"), "units")
```

For an animated sweep, give the slider an integer division count and
`playback="motion"`. Use `playback="steps"` for slow steps. No autoplay.

```a2ui render
root = Column([phase, wave])
$/draft/phase = 0
phase = Slider("Phase (degrees)", 0, 360, $/draft/phase, steps=36, playback="motion")
samples = sequence(0,360,10)
angles = derive(samples,"angle","add",{field:"value"},$/draft/phase)
curve = derive(angles,"y","sinDeg",{field:"angle"})
wave = Plot("Sine", "value", [{kind:"line",field:"y",label:"Amplitude"}], curve, axis="number")
```

## Additional signatures

• Facts(entries (static), visible?)
• lookup(items, selection)
• get(record, field)
• Plot(label, xField (static), series (static), rows, axis? (static), selection? (static), threshold?, band? (static), visible?)  axis="category"|"number"|"time"
• Sparkline(label, xField (static), valueField (static), rows, selection? (static), threshold?, visible?)
• sinDeg(value)
• cosDeg(value)
• atan2Deg(a, b)
• sequence(start, end, step?)
• derive(items, name, op, a, b?)  op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"sqrt"|"sinDeg"|"cosDeg"
• groupBy(items, by, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• sort(items, field, direction, kind)  direction="asc"|"desc"  kind="text"|"quantity"
• filter(items, field, op, value)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
• power(a, b)
• sqrt(value)
