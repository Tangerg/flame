# `flame.filewatch.v1`

Contract digest: `2b0581b5d0c7f42db704a564c1649318df405a90cf122457afbfe10fa09f46a8`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.filewatch/configure.v1` | command | installation | Replace or rearm the trigger at its current revision; omitting trigger disables observation. Configuration acceptance does not claim a live watch. Captured work remains immutable. |
| `flame.filewatch/event.v1` | query | installation | Read one retained observation and its complete original dispatch capture. |
| `flame.filewatch/events.v1` | query | installation | Read at most 256 retained observation headers, newest first. Accepted means core confirmed the captured Run opening, not that execution completed. Pending intents are never pruned. |
| `flame.filewatch/get.v1` | query | installation | Read this installation's single persistent file trigger and configuration revision. |
| `flame.filewatch/status.v1` | query | installation | Inspect the actual background observation revision and failures. A failed watch requires explicit configuration rearm; accepted dispatch intents continue reconciliation. |
