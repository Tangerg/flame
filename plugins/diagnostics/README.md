# Client diagnostics

Open **Diagnostics** to inspect traces, metrics and logs from this graphical
client's bounded [telemetry buffer](../../sdk/typescript/component/src/telemetry.ts).

- **Search** looks through all three at once, by name, text or ID. Paste a
  request or trace ID to find the calls and logs that carry it. The count
  beside each signal is how many of its records match.
- **Refresh** reads a snapshot. If the read fails, the previous snapshot
  stays visible. Changing language leaves that snapshot and any error intact.
- **Clear** empties the local buffer, discards the displayed snapshot and
  reads again. Until a read succeeds, counts are unknown. Runtime accounting
  and remote telemetry are unaffected.

Select a column heading to sort by it, for example to put the slowest calls or
the errors first. The [tables](component/signals.tsx) start with the newest
traces and logs, and with metrics by name.

Open a row for its start time to the millisecond, its attributes and the
message it carries. A call is listed by its method, and a span without an
error label may have status `ok` or `unset`. The raw record has the exact
name, status and identifiers.

A histogram's count is its number of samples. Its percentiles are the upper
bounds of the buckets they fall in, so they are estimates, while its sum and
average are exact.
