# Local calculations and actions

Pass a function directly as a button action. The first argument of a
write is a quoted path. Never use writes in a display expression, validation
or event payload. Only the current block's draft is writable. The example
uses ButtonGroup from `references/forms.md` and Banner from
`references/layout.md`.

```a2ui render
root = Column([seats, price, controls, high])
$/draft/seats = 3
$/data/rate = 12
seats = Slider("Seats", 1, 20, $/draft/seats, 19)
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD")
controls = ButtonGroup([more, reset], "Seats")
more = Button(addLabel, _, adjustValue("/draft/seats", 1, 1, 20))
addLabel = Text("Add one")
reset = Button(resetLabel, _, Event("resetDraft"))
resetLabel = Text("Reset")
high = Banner("Review the team plan", "warning", _, compare($/draft/seats, 10, "gte"))
```

Use `select(condition, then, else)` for a derived value and `equals` for
string or structural equality. Numeric comparisons accept `gt`, `gte`,
`lt`, `lte`, `eq` and `neq`. Use `sum`, `count`, `avg`, `min` or `max`
with an array and optional field path. Arithmetic makes floating point
estimates. Missing inputs, division by zero, unrepresentable values and
reductions without any usable observations yield no estimate. Count on
an empty list returns zero. Show estimates with Metric, which displays
a dash when unavailable. Compare and sort exact decimals as strings.

Initialize each adjustment target. Use a number for a Slider and a numeric
string for a number TextField. `adjustValue` preserves that type. Guard
adjustments with input checks and never adjust identifiers or exact amounts.
For a weighted sum use
`aggregate($/draft/items, "sum", "price", "quantity")`.
