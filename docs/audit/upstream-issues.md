# Open upstream framework issues

## A2UI parser dependency

The locked `@a2ui/react` and `@a2ui/web_core` 0.17.0 packages still resolve
`zod@3.25.76`. A2UI needs to move its parser and React peer dependency to
a release covered by the fix for [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Retest the installed GenUI catalog and bounded document admission when that
dependency advances. Until then, Flame bounds input bytes, JSON nodes, and
depth at the [GenUI document boundary](../../plugins/genui/contracts/document.ts).

## TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.

## Scope model tool schemas

Scope `jsonschema` derives each Go tool schema with the root type repeated
under `$defs` as an encoded `go_…` name, and every `int64` field adds an
`allOf` range overlay. Measured on the 18 direct built-in tools (2026-12-09),
these parts were 13,340 of 24,394 schema characters, about 56%. Every model
request carries them, and the encoded names give the model nothing to read.

Scope should emit the compact model schema: an inline root, `$defs` only for
shared or recursive types under readable names, and integer bounds as plain
`minimum`/`maximum`. Flame does not rewrite Scope schemas. Re-measure the
direct tool declarations after the Scope release that changes this.

## Scope web tool inputs

The `web_request` and `web_search` inputs are Scope types (`httpreq.Request`,
`web.SearchRequest`), so their parameter descriptions come from Scope. The
`method` description and enum list POST, PUT, PATCH and DELETE although the
Flame web plugin admits only GET and HEAD, `headers` mentions configured
default headers that do not exist, `timeout_ms` omits the 30-second default,
`max_results` says "typically 5-10" for a default of 5, and `recency` offers
`hour`, which the search provider refuses. The plugin's Tool descriptions
state the actual limits.

Scope should derive these descriptions and enums from the configured request
policy and provider capabilities. Recheck the captured `web_request` and
`web_search` schemas after that Scope release.

## Scope MCP tool titles

Installed Tools declare an MCP `title`, such as deliverables' "Create a
document", but Scope drops it on both sides. `tool.Definition` has no title,
so a Go server's `RegisterTools` cannot publish one, and `DiscoverTools`
keeps only the name, description, schemas and annotations of a remote Tool.
The transcript therefore labels a plugin call by its model name, such as
`deliverables_create`.

Scope should carry the MCP title in `tool.Definition` and through discovery.
Then Runtime can record it with the Tool reference and the transcript can show
it. Do not list a server's Tools a second time to recover the title.
