# `flame.sandbox.v1`

Contract digest: `7ba995b19908ff5f9fcc5830dd58cbd5d66f4da22c5dc406789405024e71ccee`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.sandbox/execute.v1` | command | installation | Execute a bounded /bin/sh script in a new private native sandbox workspace. Writes stay in that workspace, the configured home is hidden, network is denied and child environment is scrubbed. No CPU or memory quota is promised. Replaying the original command returns its saved outcome; unknown work is never re-executed. |
| `flame.sandbox/limits.v2` | query | installation | Inspect native backend availability and the actual script, timeout and retained-output limits. Availability does not substitute for successful confinement at execution. |
