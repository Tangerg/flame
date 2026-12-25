# Usage

Open **Usage** to inspect all retained activity or the last 7 or 30 days.
The [component](component/component.tsx) reads `usage.report` twice: by day
for the totals and the plot, and by the chosen group for the breakdown. A new
period, group or day cancels the read it replaces. If a read fails, the page
keeps its last successful values. Changing language leaves the requests alone.

## Read the page

The three totals choose what the plot and the breakdown compare. Point at a
day, or move to it with the arrow keys, to read its totals. Choose it to
break down that day alone. Days start at midnight in the client's time zone.
Every calendar day of the period has a place in the plot, including those
without calls.

Group the breakdown by model, provider, day, purpose, session or project.
The purpose separates the conversation from background work, such as titles
and compaction, and from the models that plugins call for themselves. The
project of a call is fixed when it starts. A group with ten or more rows
can be filtered by label or original key, which leaves the totals intact.
Open a row for every value it recorded.

## Interpret the totals

[Runtime accounting](../../runtime/internal/application/agent/sessions/usage_reporter.go)
counts each recorded model call once, including calls in progress and calls
outside a Run. Adding up Runs would miss the latter and count the usage of a
copied Session twice. An empty report only describes the calls still recorded.

- The details show how many calls reported tokens and how many have a price.
  A recorded zero is a measurement. Missing usage contributes no estimate.
- Every cost is an estimate from the provider's list prices. One that rounds
  to nothing is shown as less than the smallest unit, and in full in its row.

Use [saved reports](../usagereports/README.md) to keep a snapshot. For an
independent build, follow the [author workflow](../README.md#independent-author-projects-and-release-packages).
