# Feature operations

Generated from the feature's Go-owned method contracts.

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.hooks/discover.v1` | query | installation | Read ordered lifecycle rules. Exclude all repository configuration when the Runtime has not admitted its trust. |
| `flame.hooks/evaluate.v1` | command | installation | Evaluate one captured lifecycle event and return advice. The Runtime retains trust, command material bounds and final authorization. |

Capability `flame.hooks.v1` exposes the declared methods. The published contract digest is `0f03eeddbc1c50c13b4e30c585679a626720e9488ec9867afba7531bcb35a17d`.

`capability.generated.json` preserves the published descriptor. `schema.json` and the method references are presentation projections.
