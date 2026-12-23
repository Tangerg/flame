# Adjust an estimate

Use a Slider for quick exploration, NumberField for bounded whole numbers and
a number TextField bound to a string for decimal entry. Label the initial
settings and rate. Show the main estimate before secondary detail. An optional
Metric baseline has a label and a value in the same unit. The signed change
is current minus baseline. A positive change can be a cost increase.

```a2ui render
root = Column([seats, price, controls, high])
$/draft/seats = 3
$/data/rate = 12
seats = NumberField("Seats", $/draft/seats, 1, 20)
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD", {label:"Change from last month",value:48})
controls = ButtonGroup([more, reset], "Seats")
more = Button(addLabel, _, adjustValue("/draft/seats", 1, 1, 20))
addLabel = Text("Add one")
reset = Button(resetLabel, _, Event("resetDraft"))
resetLabel = Text("Reset")
high = Banner("Review the team plan", "warning", _, compare($/draft/seats, 10, "gte"))
```

Pass writes directly to buttons with a quoted path to an initialized draft
field. Adjustments preserve numeric strings. Numeric comparisons use gt, gte,
lt, lte, eq and neq. Use strings for exact decimal comparisons. Arithmetic
gives floating point estimates. Round at display time. Missing inputs,
division by zero, negative square roots and reductions without observations
produce no estimate. A Metric shows a dash. Counting an empty list gives zero.
Use count, sum, avg, min or max. For a weighted sum use
`aggregate($/draft/items, "sum", "price", "quantity")`.

For elapsed calendar days use YYYY-MM-DD. The end date is excluded.
Time zones and times of day are outside these two calendar calculations.

```a2ui render
root = Column([start, length, end])
$/draft/start = "2028-02-28"
$/draft/length = 2
start = DateTimeInput($/draft/start, true, false, _, _, "Start date")
length = NumberField("Duration in days", $/draft/length, 1, 90)
end = Metric("End date", addDays($/draft/start, $/draft/length))
```
