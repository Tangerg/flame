# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.sandbox/execute.v1` | command | installation | Execute a bounded /bin/sh script in a new private native sandbox workspace. Writes stay in that workspace, the configured home is hidden, network is denied and child environment is scrubbed. No CPU or memory quota is promised. Replaying the original command returns its saved outcome; unknown work is never re-executed. |
| `flame.sandbox/limits.v2` | query | installation | Inspect native backend availability and the actual script, timeout and retained-output limits. Availability does not substitute for successful confinement at execution. |

Capability `flame.sandbox.v1` exposes the declared methods. The published contract digest is `004ef34abcb42585bc6a052262e4d55146c475fcef96d261f08ee2e83543be71`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
