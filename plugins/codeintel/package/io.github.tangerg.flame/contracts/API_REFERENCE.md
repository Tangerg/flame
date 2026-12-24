# `flame.code-intelligence.v1`

Contract digest: `6db7fb3d7962ebde53c7cbdac7897d2796fcc74f8f3fda021367b550c2d401dc`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.code-intelligence/format.v1` | query | installation | Compute a transformation of the supplied exact source version without writing workspace files. Absent content means unsupported formatting. |
| `flame.code-intelligence/inspect.v1` | query | installation | Analyze the supplied source version and render newly introduced problems against the captured baseline. Unavailable or stale diagnostics are explicit failures. |
