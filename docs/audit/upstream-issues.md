# Upstream framework issues

An entry identifies a reproducible problem in a framework contract or implementation, the versions exercised, and the smallest framework change that would address it. Flame owns its product policies, including Session and Run lifecycle, persisted history, receipts, accounting, and presentation. An integration defect in those policies belongs in Flame.

## Ownership

| Project | Framework responsibility |
| --- | --- |
| Scope | AI contracts, provider protocols, and durable agent execution. [Scope boundaries](https://github.com/Tangerg/scope/blob/2c1a6afbdaec39fcdefe76b8859bde60cced9d65/README.md#boundaries) |
| Dougong | TypeScript plugin composition, atomic host publication, resource lifetimes, and observation. [Dougong packages](https://github.com/Tangerg/dougong/blob/85ca855ada3709484bd8984d21cbe0b17108a91a/README.md) |
| Oolong | Terminal rendering, input, scene identity, streaming content, and output admission. [Oolong architecture](https://github.com/Tangerg/oolong/blob/4d49204c89a66adac6c0767457b41e139e6c7ebf/README.md#build-from-layers) |
| Frame | Plugin contracts, frozen service bindings, invocation evidence, and managed resource lifetimes. [Frame responsibilities](https://github.com/Tangerg/frame/blob/a649f2a498f0e706ce57ab092b60d71292491eb0/README.md) |

Framework changes use framework-native types and standalone fixtures. Flame translates those contracts into its product model and verifies the integration against released modules.

## Oolong frame completion on Unix terminals (UI v0.32.0)

The Linux CLI dropped Enter in two of eight mixed approval and question reviews after a PTY had received the complete prompt. A separate macOS PTY received frame 130 while the writer still reported frame 129. The scene therefore discarded a key intended for the visible prompt.

Oolong UI v0.32.1 publishes the frame receipt with the final successful nonblocking write. Waiting for terminal capacity leaves the previous completed frame available to input readers. The mixed review completed sixteen consecutive times with the fix. [Oolong change and PTY regression](https://github.com/Tangerg/oolong/commit/566174e81b7f706be3d1fa2184323c67e904ee8a)

## Oolong terminal completion and PTY resize (UI v0.30.0)

Oolong UI v0.30.1 resolves both defects. [Fix commit](https://github.com/Tangerg/oolong/commit/82655f8490f389abfc660f3054de3718e736e2ff)

- **Modal input after a completed write.** A real Flame PTY review stalled after sending approval navigation or a text answer. A standalone program reproduced a completed modal write followed by a key delivered before the program handled the writer's change notification. The frame contained the prompt and the writer had advanced, but the scene still discarded the key using its earlier completion projection. Refresh the scene's projection from the writer before routing input to a modal whose frame is pending. The same probe verifies that input sent before the writer completes still stays out of the new modal. [Input dispatch](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/core/program/run.go) [Modal input](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/core/scene/event.go)
- **Screen decoding across resize.** A separate Flame PTY review stalled with a malformed UTF-8 error after resizing. The assertion harness starts decoding at the current byte count when requesting a new size. A standalone probe splits a valid renderer frame inside a border character at that point. The complete byte stream is valid UTF-8, yet the decoder keeps failing after a full redraw. Preserve parser continuity across the resize and make the completed replacement frame the evidence for assertions at the new geometry. [Transcript geometry](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/uitest/ptytest/transcript.go)

## Frame browser control over HTTP/1.1

On 2026-11-24 concurrent component acquisitions exhausted the shared HTTP/1.1
connection pool. Each acquisition waited for work the same page needed another
connection to prepare. Idle short polling also sent approximately ten requests
per second at a 100 ms interval.

Frame now serializes acquisition on the original Realm control channel, including
product-selected grants. Its bounded poll wakes when plans or fences change. The
transport regression completed eight concurrent grants and an unrelated request
through two HTTP/1.1 connections. Flame's component loader uses the Realm's
`acquireFrom` queue to acquire the installation selected by the product. [Frame control change](https://github.com/Tangerg/frame/commit/5ba0a8e)

An empty poll reads the pending projection immediately. A caller opts into
waiting for a change on that same projection. When a workbench stops, its HTTP
server cancels idle polls and closes browser connections that have not sent
request headers. [Poll contract](https://github.com/Tangerg/frame/commit/d09314d) [HTTP shutdown](https://github.com/Tangerg/frame/commit/3c8d168)

The independent author workflows exposed a second dependency on polling. A
completed query could leave the Host protecting the old release until the next
poll, and an immediate plugin update failed. Recording a close proof now wakes
delivery. An author task joins the Host acknowledgement before completing its
explicit close. [Frame proof delivery](https://github.com/Tangerg/frame/commit/f7369d5)

## Frame browser Realms that end without a controlled close

Chrome reload with an active component left an approved attempt after Runtime
restart on 2026-12-01 with Frame v0.7.0. The old JavaScript heap held the exact
execution, scope, and instance identities required for its normal close proof.
Flame admits new plugin work after process recovery and binding settlement.
Outstanding browser executions and Uses still protect their own release contents.

Frame's native document host retains a destruction handle when it creates a new
Realm. The development host can attest a child process's exit when that process
hosted the original document. In Chromium mode the child controls a separate
browser. Losing this coordinator leaves the document's obligations pending.
Frame fences a witnessed Realm, persists its exact ID and epoch, settles its Uses
and executions, and continues an interrupted settlement on reconstruction. Other
windows sharing the same installation retain their original Uses. The handler
for business commands continues to own their receipts. [Frame document ownership](https://github.com/Tangerg/frame/commit/eab7c14) [Development host evidence](https://github.com/Tangerg/frame/commit/c236d86)

Ordinary Web refresh, disconnection and background suspension supply no evidence
of destruction to the Runtime. The desktop shell's window-closing notification
precedes destruction and carries no identity for the remote JavaScript heap.
These hosts retain the outstanding obligations. The Runtime query
`plugins.listBrowserRetention` identifies their Realm, execution, Use, and release.
The resume credential authorizes the original document to reconnect.

## Frame process retirement after a close timeout (Frame v0.5.0)

A foreground Runtime with live packaged backends began shutdown while its
original runner was suspended. After the configured process-close timeout,
the runner resumed and answered again. The Runtime and Frame instance
retirements stayed in `WaitReleased` (reproduced 2026-11-30 with real runner and
managed processes).

An ordinary CLI quit reproduced the same pending release on 2026-11-30.
The terminal loop returned after opening a new Session. While the CLI awaited
Runtime shutdown, the Frame owner and a Unit remained in `WaitReleased` for
30 seconds. Several backend starts had reported `runner: control request failed`,
and the original runner process was still alive when the diagnostic ended.

A controlled run with an unwritable runner journal returned an unknown
outcome for both launch and close. After write access returned, the same
runner returned and acknowledged the original attempt's `not_created`
receipt. This late proof belongs to the live attempt and remains available
without opening a new authority epoch.

The process driver can return an unconfirmed resource after its close
deadline. `Driver.Reconcile` can settle a specific live attempt after local
cleanup. The v0.5.0 Host close path had no continuation to advance those original
attempts when the runner returned. Startup `Recover` addresses earlier
authority epochs.

The process driver now continues reconciliation on the original runner and
resource handle after the observer's deadline. A product regression restores the
same runner socket while the attempt is still approved. It verifies retirement
of the original instance and Use, preservation of the diagnostic, and the single
SQLite attempt bearing the runner's proof. [Frame process settlement](https://github.com/Tangerg/frame/commit/b6183b0)

## Frame validation before content publication (Frame v0.5.0)

A neutral-only archive passed Frame verification and its bytes became visible
at the release digest before Flame refused the missing product declaration
(reproduced 2026-11-30 through the Runtime Go binding). Frame now supplies the read-only verified capture to Flame's product
inspection before publishing the release. A refused declaration leaves no new
visible content. A valid holder of the same digest continues using it. Browser
activation reads the module profile admitted with the immutable release.
[Frame capture admission](https://github.com/Tangerg/frame/commit/5ed7910)

## Frame method projections and descriptor identity

Scope publishes the source of each schema definition. Frame generates method
projections using the host-supplied contract identity and publishes the complete
file set atomically. Flame's generator uses those two owners directly. Memory and
the independently defined Reviews plugin exercise the generated bindings.
[Scope definition source](https://github.com/Tangerg/scope/commit/44d4cde7d)
[Frame contract publication](https://github.com/Tangerg/frame/commit/0c84a74)

## Dougong contribution withdrawal and outstanding commands

The Web workbench formerly had to unregister a child scope's contributions
itself and wrap asynchronous commands to join them during shutdown. A rendered
reader could still hold a lease, and a command could carry a receipt and a retry
method on its original Promise.

The workbench disposes the publishing child and releases the selected leases
when Dougong reports a changed contribution snapshot. It passes external work
to `LifetimeContext.track` at admission, so callers retain the original command
handle. The Host log receiver reads the issuing plugin instance directly from
each record, with application details available separately. [Dougong upgrade guide](https://github.com/Tangerg/dougong/blob/v0.15.0/docs/en/reference/release-0.15.0.md)

## Scope retries inside model calls (Scope v0.64.0)

A model created with `NewMessages` sent three HTTP requests during one call
against a loopback endpoint that always returned HTTP 503 (reproduced 2026-11-26
with `anthropic-sdk-go/v2` v2.12.0). The native and compatible bindings share
the same Anthropic protocol client. It inherits the SDK's two retries and its
Messages configuration provides no retry setting. Flame records evidence around
one Scope model call, so those additional requests have no separate attempts in
the Run history. [Anthropic protocol client](https://github.com/Tangerg/scope/blob/da8f279591bdb46459dcae26b15ca0b76de083f1/models/protocol/anthropic/api.go)

Loopback probes on 2026-11-27 observed three HTTP requests per call on both
429 and 503 for DeepSeek Chat Completions, Perplexity Responses and OpenAI
embeddings. OpenAI Responses with `MaxRetries` set to zero sent one request.
The DeepSeek and Perplexity builders omit the protocol's retry limit, and the
OpenAI embedding binding has no field for it. [DeepSeek chat builder](https://github.com/Tangerg/scope/blob/da8f279591bdb46459dcae26b15ca0b76de083f1/models/deepseek/chat_protocol.go)
[Perplexity Responses builder](https://github.com/Tangerg/scope/blob/da8f279591bdb46459dcae26b15ca0b76de083f1/models/perplexity/responses.go)
[OpenAI embedding configuration](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/models/protocol/openai/embedding.go)

The affected Scope bindings now expose the retry budget; the Azure binding owns
its own endpoint dialect. The installed providers plugin regression exercises
429 and 503 with real protocol libraries over loopback, counts HTTP requests per
receipt, and checks replay. [Scope provider bindings](https://github.com/Tangerg/scope/commit/dfe4f02fd)

## Scope child cancellation at publication (Scope Agent v0.64.0)

Flame commits a child Run together with Scope's `Started` record. A Runtime
probe held that transaction's acknowledgement after SQLite committed it
(2026-11-26). `runs.list` returned the child as running and `runs.cancel` failed
because its live Delegate binding was still being installed. Scope applies the
same `Started` record locally after the append returns. The v0.64.0 cancellation
method required a handle for the child process. [Scope append](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/tree_runtime.go#L85-L104) [Process lookup](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/runtime.go#L274-L296) [Cancellation handle](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/handle.go#L146-L162)

The Scope root handle accepts a committed descendant's Process ID. The owning
scheduler orders the cancellation and persists its reason and correlation
identity through the cascade. A quiescent tree inspection uses the observed head
and authority epoch to pause waiting members in one transaction. Product
regressions delay the child-start acknowledgement and recover parallel human
inputs after abrupt restart. [Scope cancellation](https://github.com/Tangerg/scope/commit/a0e96a827)
[Scope quiescent inspection](https://github.com/Tangerg/scope/commit/67a2767e7)

## A2UI schema dependency (A2UI v0.16.1)

`npm audit` reported one high-severity Zod advisory through four packages on
2026-11-27. Flame uses Zod 4.6.7 for the GenUI document and Zod 3.25.76 for the
custom Dialog schema registered with A2UI. The published `@a2ui/react` and
`@a2ui/web_core` 0.16.1 packages require `^3.25.76`, and the advisory includes
that entire range.
[Zod advisory](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5)
[A2UI React dependencies](https://registry.npmjs.org/@a2ui%2freact/0.16.1)
[A2UI web core dependencies](https://registry.npmjs.org/@a2ui%2fweb_core/0.16.1)

Flame's interface document boundary applies limits of 512 KiB, 20,000 JSON
nodes and 48 levels before passing incoming documents to A2UI's message parser.
The advisory remains open for the dependency. A2UI can resolve it by moving its
parser and React peer range to a patched Zod release, then verifying the same
protocol messages against that parser before publishing.

On 2026-12-03 the published A2UI 0.17.0 React and web core manifests still
required Zod `^3.25.76`. The advisory identifies 4.6.6 as the first patched
release. Recheck the parser and React manifests when A2UI publishes support for
a patched major version. [A2UI React 0.17.0](https://registry.npmjs.org/@a2ui%2freact/0.17.0)
[A2UI web core 0.17.0](https://registry.npmjs.org/@a2ui%2fweb_core/0.17.0)
[Zod advisory](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5)
