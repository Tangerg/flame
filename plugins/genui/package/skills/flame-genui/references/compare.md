# Compare alternatives under a shared assumption

Show the decision next to one control. Keep the original rates once. Use
the same units, quantities and duration for both costs. For one alternative,
subtract its cost from the cost it replaces. A positive saving favors the
alternative. Verify at zero usage and at the starting value. A flat fee
cannot save money at zero usage if the other plan is pay as you go.

For example, switching from a metered rate of 2 per job to a flat fee of
30 saves 10 at 20 jobs, ties at 15 and costs 30 more at zero.

```a2ui render
root = Column([jobs, costs, recommendation])
$/draft/jobs = 20
$/data/flat = 30
jobs = Slider("Monthly jobs", 0, 50, $/draft/jobs, steps=50)
metered = multiply(2,$/draft/jobs)
saving = subtract(metered,$/data/flat)
costs = Grid([usage, fixed, difference])
usage = Metric("Metered", metered, "USD")
fixed = Metric("Flat fee", $/data/flat, "USD")
difference = Metric("Savings with flat fee", saving, "USD")
recommendation = Text(select(compare(saving,0,"gt"),"Choose the flat fee.",select(compare(saving,0,"lt"),"Pay per job.","Both cost the same.")))
```

For multiple options, compare hourly usage against the annual offer for
each instance. State the 365-day assumption in the answer.

```a2ui render
root = Column([hours, best, verdict, plot])
$/draft/hours = 12
hours = Slider("Hours per day", 0, 24, $/draft/hours, steps=24)
$/data/plans = [{plan:"A",rate:0.5,offer:2400},{plan:"B",rate:0.8,offer:3000}]
usage = derive($/data/plans,"annual","multiply",{field:"rate"},multiply(365,$/draft/hours))
savings = derive(usage,"saved","subtract",{field:"annual"},{field:"offer"})
peak = aggregate(savings,"max","saved")
best = Metric("Largest annual saving", round(peak,2), "USD")
verdict = Text(select(compare(peak,0,"lt"),"All annual plans cost more.",select(equals(peak,0),"The best plan breaks even.","An annual plan saves money.")))
plot = Plot("Annual savings (USD)", "plan", [{kind:"bar",field:"saved",label:"Savings"}], sort(savings,"saved","desc","quantity"))
```

Use `derive` with a fresh simple name, an operation and two operands.
Only a direct derive operand can read a row with `{field:"name"}`.
For two row operations, chain two derives. Keep money in integer minor
units to compare ties. A scalar or live binding applies to all rows. Missing inputs and division by zero leave a gap. Never overwrite an
original field. Filter before sorting and slice only for a requested top set.
If all savings are negative, explain that each offer costs more.

For exact columns use DataTable with `[{field:"plan",label:"Plan",kind:"rowHeader"},{field:"saved",label:"Savings (USD)",kind:"quantity"}]`.
A Plot already includes its data table. Use Grid for a few comparable metrics
and Disclosure for secondary assumptions. A shared selection like
`{field:"plan",value:$/draft/plan}` uses a unique string key. Initialize the
draft key and use lookup on the visible rows for details.

## Additional signatures

• power(a, b)
• sqrt(value)
• clamp(value, min?, max?)
• abs(value)
• min(a, b)
• max(a, b)
• mod(a, b)
• lerp(a, b, t)
• Facts(entries (static), visible?)
• lookup(items, selection)
• get(record, field)
• Disclosure(label, child (component ID), expanded? (static), visible?)
• DataTable(label, columns (static), rows, selection? (static), visible?)
• Plot(label, xField (static), series (static), rows, axis? (static), selection? (static), threshold?, band? (static), visible?)  axis="category"|"number"|"time"
• sequence(start, end, step?)
• derive(items, name, op, a, b?)  op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"sqrt"|"sinDeg"|"cosDeg"
• aggregate(items, op, field?, weightField?)  op="count"|"sum"|"avg"|"min"|"max"
• filter(items, field, op, value)  op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
• sort(items, field, direction, kind)  direction="asc"|"desc"  kind="text"|"quantity"
• slice(items, start, end?)
