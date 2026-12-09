# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.schedules/create.v2` | command | installation | Create one schedule definition. |
| `flame.schedules/delete.v3` | command | installation | Delete one schedule using its inspected revision. |
| `flame.schedules/list.v2` | query | installation | List schedule definitions and their latest accepted Runs, optionally for a Project. |
| `flame.schedules/runNow.v2` | command | installation | Capture and reconcile one manual Run through its original Runtime acceptance. |
| `flame.schedules/update.v2` | command | installation | Change one schedule using its inspected revision. |

Capability `schedules` exposes the declared methods. The published contract digest is `fab5c565e035106db4206b4d6d49311f70192892674e9c849ca6268e00c80146`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
