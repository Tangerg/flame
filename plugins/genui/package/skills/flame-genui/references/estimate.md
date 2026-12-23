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
price = Metric("Monthly estimate", multiply($/draft/seats, $/data/rate), "USD", baseline={label:"Change from last month",value:48})
controls = ButtonGroup([more, reset], "Seats")
more = Button(addLabel, action=adjustValue("/draft/seats", 1, 1, 20), disabled=equals($/draft/seats,20))
addLabel = Text("Add one")
reset = Button(resetLabel, action=Event("resetDraft"))
resetLabel = Text("Reset")
high = Banner("Review the team plan", tone="warning", visible=compare($/draft/seats, 10, "gte"))
```

Pass writes directly to buttons with a quoted path to an initialized draft
field. Adjustments preserve numeric strings. Use strings for exact decimal
comparisons. Arithmetic gives floating point estimates. Round at display
time. Missing inputs, division by zero, negative square roots and reductions
without observations produce no estimate. A Metric shows a dash. Counting an
empty list gives zero. For a weighted sum use
`aggregate($/draft/items, "sum", "price", "quantity")`.

Show a share using the amount and the same total, without precomputing a
percentage. A zero total leaves both shares unavailable.

```a2ui render
root = Column([inputs, sum, first, second])
$/draft/train = 60
$/draft/taxi = 40
inputs = Grid([train, taxi])
train = NumberField("Train (USD)", $/draft/train, 0, 1000)
taxi = NumberField("Taxi (USD)", $/draft/taxi, 0, 1000)
total = add($/draft/train, $/draft/taxi)
sum = Metric("Total", total, "USD")
first = Meter("Train", $/draft/train, total)
second = Meter("Taxi", $/draft/taxi, total)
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
• clamp(value, min?, max?)
• abs(value)
• min(a, b)
• max(a, b)
• mod(a, b)
• lerp(a, b, t)
• DateTimeInput(value, enableDate (static), enableTime (static), min?, max?, label?, weight? (static), disabled?, visible?, checks? (static))
• dateEquals(a, b)
• dateIsBefore(a, b)
• dateIsBeforeOrEqual(a, b)
• addDays(date, days)
• daysBetween(a, b)
• formatDate(value, format)
• ButtonGroup(children, label, visible?)
• Banner(text, tone? (static), title?, visible?)  tone="default"|"accent"|"success"|"warning"|"danger"
• adjustValue(path, delta, min?, max?)
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• numeric(value, min?, max?)
