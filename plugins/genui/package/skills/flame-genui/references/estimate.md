# Adjust an estimate

Lead with the quantity being estimated. Pair a result with its unit.
Put assumptions beside the input that changes them. Use a stepper for
whole counts and a slider for exploring a bounded interval.

For a requested baseline show the signed difference in the same unit.

```a2ui render
root = Column([seats, price])
$/draft/seats = 3
seats = NumberField("Seats", $/draft/seats, 1, 20)
$/data/rate = 12
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD", baseline={label:"Change from last month",value:48})
```

Only for requested preset buttons, pass `adjustValue("/draft/seats",5,1,20)`
directly to Button. Keep exact decimals as strings for comparison. Arithmetic
returns numeric estimates. Round only the final result. Empty sums,
division by zero and negative square roots produce a missing estimate. Count of an empty list is zero. Use
`aggregate($/draft/items,"sum","price","quantity")` for a weighted sum.

For capacity, round down to count full containers. Round up for the
number needed. Use a positive divisor for the remainder.

```a2ui render
root = Column([items, boxes])
$/draft/count = 26
items = NumberField("Items",$/draft/count,0,60)
packs = divide($/draft/count,12)
boxes = Facts([{label:"Full boxes",value:floor(packs)},{label:"Loose items",value:mod($/draft/count,12)},{label:"Boxes needed",value:ceil(packs)}])
```

For a share pass the same total to both Meters. A zero total makes both
unavailable. Avoid a second percentage display.

```a2ui render
root = Column([inputs, sum, first, second])
$/draft/a = 60
$/draft/b = 40
inputs = Grid([a,b])
a = NumberField("A",$/draft/a,0,100)
b = NumberField("B",$/draft/b,0,100)
total = add($/draft/a,$/draft/b)
sum = Metric("Total",total)
first = Meter("A",$/draft/a,total)
second = Meter("B",$/draft/b,total)
```

For elapsed calendar days use YYYY-MM-DD. The end date is excluded.
Time zones and times of day are outside these two calendar calculations.
For a localized date label use `formatDate(day, "d MMMM yyyy")`.

```a2ui render
root = Column([start, length, end])
$/draft/start = "2028-02-28"
$/draft/length = 2
start = DateTimeInput($/draft/start, true, false, label="Start date")
length = NumberField("Duration in days", $/draft/length, 1, 90)
end = Metric("End date", addDays($/draft/start, $/draft/length))
```

## Additional signatures

• power(a, b)
• sqrt(value)
• DateTimeInput(value, enableDate*, enableTime*, min?, max?, label?, weight?*, disabled?, visible?, checks?*)
• dateEquals(a, b)
• dateIsBefore(a, b)
• dateIsBeforeOrEqual(a, b)
• addDays(date, days)
• daysBetween(a, b)
• formatDate(value, format)
• ButtonGroup(children, label, visible?)
• Banner(text, tone?*, title?, visible?)  tone="default"|"accent"|"success"|"warning"|"danger"
• adjustValue(path, delta, min?, max?)
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• numeric(value, min?, max?)
