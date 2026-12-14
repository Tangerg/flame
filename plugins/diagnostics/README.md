# Client diagnostics

Open **Diagnostics** to inspect traces, metrics and logs from this graphical
client's bounded [telemetry buffer](../../sdk/typescript/component/src/telemetry.ts).

- **Refresh** reads a snapshot. If the read fails, the previous snapshot
  stays visible. Changing language leaves that snapshot and any error intact.
- **Clear** empties the local buffer, discards the displayed snapshot and
  reads again. Until a read succeeds, counts are unknown. Runtime accounting
  and remote telemetry are unaffected.

The [reader](component/component.tsx) shows the newest traces and logs first.
Expand a log to see the complete body and stack indentation. A span without
an error label may have status `ok` or `unset`. Inspect the raw record for
the exact status, attributes and identifiers.

Metrics appear in key order. A histogram count measures samples. Its sum,
percentiles and average use the recorded unit.
