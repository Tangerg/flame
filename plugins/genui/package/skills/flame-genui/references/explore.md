# Explore records

Every DataTable header already sorts in both directions. For interactive
sorting, use the table alone, with `kind:"quantity"` for exact decimal
strings. A separate direction picker is unnecessary. Use `sort` only
for derived rankings, with literal direction and kind.

Keep source records in `$/data` and user choices in `$/draft`. Give a shared
expression or selection a name and reference it from all linked components in
one block. Express expands these names into bindings. Never initialize a data
path with a function or copy a result back into the draft.

Use a threshold for highlighting. Use `filter` when a condition determines
which rows are included. Derive changing conclusions and metrics from that
same set. Keep follow-up optional. Use a button only to continue a task.

```a2ui render
root = Column([query, table, detail])
$/data/sites = [{site:"North", distance:"421.50"}, {site:"South", distance:"310.00"}]
$/draft/query = ""
$/draft/site = ""
query = Search("Find a site", $/draft/query)
matches = search($/data/sites, $/draft/query)
choice = {field:"site", value:$/draft/site}
table = DataTable("Sites", [{field:"site", label:"Site", kind:"rowHeader"}, {field:"distance", label:"Distance (m)", kind:"quantity"}], matches, selection=choice)
current = lookup(matches, choice)
detail = Facts([{label:"Site",value:get(current,"site")}, {label:"Distance (m)",value:get(current,"distance")}], visible=required(current))
```

- Use unique nonempty text keys for IDs or safe integers for samples.
  Initialize the draft with the same type. Only text keys can be cleared.
  Omit selection on a read-only view. Filtering preserves the key.
  For actions on visible records, use `lookup` against those rows, gate the
  button with `?required` and send only the intended fields of that record.
  A missing or ambiguous record stops an action that uses the lookup.
- Use row-relative fields such as `measurement/value`. Keep identifiers and
  exact decimals as strings. Put units in column and detail labels. Each
  Facts entry takes only `label` and `value`. Missing values differ from
  zero. Use `is` for exact equality, `in` with selected choices, and
  `gt`, `gte`, `lt`, `lte`, `eq`, `neq` for numeric comparisons.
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

• Facts(entries (static), visible?)
• lookup(items, selection)
• get(record, field)
• DataTable(label, columns (static), rows, selection? (static), visible?)
• Evidence(title, location, excerpt, child? (static), visible?)
• Search(label, value, placeholder?, weight? (static), disabled?, visible?, checks? (static))
• ChoicePicker(label?, variant? (static), options (static), value, displayStyle? (static), filterable? (static), weight? (static), disabled?, visible?, checks? (static))  variant="multipleSelection"|"mutuallyExclusive"  displayStyle="checkbox"|"chips"
• search(items, query)
• filter(items, field, op, value)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
• sort(items, field, direction, kind)  direction="asc"|"desc"  kind="text"|"quantity"
• slice(items, start, end?)
• contains(items, value)
• derive(items, name, op, a, b?)  op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"sqrt"|"sinDeg"|"cosDeg"
• groupBy(items, by, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• formatDate(value, format)
