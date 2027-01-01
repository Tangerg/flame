# `flame.session-search.v1`

Contract digest: `1441942e03b888a9e8148bef8177c7fc1b4c3aebae90d0b8b453d2bf298ca27e`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.session-search/find.v1` | query | installation | Find what was said in Sessions. A message has to contain every word of the query, also as the beginning of a longer one. Each Session appears once with its newest match, newest first, at most 20 of them. |
