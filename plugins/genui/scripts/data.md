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
