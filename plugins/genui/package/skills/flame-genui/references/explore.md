# Explore records

Give rows a recognizable name. Preserve the supplied groups. For a
threshold on group totals, group by the given key before filtering.
Put search above the records. Count visible results and keep search
available when none match. Show only new details below a selection.

Declare search first, then the required rows and their filtered total.
Use the same matches for the table and chart. Every table header sorts
both ways. Use `sort` only for a derived ranking. For exact decimal
strings use `kind:"quantity"`. The table menu copies visible rows or a
selection as Markdown. Plot has an expandable table. Include a separate
DataTable for an explicit table, extra fields or independent ranking.

```a2ui render
root = Column([query, total, table, chart, detail])
$/draft/query = ""
query = Search("Find a site", $/draft/query)
$/data/sites = [{site:"North", distance:"421.50", gate:"A"}, {site:"South", distance:"310.00", gate:"B"}]
matches = search($/data/sites, $/draft/query)
total = Metric("Combined distance",aggregate(matches,"sum","distance"),"m")
$/draft/site = ""
choice = {field:"site", value:$/draft/site}
table = DataTable("Sites", [{field:"site", label:"Site", kind:"rowHeader"}, {field:"distance", label:"Distance (m)", kind:"quantity"}], matches, selection=choice)
chart = Plot("Distance (m)","site",[{kind:"bar",field:"distance",label:"Distance"}],matches,selection=choice)
current = lookup(matches, choice)
detail = Facts([{label:"Gate",value:get(current,"gate")}], visible=required(current))
```

- Use unique nonempty text keys for IDs or safe integers for samples.
  Initialize the draft with the same type. Only text keys can be cleared.
  Omit selection on a read-only view. Filtering preserves the key.
  For actions on visible records, use `lookup` against those rows, gate the
  button with `?required` and send only the intended fields of that record.
  A missing or ambiguous record stops an action that uses the lookup.
- Use row-relative fields such as `measurement/value`. Keep identifiers and
  exact decimals as strings. Put units in column and detail labels. Each
  Facts entry takes `label`, `value` and optional `unit`. Missing values differ from
  zero. Match text with `filter(rows,"city","is",$/draft/city)`.
  Use `in` with selected choices. Only numbers and exact decimals support
  `gt`, `gte`, `lt`, `lte`, `eq` and `neq`.
- For a threshold use `filter(matches,"distance","gte",$/draft/min)`.
  For a ranked subset use `slice(sort(matches, "distance", "desc", "quantity"), 0, 3)`.
  Compute totals before slicing unless the question concerns only the subset.
  Header order is local to the table. Keep time series chronological.
  Use the same selection for linked views.
- Use Evidence for a verified quotation with a real source title and location.
  Cite it in Markdown. Never invent figures, quotes or locations. Only results
  of user-triggered operations can populate `$/data/operations`.

To compare weighted quantities, derive a fresh numeric field from two
operands. Pass a row field as `{field:"price"}` and a common value as a
number or binding. Group by a nonempty text field. Each group has a unique
text `key` and a numeric `value`.

```a2ui render
root = Column([days, byTeam])
$/draft/days = 2
days = Slider("Days", 1, 7, $/draft/days, steps=6)
$/data/shifts = [{team:"Blue",hours:4},{team:"Red",hours:3},{team:"Blue",hours:2}]
hours = derive($/data/shifts,"total","multiply",{field:"hours"},$/draft/days)
groups = groupBy(hours,"team","sum","total")
byTeam = DataTable("Coverage", [{field:"key",label:"Team",kind:"rowHeader"},{field:"value",label:"Hours",kind:"quantity"}], sort(groups,"value","desc","quantity"))
```

## Additional signatures

ChoicePicker(label?,variant?*,options*,value,displayStyle?*,filterable?*,weight?*,disabled?,visible?) variant="multipleSelection"|"mutuallyExclusive" displayStyle="checkbox"|"chips" bind value ?checks
Search(label,value,placeholder?,weight?*,disabled?,visible?) bind value ?checks
DataTable(label,columns*,rows,selection?*,visible?)
Plot(label,xField*,series*,rows,axis?*,selection?*,threshold?,band?*,visible?) axis="category"|"number"|"time"
Evidence(title,location,excerpt,child?*,visible?)
formatDate(value,format)
derive(items,name,op,a,b?) op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"floor"|"ceil"|"sqrt"|"sinDeg"|"cosDeg"
groupBy(items,by,op,field?,weightField?) op="count"|"sum"|"avg"|"min"|"max"
search(items,query)
filter(items,field,op,value) op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
sort(items,field,direction,kind) direction="asc"|"desc" kind="text"|"quantity"
slice(items,start,end?)
aggregate(items,op,field?,weightField?) op="count"|"sum"|"avg"|"min"|"max"
lookup(items,selection)
get(record,field)
contains(items,value)
