# `flame.filewatch.v1`

Contract digest: `168ae31ee0b488eb19c7a2d440ca8e2aa88c54d8ea2081dde62abd68e3c0fb42`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.filewatch/configure.v1` | command | installation | Replace or rearm the trigger at its current revision; omitting trigger disables observation. Configuration acceptance does not claim a live watch. Captured work remains immutable. |
| `flame.filewatch/event.v1` | query | installation | Read one retained observation and its complete original dispatch capture. |
| `flame.filewatch/events.v1` | query | installation | Read at most 256 retained observation headers, newest first. A destination names the Run that Runtime started, not that it completed. A refusal says why none will start. An observation with neither is pending and is never pruned. |
| `flame.filewatch/get.v1` | query | installation | Read this installation's single persistent file trigger and configuration revision. |
| `flame.filewatch/status.v1` | query | installation | Inspect the actual background observation revision and failures. A failed watch requires explicit configuration rearm. What it retained before still starts. |
