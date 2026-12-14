# Usage

Open **Usage** to inspect all retained activity or the last 7 or 30 days.
The [component](component/component.tsx) reads `usage.summary`. A new period
cancels the previous read. If a read fails, the report keeps its last
successful period and totals. Changing language leaves the request alone.

## Interpret the totals

[Runtime accounting](../../runtime/internal/application/agent/sessions/usage_reporter.go)
counts each retained provider attempt once, including auxiliary calls, work
in progress and calls outside a Run. Adding Run totals would count some
attempts twice. An empty report only describes the evidence still available.

- Coverage shows how many attempts reported tokens and how many have prices.
  A recorded zero is a measurement. Missing usage contributes no estimate.
- The known cost is a subtotal until every attempt has a price. Small
  nonzero charges remain visible even below $0.000001.
- Group by provider, served model, UTC start day, origin or association.
  A Session bucket contains calls without a Run. Unattached calls have
  neither a Session nor a Run. Filtering matches labels and original keys
  locally and leaves the totals intact.

Use [saved reports](../usagereports/README.md) to keep a snapshot. For an
independent build, follow the [author workflow](../README.md#independent-author-projects-and-release-packages).
