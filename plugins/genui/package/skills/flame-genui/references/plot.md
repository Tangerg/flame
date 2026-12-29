# Plot measurements

Choose a plot when the relationship matters. Write units once in the
title and keep labels short. Preserve gaps, irregular spacing and signs.
Use a threshold for a decision and a band for an interval.

For a parameterized curve declare its control and live answer first.
Use a named expression for the rows. Plot has an expandable sortable
table. For a visible sample table pass the same rows to DataTable.
Headers sort automatically. Use `kind:"quantity"` for numeric columns
and put units in labels. For text filtering use
`query = Search("Filter",$/draft/query)` with an empty string default,
then `matches = search($/data/items,$/draft/query)`. Keep supplied units
and give each series a short label. Each series uses the same rows and unit.
Use one of these literal shapes in the series array.

- `{kind:"line",field:"latency",label:"Median"}` for a trend. Use `kind:"area"` to
  fill to zero, `kind:"point"` for separate observations, `kind:"bar"` for grouped
  comparisons with a zero baseline.
- `{kind:"range",field:"start",endField:"end",label:"Working hours"}` spans two
  numbers per row, in ascending order. A category plot containing only ranges
  displays horizontal intervals. Use one consistent time zone and units.
- Omit the axis for ordered categories. Use `"number"` for proportional
  spacing or `"time"` for ISO dates or timestamps with a zone. Numeric and
  time axes sort observations by position. A missing measure leaves a gap.
  For a reading at a fixed x, omit `selection` on the plot and table.
  For scrubbing, `selection` needs a writable `value` like `$/draft/date`.
- A threshold draws a rule and marks values at or above it. A band shades
  an interval. Neither removes observations. The reader can expand the exact
  values. Use Sparkline for a compact single trend.

```a2ui render
root = Column([target, trend])
$/draft/budget = 150
target = Slider("Budget (ms)", 50, 250, $/draft/budget, steps=200)
$/data/builds = [{date:"2026-05-01",p50:110,p95:180},{date:"2026-05-02",p50:95,p95:152},{date:"2026-05-21",p50:90,p95:139}]
$/draft/date = "2026-05-21"
choice = {field:"date",value:$/draft/date}
trend = Plot("Request latency (ms)", "date", [{kind:"line",field:"p50",label:"Median"},{kind:"line",field:"p95",label:"P95"}], $/data/builds, axis="time", selection=choice, threshold=$/draft/budget, band={from:80,to:120,label:"Target range"})
```

Link views to the same selected key. Use unique nonempty text keys or unique
safe integers. Initialize a matching draft value. Use text for IDs. Number and
time axes allow horizontal dragging. Omit a separate slider if the bounds and
step cannot match the available samples.
Resolve the selected record against the visible rows. Keep the full series
when filtering a separate ranking.

```a2ui render
root = Plot("Available hours (UTC)", "city", [{kind:"range",field:"start",endField:"end",label:"Hours"}], $/data/hours, band={from:13,to:16,label:"Overlap"})
$/data/hours = [{city:"London",start:8,end:16},{city:"Boston",start:13,end:21}]
```

Compute rows in a named expression, never assign derive to a data path.
For an explanatory curve choose a small range and a nonzero step.
Decimal steps are fine. Sequence includes the end when reachable and yields one numeric
`value` per row. Derive a fresh numeric field with add, subtract, multiply,
divide or power. Unary abs, floor, ceil, sqrt, sinDeg and cosDeg take only one operand.
Angles use degrees. Use `{field:"value"}` for a direct row operand, a numeric literal
or live binding for a common operand. Keep measurements separate from
simulations. For grouped measurements, `groupBy(rows,"team","avg","ms")`
returns a text `key` and numeric `value` for each team.

```a2ui render
root = Column([rate, result, curve, table])
$/draft/rate = 2
rate = Slider("Units per hour", 1, 5, $/draft/rate, steps=4)
$/draft/hours = 12
result = Metric(formatString("Output at hour ${/draft/hours}"),multiply($/draft/hours,$/draft/rate),"units")
samples = sequence(0, 24, 2)
output = derive(samples,"units","multiply",{field:"value"},$/draft/rate)
sample = {field:"value",value:$/draft/hours}
curve = Plot("Output by hour","value",[{kind:"line",field:"units",label:"Units"}],output,axis="number",selection=sample)
table = DataTable("Samples",[{field:"value",label:"Hour",kind:"quantity"},{field:"units",label:"Units",kind:"quantity"}],output,selection=sample)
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

Search(label,value,placeholder?,weight?*,disabled?,visible?) bind value ?checks
DataTable(label,columns*,rows,selection?*,visible?)
Plot(label,xField*,series*,rows,axis?*,selection?*,threshold?,band?*,visible?) axis="category"|"number"|"time"
Sparkline(label,xField*,valueField*,rows,selection?*,threshold?,visible?)
power(a,b)
atan2Deg(a,b)
sqrt(value)
sinDeg(value)
cosDeg(value)
derive(items,name,op,a,b?) op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"floor"|"ceil"|"sqrt"|"sinDeg"|"cosDeg"
groupBy(items,by,op,field?,weightField?) op="count"|"sum"|"avg"|"min"|"max"
search(items,query)
filter(items,field,op,value) op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
sort(items,field,direction,kind) direction="asc"|"desc" kind="text"|"quantity"
aggregate(items,op,field?,weightField?) op="count"|"sum"|"avg"|"min"|"max"
sequence(start,end,step?)
lookup(items,selection)
get(record,field)
