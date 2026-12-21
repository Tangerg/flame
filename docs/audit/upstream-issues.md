# Open upstream issues

Describe the library behavior in terms another consumer could reproduce.
Record its impact on Flame separately, along with the evidence that would
justify revisiting the integration. Keep product decisions in Flame.

## Frame browser retention and fences

In Frame v0.28.0, `Bridge.Retained` identifies an outstanding execution
even after its last Use exits. `Bridge.Poll` identifies fences by scope
generation. These observations have no common key once the grant is gone.
For example, release the last Use, seal a Realm, then lose the proof
channel before the execution proof arrives. The execution still protects
its release. Its previous Use must no longer authorize calls.

Flame remembers the immutable scope reference from the grant for the life
of that execution. Frame alone determines liveness. Revisit this projection
if Frame provides a stable way to correlate a retained execution to its
fence. This is independent of navigation, plugin policy and UI. A missing
proof must never become a successful exit through a timeout.

## Oolong frame admission and physical clicks

In `oolong/ui` v0.41.3, a terminal writer can complete a frame before the
scene commits its hit map. A physical click in that interval has no target,
even if the writer proves the new frame was visible when the click arrived.
This is an intentional safety trade-off. Routing to the old map can activate
the wrong control. The library's own `core/scene` test
`TestAdmissionGapDoesNotAuthorizeThePreviousMap` exercises the gap with two
one-cell frames, independent of any Flame behavior.

The general question is whether input with proof of a specific completed
frame can be associated with that exact frame once its geometry commits.
Uncertain, aborted or evicted frames must never authorize a different target.

In Flame's standalone PTY on v0.38.3, immediately clicking **Edited arguments**
after selecting global approval exposed this ordering. The acknowledged
Oolong host exercises newly displayed targets against the real Runtime.
The standalone PTY uses shortcuts for those transitions and physical clicks
for reader rows and search results. Restore immediate physical clicks on
new controls when the frame guarantee above holds. Keep review, approval and
search behavior in Flame.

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
