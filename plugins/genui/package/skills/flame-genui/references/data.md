# Comparisons and evidence

Bind a table and chart to the same rows. Give quantities a unit, preserve
exact decimals as strings and keep missing observations distinct from zero.
Use row-relative field paths such as `measurement/value`. Give each view a
useful label. For example, for two known observations in metres use

```a2ui render
root = Column([table, chart])
$/data/sites = [{site: "North", distance: "421.50"}, {site: "South", distance: "310.00"}]
table = DataTable("Routes", [{field: "site", label: "Site", kind: "rowHeader"}, {field: "distance", label: "Distance (m)", kind: "quantity"}], $/data/sites)
chart = BarChart("Distance (m)", "site", "distance", $/data/sites)
```

Use `Evidence` for a verified quotation with a real source title and a
location the reader can find. Cite the original source in surrounding
Markdown. Separate interpretation from quoted text. Never invent figures,
quotes or locations. Only values actually returned by a user-triggered
action can populate `$/data/operations`.
