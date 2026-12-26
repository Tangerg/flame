# Web research

The installed backend serves the [`flame.web.v1` operations](package/io.github.tangerg.flame/contracts/API_REFERENCE.md)
and the corresponding model Tools. All four operations are reserved for the
host. The public `plugins.call` endpoint rejects them before contacting the
provider. Configure secret inputs `tavily-key`
and `jina-key` on the installation. Missing keys disable the corresponding
operation. Malformed keys prevent startup. Parent credentials stay private
to the parent.

| Tool | Operation | What it reads |
| --- | --- | --- |
| `web_search` | `search.v1` | A fresh [Tavily search](https://docs.tavily.com/documentation/api-reference/endpoint/search). Domain and recency filters apply. Hourly recency is unavailable. |
| `web_fetch` | `fetch.v1` | A fresh [Jina Reader](https://jina.ai/reader/) capture of an absolute HTTP(S) URL without embedded credentials. |
| `web_read_page` | `browse.v1` | A page from the original private snapshot, without network access. |
| `web_request` | `request.v1` | One HTTP GET or HEAD response from an allowed host. |

[Provider clients](backend/sources.go) limit responses to 8 MiB before
[Scope](https://github.com/Tangerg/scope/tree/main/tools/web) decoding
and use a 30-second deadline. Credential-bearing redirects must stay on
the original origin. Provider failures keep their diagnostic cause private.

## Continue a captured page

Fetch records the requested URL, returned format and up to 2 MiB of UTF-8
text, Markdown or HTML. Pass `snapshotId` and the previous `nextOffset` as
`offset`. Offsets count Unicode code points. The optional `limit` ranges
from 1 to 8192 and defaults to 8192. The last page omits `nextOffset`.

[`pages.db`](backend/store.go) retains the newest 32 distinct captures within
64 MiB of encoded content. The ID binds the URL, format and exact text.
Fetching the same page again makes it the newest one. Corrupt records fail
verification. Eviction returns `snapshot_not_found`. Only an explicit fetch
can contact the provider again. Searches are never archived.

## Authorize HTTP requests

Set `http-allowed-hosts` to a JSON array such as
`["api.example.com", "*.example.org"]`. An empty or absent grant denies
all requests. The grant stays fixed during activation and applies to every
redirect. Use `host:port` for a nondefault port. DNS must resolve to public
unicast addresses. A grant cannot authorize private, loopback or link-local
destinations.

GET and HEAD have a two-minute limit and a 256 KiB response cap. Both are
reads, so a request that is stopped, times out or loses its connection is an
ordinary failure and can be sent again.

## Reading recorded results

History reads recorded results without fetching pages or icons. Each page
keeps its own Unicode range and continuation. HTTP headers preserve repeated
values, text retains whitespace and Base64 stays encoded. Malformed results
keep the original source visible. **Copy result** preserves the original JSON.

Follow the [contract publishing workflow](../README.md#publishing-plugin-contracts).
