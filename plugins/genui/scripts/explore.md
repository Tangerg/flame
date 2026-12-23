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
