# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.analysis/import-sales.v1` | command | installation | Store an exact sales CSV revision and report invalid data rows. |
| `flame.analysis/list-sales-results.v1` | query | installation | List up to 24 recent calculations for a Project sales dataset. |
| `flame.analysis/list-sales.v1` | query | installation | List the current sales datasets in a Project. |
| `flame.analysis/read-sales-result.v1` | query | installation | Read one immutable sales result and check whether its calculation and source are current. |
| `flame.analysis/read-sales.v1` | query | installation | Read the original CSV and quality findings of an exact sales dataset revision. |
| `flame.analysis/run-sales.v1` | command | installation | Calculate and retain monthly sales from an exact dataset revision and cost scenario. |

Capability `flame.analysis.v1` exposes the declared methods. The published contract digest is `47702e9f4a8666f62790b0f514160da285aa7621fcb516959a231c2d19bb42d2`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
