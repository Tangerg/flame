# `flame.web.v1`

Contract digest: `245940e09a80571a5d7b25cdba3aa9050dd386528424d187f001ded6b6623e37`

| Method | Kind | Target | Description |
| --- | --- | --- | --- |
| `flame.web/browse.v1` | query | installation | Read a bounded page of a previously captured snapshot by ID and Unicode codepoint offset. This reads captured material without network I/O; an evicted snapshot is refused. |
| `flame.web/fetch.v1` | query | installation | Fetch a URL through configured Jina Reader credentials and capture a private immutable snapshot. Return its first 8192 Unicode codepoints and exact continuation offset. |
| `flame.web/request.v1` | query | installation | Read from one host of the installed allowlist with an HTTP GET or HEAD request; other methods are refused. Responses are bounded to 256 KiB. |
| `flame.web/search.v1` | query | installation | Search through configured Tavily credentials with a query up to 8192 bytes, honoring explicit domain and supported recency filters. Each call queries the provider; results are bounded to 128 KiB. |
