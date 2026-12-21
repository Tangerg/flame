# Open upstream issues

Keep a workaround here only while Flame depends on an upstream contract
that cannot yet meet the application's needs. Record the affected boundary
and the condition for removing the workaround.

## Oolong frame admission and physical clicks

With `oolong/ui` v0.38.3, the writer can finish a frame before the scene
commits its hit map. A PTY can then see the complete frame and click a
control while the scene has withdrawn its input geometry. The click is
discarded even when the writer proves that exact frame had reached the
terminal before input arrived. This affected opening review forms, inspecting
edited approval arguments, finding text in the reader and clearing
transcript search. In a standalone PTY, selecting global approval and
immediately clicking **Edited arguments** delivered both mouse events
before the queue returned for the visible frame.

Exercise these newly displayed mouse targets with the acknowledged Oolong
host and the real Runtime. The standalone PTY exercises their keyboard
shortcuts and still sends physical clicks to select reader rows and jump
between search results. Restore immediate PTY clicks on the affected
controls when Oolong can bind input to a completed frame during admission
without routing uncertain clicks to a different frame.

## MCP Go SDK fork

Scope, Frame and Flame use `Tangerg/go-sdk`, upstream
`modelcontextprotocol/go-sdk` with local patches for elicitation content, exact form
values and numeric bounds, schema number precision, frame budgets and
cancellation across shutdown. The fork retains the received `CallToolResult`,
validates result states and required content fields, preserves precise
metadata and annotations, and distinguishes missing payloads from empty
strings and structured null.
The transport also distinguishes local pre-send rejection from a lost reply,
reports HTTP status, scopes OAuth token acquisition to each request and
rejects repeated pagination cursors. Its SSE reader preserves committed
cursor updates and resets across reconnects, bounds each wire block and
closes the response stream as soon as the call finishes. The JSON-RPC decoder checks envelope
shape and required error fields before decoding payloads. Return to the
released SDK when upstream supports these guarantees and the MCP integration
checks pass.

## A2UI parser dependency

The locked `@a2ui/agent@0.4.0`, `@a2ui/react@0.17.1` and `@a2ui/web_core@0.18.0` still resolve
`zod@3.25.76`. A2UI needs to move its parser and React peer dependency to
a release covered by the fix for [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5).

Retest the installed GenUI catalog and bounded Express admission when that
dependency advances. Until then, Flame limits the incoming [Express source](../../plugins/genui/component/expressSurface.ts)
and bounds the [surface graph and action context](../../plugins/genui/component/policy.ts)
by size, node count and depth. Graph checks run after compilation.

## TanStack Hotkeys recording guard

The [recording guard](https://github.com/TanStack/hotkeys/blob/main/packages/hotkeys/src/_recording-guard.ts)
keeps a captured key pending if WebKit drops its release. A new press of the
same shortcut can then be ignored after recording ends. The
[Web build](../../apps/web/vite.config.ts) clears that pending entry on a new
non-repeating keydown and preserves the guard for repeats.

Remove the transform when the selected release handles that press itself.
Verify in the packaged macOS app by recording Command+K, canceling its
reassignment, and immediately pressing Command+K to open session search.
