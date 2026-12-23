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
without attempts.

Group the breakdown by model, provider, day, origin, session or project.
Project attribution is captured at dispatch. A group with ten or more rows
can be filtered by label or original key, which leaves the totals intact.
Open a row for every value it recorded.

## Interpret the totals

[Runtime accounting](../../runtime/internal/application/agent/sessions/usage_reporter.go)
counts each retained provider attempt once, including auxiliary calls, work
in progress and calls outside a Run. Adding Run totals would count some
attempts twice. An empty report only describes the evidence still available.

- Coverage shows how many attempts reported tokens and how many have prices.
  A recorded zero is a measurement. Missing usage contributes no estimate.
- Catalog estimates are separate from reported charges. A charge that rounds
  to nothing is shown as less than the smallest unit, and in full in its row.

Use [saved reports](../usagereports/README.md) to keep a snapshot. For an
independent build, follow the [author workflow](../README.md#independent-author-projects-and-release-packages).
