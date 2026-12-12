# Web research

The installed backend owns Jina Reader fetching, Tavily search, allowlisted HTTP
requests and a private page snapshot archive. Typed `flame.web.v1` operations and
the `search`, `fetch`, `read_page` and `request` model Tools enter the same use cases. Provider clients come from
released Scope; credentials are optional private installation inputs `jina-key`
and `tavily-key`. An unset input explicitly refuses that provider's operation.
Malformed configured values refuse backend startup. Parent process credentials
do not become installation inputs.
Runtime prefixes these Tool names with the installed server name, so the model
calls and the transcript records `web_search`, `web_fetch`, `web_read_page` and
`web_request`.

Search accepts Scope's query, result count, domain filters and recency vocabulary.
Tavily refuses unsupported hourly recency. Queries are bounded to 8192 bytes;
encoded search results are bounded to 128 KiB and the requested result count.
Every search contacts the configured provider. Search responses are not retained
in the archive.

Fetch accepts an absolute HTTP(S) URL without embedded credentials and Scope's
markdown, HTML or text format. Every fetch contacts Jina Reader, admits its actual
response format and captures up to two MiB of UTF-8 content. The response contains
an immutable content-qualified `snapshotId`, source URL, total Unicode codepoints
and a first page of up to 8192 codepoints. The source URL records the requested
resource, rather than inventing the reader's final redirect target.

Use `browse.v1` with that ID, an explicit `offset` and an optional `limit` from 1 to 8192 (default 8192) to
continue. `nextOffset` is absent at the end. Browse reads exactly that captured
version without provider I/O, even when a later fetch observes changed content.
It is a snapshot reader; it does not run JavaScript or control a graphical browser.

Private `web.db` retains the newest 32 distinct captures within a 64 MiB logical
budget for encoded URL, format and text. The SHA-256 snapshot ID is derived
from those stored bytes and verified on read. Repeated identical captures share
an ID and retain their original insertion order. Evicted snapshots return `snapshot_not_found`, never a
silent refetch. Stored IDs bind URL, format and exact content; corrupt records
refuse instead of being overwritten or substituted. The archive stores neither
API keys nor a mutable "latest page" pointer.

HTTP provider responses are bounded to eight MiB before Scope decoding, requests
have a 30-second deadline and credential-bearing redirects remain on their
original origin. Unexpected read failures retain their diagnostic `Cause()` while
the model receives a definite failed read. Cancellation retains core control
semantics. The plugin constructs SaaS clients; model provider construction,
execution, waiting recovery and accounting retain their core owners.

Configure Jina and Tavily credentials as this package's installed secret inputs.

HTTP requests use the installed package's `http-allowed-hosts` input, a JSON
array such as `["api.example.com", "*.example.org"]`. This host-supplied grant
is fixed for an activation and cannot be widened by model arguments. An absent
or empty grant refuses HTTP requests. Scope enforces the same grant on redirects,
allows GET and HEAD, and bounds responses to 256 KiB and requests to two minutes.
Host patterns without a port authorize only the scheme's default port; a different
port requires an explicit `host:port` grant. Scope's own transport admits only
public unicast addresses, including after DNS resolution. A host grant cannot
authorize loopback, private or link-local destinations.
The request and response retain Scope's byte-preserving content encoding.

`request.v1` is a command. Its private admission records the exact input before
network dispatch. A successful response or proved pre-dispatch refusal produces
one original receipt shared by typed calls and model Tool recovery. Cancellation,
transport failure and incomplete responses leave the command unconfirmed; neither
receipt lookup nor another invocation of that identity can resend it.

## Reading recorded results

This package declares readers for its own `search`, `fetch`, `read_page` and
`request` Tools. Their source is the recorded installation, server and Tool
name. They never run a request or load a favicon when history opens.

Search shows the recorded title, URL, snippet, source and publication time when
available. An absent or repeated title leaves a single URL. Find and selection
include the supporting text. Copy result retains the complete original JSON.
Pages retain their URL, snapshot identity, Unicode range and continuation
offset. More pages stays visible during Find. The reader never joins pages.

HTTP results keep one line per header value and a blank line before the body
when headers exist. UTF-8 and whitespace stay literal. Base64 content is labeled
and stays encoded. Unknown fields, inconsistent ranges and malformed responses
leave the original source visible.

Provider contracts: [Scope web](https://github.com/Tangerg/scope/tree/main/tools/web),
[Jina Reader](https://jina.ai/reader/) and
[Tavily Search](https://docs.tavily.com/documentation/api-reference/endpoint/search).

Follow [the contract publishing workflow](../README.md#publishing-plugin-contracts).
