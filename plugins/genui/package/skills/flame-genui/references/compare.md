# Compare alternatives under a shared assumption

Compare like units over the same period. Keep alternatives side by side
in one Facts group. Never add mutually exclusive costs. Make the decision
readable even at a tie. A positive change can be a cost increase.

Use one shared assumption. Savings equal old cost minus new cost.
Show the live decision including ties. Keep the given rates, units and
duration. Check zero usage. Omit the unit when none was supplied.
Use `Text` alone for a changing recommendation. For a recommendation with
a live amount, put both in one `Sentence`.

```a2ui render
root = Column([jobs, costs, recommendation, chart])
$/draft/jobs = 20
jobs = Slider("Monthly jobs", 0, 50, $/draft/jobs, steps=50)
$/data/flat = 30
metered = multiply(2,$/draft/jobs)
saving = subtract(metered,$/data/flat)
costs = Facts([{label:"Metered",value:metered},{label:"Flat fee",value:$/data/flat},{label:"Savings with flat fee",value:saving}])
recommendation = Text(select(compare(saving,0,"gt"),"Choose the flat fee.",select(compare(saving,0,"lt"),"Pay per job.","Both cost the same.")), visible=required(saving))
usage = sequence(0,50,1)
variable = derive(usage,"byJob","multiply",{field:"value"},2)
rows = derive(variable,"flat","add",0,$/data/flat)
chart = Plot("Cost by monthly jobs","value",[{kind:"line",field:"byJob",label:"Metered"},{kind:"line",field:"flat",label:"Flat fee"}],rows,axis="number")
```

Include the curve only when useful. Sequence includes both endpoints
when the step lands exactly. Its numeric field is `value`. For a base
charge, use one more derive to add it to each row's variable cost.

For a ranking, derive a new cost per row and sort the savings. Use Plot
only for a visual comparison. This example assumes 365 days.

```a2ui render
root = Column([hours, best, verdict, plot])
$/draft/hours = 12
hours = Slider("Hours per day", 0, 24, $/draft/hours, steps=24)
$/data/plans = [{plan:"A",rate:0.5,offer:2400},{plan:"B",rate:0.8,offer:3000}]
usage = derive($/data/plans,"annual","multiply",{field:"rate"},multiply(365,$/draft/hours))
savings = derive(usage,"saved","subtract",{field:"annual"},{field:"offer"})
peak = aggregate(savings,"max","saved")
best = Metric("Best annual difference", round(peak,2))
verdict = Text(select(compare(peak,0,"lt"),"All annual plans cost more.",select(equals(peak,0),"The best plan breaks even.","An annual plan saves money.")))
plot = Plot("Annual savings", "plan", [{kind:"bar",field:"saved",label:"Savings"}], sort(savings,"saved","desc","quantity"))
```

Use `derive` with a fresh simple name, an operation and two operands.
Only a direct derive operand can read a row with `{field:"name"}`.
For two row operations, chain two derives. Keep money in integer minor
units to compare ties. A scalar or live binding applies to all rows. Missing inputs and division by zero leave a gap. Never overwrite an
original field. Filter before sorting and slice only for a requested top set.
If all savings are negative, explain that each offer costs more.

For exact columns use DataTable with `[{field:"plan",label:"Plan",kind:"rowHeader"},{field:"saved",label:"Savings (USD)",kind:"quantity"}]`.
A Plot already includes its data table. Use Disclosure for secondary assumptions. A shared selection like
`{field:"plan",value:$/draft/plan}` uses a unique string key. Initialize the
draft key and use lookup on the visible rows for details.

## Additional signatures

DataTable(label,columns*,rows,selection?*,visible?)
Plot(label,xField*,series*,rows,axis?*,selection?*,threshold?,band?*,visible?) axis="category"|"number"|"time"
Disclosure(label,child,expanded?*,visible?)
power(a,b)
sqrt(value)
derive(items,name,op,a,b?) op="add"|"subtract"|"multiply"|"divide"|"power"|"min"|"max"|"mod"|"atan2Deg"|"abs"|"floor"|"ceil"|"sqrt"|"sinDeg"|"cosDeg"
filter(items,field,op,value) op="gt"|"gte"|"lt"|"lte"|"eq"|"neq"|"is"|"in"
sort(items,field,direction,kind) direction="asc"|"desc" kind="text"|"quantity"
slice(items,start,end?)
aggregate(items,op,field?,weightField?) op="count"|"sum"|"avg"|"min"|"max"
sequence(start,end,step?)
lookup(items,selection)
get(record,field)
