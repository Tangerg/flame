# `flame.usage-reports.v3`

Contract digest: `c343f36a21cfab014c479e072714d716e197a6d2418113d5c8924a088fc46a95`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.usage-reports/capture.v1` | command | installation | Capture a daily or weekly core accounting report with its actual observation time and lower bound. Totals remain core-owned; saved reports are immutable. |
| `flame.usage-reports/delete.v2` | command | installation | Remove one immutable saved report and return its original identity without changing core accounting evidence or totals. |
| `flame.usage-reports/get.v2` | query | installation | Read one saved core report verbatim, preserving missing usage, unknown prices and recorded zeros. |
| `flame.usage-reports/list.v2` | query | installation | List saved accounting report headers in capture order, newest first. |
