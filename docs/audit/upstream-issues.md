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

## Oolong terminal completion and PTY resize (UI v0.30.0)

Oolong UI v0.30.1 resolves both defects. [Fix commit](https://github.com/Tangerg/oolong/commit/82655f8490f389abfc660f3054de3718e736e2ff)

- **Modal input after a completed write.** A real Flame PTY review stalled after sending approval navigation or a text answer. A standalone program reproduced a completed modal write followed by a key delivered before the program handled the writer's change notification. The frame contained the prompt and the writer had advanced, but the scene still discarded the key using its earlier completion projection. Refresh the scene's projection from the writer before routing input to a modal whose frame is pending. The same probe verifies that input sent before the writer completes still stays out of the new modal. [Input dispatch](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/core/program/run.go) [Modal input](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/core/scene/event.go)
- **Screen decoding across resize.** A separate Flame PTY review stalled with a malformed UTF-8 error after resizing. The assertion harness starts decoding at the current byte count when requesting a new size. A standalone probe splits a valid renderer frame inside a border character at that point. The complete byte stream is valid UTF-8, yet the decoder keeps failing after a full redraw. Preserve parser continuity across the resize and make the completed replacement frame the evidence for assertions at the new geometry. [Transcript geometry](https://github.com/Tangerg/oolong/blob/948bc888e5229c9b4e88b4feb784312e9c60cb9e/ui/uitest/ptytest/transcript.go)

## Frame browser control over HTTP/1.1 (Frame v0.5.0)

Browsers open at most six HTTP/1.1 connections per origin, and the Realm's control requests share that pool with every other Runtime request.

- **Idle polling.** `ControlPump` only short-polls: each `POST /v2/frame` returns at once, so an idle Realm polls at its host-chosen interval for as long as it lives (100 ms in Flame, about ten requests per second with no work). The smallest framework change is a poll that waits, up to a bounded duration, for pending plans or fences.
- **Acquisition depends on the caller's own poll.** `Bridge.AcquirePlan` returns only after the browser pump has prepared the plan, so every pending acquisition holds a connection while it waits for another request from the same page. Under the connection limit, concurrent acquisitions starved the pump and stalled for about 80 s until the client's health timeout tore the connection down (reproduced 2026-11-24). Flame admits one acquisition per Realm at a time (`apps/web/src/features/plugins/adapters/componentModules.ts`). The smallest framework change is to deliver the grant through the control channel, or to state the one-at-a-time requirement in the browser contract.

## Frame browser Realms that end without a controlled close (Frame v0.5.0 and v0.7.0)

A browser Realm's executions and Uses are released only by the original page's `CloseProof`, which needs the execution, scope and instance identities that live in that page's Frame `Runtime`. A page that reloads, closes or crashes never sends them, and no successor document can construct them. `ResumeRealm` grants cleanup authority only to a page that still holds those objects.

- **Recovery barrier.** `sqlite` raises the admission barrier at open while any attempt or Use is unsettled, and the Frame document example keeps it closed until every Realm proves its exits. Flame previously copied that policy, so one ordinary reload followed by any Runtime restart withheld every plugin and stalled Run recovery permanently (reproduced 2026-11-24). Flame now clears the barrier after Process recovery and its own binding settlement, because a Realm from an earlier authority epoch is fenced to cleanup and cannot admit work (`runtime/internal/bootstrap/framework.go`).
- **Retained protection.** The abandoned attempts and Uses stay unsettled in the store, so `ExecutionDependencies` keeps their release content retained indefinitely.
- **Shutdown wait.** The Bridge still holds the abandoned Realm's executions. The foreground Runtime waits for their exit proofs until another interrupt forces the process to exit.

Reproduced on 2026-12-01 with Frame v0.7.0, the installed Runtime and Chrome.
After a page with an active component reloaded, interrupting the Runtime left
the shutdown sequence waiting in the framework owner's `WaitReleased`. After
restart, the previous epoch's `browser-js` attempt still had state `approved`
and no exit proof.

The smallest framework change is an explicit Realm-loss settlement: an authenticated, idempotent request through which the trusted host or a successor document holding the Realm's resume credential attests that the Realm's JavaScript heap no longer exists, after which the Bridge releases that Realm's executions and Uses with a distinct abandonment exit kind.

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
cleanup. The Host close path has no continuation that advances these original
attempts when the runner becomes reachable again, and startup `Recover` is for
earlier authority epochs.

Have the driver retain ownership of the original close and continue acquiring
its exact exit proof after an observer's deadline. Publish that proof through
the original resource handle so dependent retirements can finish. When the
runner conclusively refuses a launch before creating a child, return a terminal
proof for that attempt in the same authority. `ProveAbsent` depends on a later
creation fence and belongs to recovery of earlier epochs.

## Frame validation before content publication (Frame v0.5.0)

A neutral-only archive passed Frame verification and its bytes became visible
at the release digest before Flame refused the missing product declaration
(reproduced 2026-11-30 through the Runtime Go binding). The trust callback sees
detached manifest metadata. Flame evaluates the exact product files through the
returned lease and offers refused content for retirement after closing it.

Expose a read-only handle to the verified staging tree, with publication and
disposal on that same handle. Flame can validate its declaration and prepare
the installation from the captured bytes before asking Frame to publish.

## Frame method projections and descriptor identity (Frame v0.5.0)

`contractgen.Generate` emits portable identity constants together with the
Go and TypeScript method projections. Flame uses a portable projection with
readable schema names and supplies the admitted Flame descriptor identity to
its generated bindings. The adapter currently rewrites declarations in the
generated source before publishing.

Expose method projections independently from identity declarations. Flame
could then compose those projections with its canonical capability metadata
and submit the complete output set to one publisher.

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

Expose the transport attempt policy through the vendor chat and embedding
configurations. Flame can then select one request per recorded attempt while
each Scope binding continues to own its vendor request dialect.

## Scope child cancellation at publication (Scope Agent v0.64.0)

Flame commits a child Run together with Scope's `Started` record. A Runtime
probe held that transaction's acknowledgement after SQLite committed it
(2026-11-26). `runs.list` returned the child as running and `runs.cancel` failed
because its live Delegate binding was still being installed. Scope applies the
same `Started` record locally after the append returns. Its public cancellation
method currently requires a handle for the child process. [Scope append](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/tree_runtime.go#L85-L104) [Process lookup](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/runtime.go#L274-L296) [Cancellation handle](https://github.com/Tangerg/scope/blob/379b392eca5226a01761810c1ff28c3c2ab26d68/agent/run/handle.go#L146-L162)

Let the live root handle submit a descendant cancellation by Process ID. Scope's
tree queue can order the control after the in-progress append and resolve the
target there. Flame can address the child using its durable start binding and
use the Scope response as the control acknowledgement.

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
