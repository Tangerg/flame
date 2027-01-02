# Flame Runtime architecture

A Run can outlive its client, its active process and several network connections.
To explain what happened, start with the committed Run and the receipt for the
original command. A stream can end before either result reaches the caller.

## Product model

| Question | Owner |
| --- | --- |
| Where will the next Run work? | [Session](../internal/domain/session) holds the workspace and selections. A [Project](../../docs/decisions/project-ownership.md) groups Sessions independently of their paths. A Segment captures the applicable context when it opens. |
| Is this still the same execution? | [Run](../internal/domain/run) spans active Segments. A resumption opens a new Segment on the original Run. Each child has its own Run and a recorded spawning Item. |
| What did the user see? | [Transcript](../internal/domain/run/transcript) retains Items and result references. Deltas preview work in flight. A new watch starts with the newest page of committed history. |
| What will the model see? | A Run keeps the [instructions](../internal/adapter/run/execution/working_context.go) it started with. [Conversation](../internal/domain/run/conversation) supplies the messages. Compaction can shorten them without rewriting the transcript. |
| Who authorized a Tool? | [Tool identity and policy](../../docs/decisions/tool-identity-and-policy-ownership.md) bind the proposal, source and effective arguments to the applicable approval. A rejection alone says nothing about a user's decision. |
| Who advanced a Goal or Plan? | The author of a Goal decides each of its transitions. The selected provider writes the next Plan version. Runtime checks the Goal incarnation or Plan version and commits the decision with its author: an installation, contribution and contract, never a release. A report from a replaced Goal cannot update its successor. |

## Dependency direction

Trace an operation from [Delivery](../internal/delivery) into
[Application](../internal/application). Application orders reads, decisions,
transactions and effects. [Domain](../internal/domain) owns legal transitions and
has no I/O. Implementations of the ports consumed by Application live in
[adapters](../internal/adapter). [Infrastructure](../internal/infra) supplies
mechanisms such as Git and process control. [Bootstrap](../internal/bootstrap)
constructs and closes the graph.

A context directory groups related packages. Import the owner directly. Wire
objects belong at Delivery, storage records at persistence and vendor types at
the provider boundary. See the [repository rules](../../PROJECT_RULES.md) for
package shape and the [boundary check](../../tooling/check-boundaries.mjs) for
the enforced edges.

## Protocol and bindings

The [method registry](../internal/delivery/registry.go) describes the operation.
The Go binding and HTTP enter the [same endpoint](../internal/delivery/endpoint.go)
through `Invoke` and `InvokeWire`. After parameter admission, the endpoint checks
caller and method capabilities, binds command identity, dispatches the use case
and checks the result or stream against the method. HTTP owns transport details
such as local authentication and SSE framing.

The endpoint creates the instance ID. HTTP `/info` and `runtime.describe`
read the same build from that endpoint. It takes one
[command store](../internal/delivery/handler.go).
Its receipts, staged content, caller scope and action signing key belong to
the same leased database. A request must pass that database's directory
check before reading or writing. Plugin operations enter the admission gate
of the [Frame store](../internal/adapter/persistence/framework.go) that owns
their transaction.

For a new operation, define its request, response and failure semantics with
the binding, register it once, and regenerate the
[protocol and clients](../../DEVELOPMENT.md#verification-and-toolchains).
The [generated reference](../contract/API_REFERENCE.md) lists methods.
[Contract tests](../internal/arch) check the exported binding and generated files.

### How a Tool call ends

An unknown outcome stops the whole Run tree and holds its Session, so only
[execution](../internal/adapter/run/execution/tool.go) decides that a model's Tool
call has one.

- A call that did not start is refused, whatever kept it from starting: a stop,
  an unreadable hook file or an unavailable reviewer.
- A Tool that ran has ended with its result or its error. The model reads the
  error as a definite failure, including the part that was done before it.
- The outcome is unknown only if a Tool with effects returns an error that
  asserts `frame.ErrOutcomeUnknown`. An installed Tool asserts it after its
  receipt left the end open, and an external MCP server after a request that was
  sent and never answered.

`items.results` pages successful Tool calls by finish time and Item ID.
A Tool that returned no content has a result with an empty list of blocks.
Structured JSON, including null and strings, stays in `structured` or in
the referenced JSON document.
A fork copies the visible Item. Only the Session with the completed invocation
contributes a result, so a copy never counts as a second execution.
`items.resultOrigins` uses that same rule to locate successful calls by
invocation ID. A plugin can record the invocation in what it publishes before
the result commits. Runtime supplies the original Session, history, Item and
exact Tool identity without reading the result bodies into the client.

A Run that ends leaves some calls without a result.
[`UnansweredToolCall`](../internal/application/agent/runs/unanswered_tool_call.go)
says how they ended, for the transcript and for the model.

The Item of the call is the only record of an unknown outcome. The Session reads
from its Items what holds it, and [the user's acknowledgement](../internal/application/agent/sessions/acknowledgement.go)
is written on the same Item, so a fork, an archive and a restart carry both.
A lost model reply fails its Run. The call stays unknown in the record of model
calls, which holds no Session.

### When a reply is lost

1. Find the original namespace, method, key and admitted input. A different
   request under a retained key is a conflict. A new key can authorize new work.
2. Follow the method's replay owner. [Operation](../internal/application/operation)
   coordinates general replay. [Run acceptance](../internal/application/agent/runs/command_acceptance.go)
   records the opening independently of subsequent progress. `commands.get`
   can recover the original IDs even after the Run has finished.
3. An [installed backend](../../docs/decisions/installed-backends-on-frame.md)
   owns the end of a command it was sent. Runtime reads the receipt from the
   release that serves the installation now and never sends the command again. A
   disabled installation answers once it is enabled. The command of a removed one
   ends as unknown.

For a steer, the endpoint holds the command key until Scope decides
whether to admit the signal. The tree append records the original input
and command receipt together. A caller that disconnects after handoff
cannot release the key early. A retry waits for that decision or sees
the command in progress. The receipt keeps the request ID of the original delivery.

For work spanning a database commit and an external call,
the owner commits the reservation and the recovery intent together.
[Dispatch](../internal/delivery/external_dispatch.go) then transfers work to
the Runtime lifetime. Request cancellation stops waiting. The settlement
owner says who can still end the command. A `plan` holds everything its
writer needs, so the next Runtime carries it out if the first one could not.
A `workflow` command keeps its own journal and continues from there: a
worktree fork, file rollback, skill change or MCP mutation. Only the Runtime
that accepted a `process` command can report it. If that Runtime is gone,
startup records the outcome as unknown.

[Session observation](../internal/delivery/session_watch.go) registers
before the initial read. Notifications coalesce while the reader is busy.
The watch keeps the latest Item ordinal and the revisions of Items that can
still change. Storage selects new and revised Items before loading their
bodies. A final revision retires the Item from that set. Runtime compares
digests for the other records. A change carries the complete Session info
and requests plus every new or revised record. Earlier pages extend the same
view. A history rewrite or deletion ends the watch with a reset.

See [caller recovery](../README.md#run-commands-and-strict-request-identity)
for the public contract.

## Execution and recovery

[Run coordination](../internal/application/agent/runs) commits observable
execution facts and owns admission, interruption, cancellation and recovery.
The [execution adapter](../internal/adapter/run/execution) binds those facts to
Scope's Program, Effect log and checkpoints. A Scope Effect identifies work in
a tree. Every request that leaves for a model has [one record](../internal/domain/modelcall)
under the ID of the operation that makes it, and all [usage](../internal/domain/modelcall/usage.go)
is added up from these records. The journal orders calls at admission.
A Run's context size follows the last interaction in that order that reported
usage. The wall clock dates the ledger and the trajectory. A monotonic clock
measures time to first output and time to settlement.

The end of a Run also ends its calls that are still open, so what a finished
Run used never changes. Replacing or deleting a
history removes what its calls sent and received at once. A late title or
utility result still settles its original charge, with no authority to
repopulate the retired history.

Every Run belongs to one tree. The root names itself. A child also names
its immediate parent and the Item in that parent that started it.
[Storage](../internal/adapter/persistence/run_queries.go) indexes the root
for whole-tree reads and the parent for branch reads. A branch can exclude
its ancestors even when its Item page carries the complete tree of Runs.
Only the root counts calls from the whole tree against its shared budget.

The Segment measures active time from activation through a pause or an
ending. Its reducer dates Items and Tool attempts from the same monotonic
interval. After a clock correction the next transition follows the committed
times in its own tree, including the start of any Tool being recovered.
A restart begins measuring active work again only when execution resumes.

Only the root can receive user input. Its [opening](../internal/application/agent/runs/opening_commit.go)
commits the user's Item and the composed model message with the Run.
A Goal may supply a message just for the model. A resume commits the user's
Item with the answers and adds its message to the conversation at dispatch.
Canceling a waiting child admits no user input.

The [conversation](../internal/domain/run/conversation/context.go) reserves
context tags for Runtime. Opening, steering and resume quote literal tags
only in the model message. The Item, prompt hooks and context contributors
keep the original text. The same quoting keeps a contribution inside its
own block. Context estimates use the resulting frames to identify sources.

A [Run admission](../internal/domain/run/admission.go) supplies the same
opened Run to its executor route and the store. The Goal revision guards
that write only. At resume, the [active tree](../internal/application/agent/runs/active_tree.go)
determines which Runs are still waiting and in what order. Execution and
routing share those bindings. The executor checks each process and its
parent against Scope's checkpoint. A [tree resume](../internal/domain/run/resume.go)
opens the waiting members together in that order. Its replacements
supply the routes, the accepted segment identities and the database
update. The store checks workspace availability once for that Session
and compares every parked Run inside the transaction. After a restart,
the committed segments supply the routes directly.

An accepted answer or child cancellation can only resume the checkpoint
it claimed. Replacing that checkpoint retires the recovery record in
the same transaction. A crash after Tool dispatch therefore goes straight
to the Tool receipt. The original command keeps its own reply.

Recovery claims a running root's Session and working tree before checking
Tool receipts or declaring the Run lost. Both decisions use the same tree,
open Items and attempts. If the original source is temporarily unavailable,
recovery keeps the claim until it can decide. Another pass cannot end the
Run while its receipt is still in doubt.

The Segment pump routes each delta to an admitted, active member. Deltas
alone append to the live streams. Only assistant text and Tool output can
reach preview readers. Each execution fact stages at most one durable write.
It can read the streams without copying them. If that write fails, the original
streams and Item identities remain available to close the Run.

Once the executor hands a write to its Segment observer, only the observer
can settle it. The executor waits for the receipt while the observer is
attached, even when the caller stops. A committed start still needs an end.
Before authorizing dispatch the Segment checks the Run's stop registration,
which can precede delivery to Scope. A pending stop holds the call until
Scope withdraws it. Returning a refusal first could end the Run as failed.
The call closes without invoking the model, running the Tool or creating a child.

When a write carries a Run, its state selects the operation. A running Run
advances progress with its receipt, a waiting Run belongs to the tree barrier,
and a finished Run closes its segment. Catalog and view invalidations follow
the commit. A Goal driver waits on the original execution owner through
admission release, so a later resumption cannot change its observed boundary.
Validate the entire write before retrying a terminal transaction. A newer
execution writer or a different predecessor permanently rejects the batch.
Return that conflict to Scope so it can stop the displaced writer.
If shutdown interrupts an in-flight terminal write or its retry, the Segment
uses its bounded cleanup window to finish the same write. If the window
expires, leave the tree to ownership recovery. A second ending would turn
an unconfirmed result into a cancellation or an executor failure.

A stop is [accepted](../internal/application/agent/runs/cancellation.go) like
any other Run command: who asked to stop which Run, and why. One cancellation
per Run is in progress. It ends the Run through whoever holds it, the live
Segment or the waiting tree, and carries on when the Run moves between them.
Recovery starts the accepted ones whose Run is still open. The reply is read
from the Run, so the stop keeps no result of its own.

The [admission gate](../internal/application/ownership/admission.go) keeps
one claim on a Session through opening, execution and settlement. A root
completion or pause can become visible while the Segment still holds its
workspace. Foreground commands arriving during settlement wait for that
claim to be released or their context to end. A competing active Run still
reports a conflict. When another owner prevents the recovery of an
accepted answer or child cancellation, the gate schedules a new pass
on release of that Session or overlapping working tree.
Clients observe committed state through `sessions.watch`.
The public boundary exposes the Session history and Run. Segment identities
stay within the execution lifecycle.

A Run's final update is its finish time. Its ending settles outstanding
inputs. Every timestamp in the supported range is valid, including the Unix
epoch. Restoring history imports the outcome without replaying that transition.

A completed root Run enters the [maintenance queue](../internal/adapter/integration/pluginservices/run_maintenance.go)
in the same commit. Runtime notifies enabled plugins in commit order while
Sessions continue. A restart resumes at the first outstanding entry. Neither
the start order of concurrent Runs nor a clock correction can reorder it.

An execution tree's durable head identifies the exact committed batch. Two
writers can propose different records at the same position in one epoch. A
[committed position](../internal/adapter/run/execution/execution_tree.go)
keeps the recovery segment and its inspection under one head, and every reader
starts from the head in the store. An append may compute the next position
privately, but only the commit makes it visible. Recovery checks that same
head before it continues from what it inspected.

A commit reads what it settles from its own batch, because every settled Effect
was pending at the position before it. Its cost does not grow with the history.
The complete log is read only to restore a tree and to
[answer a Delegate](../internal/adapter/run/execution/settled_calls.go) whose
child has ended.

Approval requests arrive before dispatch. Tools already in progress at the
barrier retain their Item identities for resumption, including tools that
asked a question. The live prompt and the restored prompt both come from
the same open request and Item.

- **Before dispatch** prepare the complete imminent request, including applicable
  instructions, Tool definitions and output allowance. The selected model's
  [input budget](../internal/domain/modelref/token_limits.go) distinguishes
  when to try shortening history from what the model can accept. A protected
  first message can use the available window. The window still bounds the
  final input after plugin transforms even without an output reservation.
  [Compaction](../internal/adapter/run/compaction) checks the durable prefix
  before proposing a summary. Dispatch commits one compaction Item with
  the number of original messages covered and any mandatory replay.
  The public Item shows the summary. A recent exchange can precede that
  Item and still fall outside the summary. Archives retain the message
  count and replay for restoration. The
  [model view](../internal/adapter/persistence/conversation_store.go) uses
  the latest retained root summary and the messages after its prefix.
  Original messages and terminal Run positions remain intact. A fork or
  rollback keeps the summaries of exactly the Runs it retains. A child
  shortens its own context. A summary uses the utility model's
  own input budget. When its admission check rejects an oversized portion,
  split that portion before generation. Combine the summaries in order.
  A failed or truncated generation leaves the conversation intact. Capture
  the provider, model, options and source that will execute each operation.
- **On request** the same compactor writes the summary between two messages.
  [Compact](../internal/application/agent/runs/compaction.go) opens a root Run
  whose only work is that summary, under the admission of a start. The same
  conversation view establishes eligibility, the transcript and the covered
  prefix. Only the committed Run may send the transcript to the utility model.
  The Item and the end of the Run are one commit, so a stop or a failure
  leaves the conversation as it was.
  The [shares of a request](../internal/adapter/run/execution/session_context.go)
  are read from the last recorded request and the current model view. They inform
  people and never decide when to compact.
- **While waiting** retain the tree, its build identity, members, input requests,
  Items and approvals. One pause at the root holds the whole tree, and ending it
  releases every member. A continuation retains the surviving Runs' original
  lineage in tree postorder. Its last member owns the checkpoint.
  The [handoff](../internal/adapter/run/execution/handoff.go) records progress
  by Scope process ID. The checkpoint and pending interrupt set record the
  same Scope wait IDs. Each names a process and its wait key. The nearest
  member on that process path owns the request. Clients answer a request ID
  derived from the Item. On recovery the original wait ID lets Scope check
  the receipt even if it has already accepted the answer.
  [Staging a continuation](../internal/adapter/run/execution/preflight.go)
  checks the answers against one committed tree under Run admission. A parked
  writer must match the whole checkpoint and can reuse its view at the stored
  head. Recovery binds the writer from the same log it inspected. Only after
  the Segment commits may the writer deliver the prepared answers.
  Startup attaches the observer before committing. A failed opening detaches
  it before returning the Session. After commit the event pump owns it.
  A [pending set](../internal/application/agent/runs/pending.go) binds
  each request to its Run at construction. Answering and canceling a
  subtree both consume the exact stored version. Remaining requests form
  a new set with its own version.
  Subtree cancellation closes the calls made inside that path.
  The surviving parent still receives its own delegate result.
  The [build identity](../internal/bootstrap/build_identity.go)
  depends on executable bytes. Keep the original distribution until waiting
  work settles.
- **After a crash** inspect the retained tree and durable evidence before
  dispatch. [Cold recovery](../internal/adapter/run/execution/cold_recovery.go)
  checks the original sources and proposals. [Tool receipt recovery](../internal/adapter/run/execution/tool_receipts.go)
  can settle an existing Effect without repeating the business action. A model
  call that the stopped process left open ends as unknown. A call that was
  answered keeps its answer and its usage, also when its Run is lost.

The execution adapter identifies a Tool call by its Scope process, model call
sequence and position in that response. A provider may reuse an ID. Recovery
checks the original proposal and Effect against the captured call. The
reducer holds only open calls. The commit admits one attempt per call and
Segment, including proposals answered without dispatch.

A completed Tool attempt owns one exact model result and its publication
digest. The invocation and its Item settle together. Only one attempt per
logical call can publish, even across resumed Segments. Each message records
its call count at insertion. The conversation store reads the response
and its exact results together once the round is complete. Only the root's
end can close a partial round, supplying a reason for each missing result.
A summary can omit that message without losing the receipt.

### Session history ownership

A Session owns its Runs, conversation, execution state, Plan, Goal and
Session-scoped approval rules. Each transcript Item references its Run and
Session together. The database rejects a mismatched pair and retires the
Item, its offloaded body and the Run's other dependent records when the Run
is deleted. A rollback removes the selected Runs. Deleting the Session
cascades through the whole history in the acknowledgement transaction.

A preview identifies the last root to retain. Within a consistent read,
the last admission in that tree bounds the selected Runs, Items, inputs
and Plan revisions. The root's message watermark bounds the original
conversation. A fork reads just this prefix and assigns new identities in
parent-first order. A rollback uses the same boundary to name the suffix
to retire. Both check that the reviewed history is still current.

Replacing a Session keeps its identity and compares the previous Plan
revision. Runtime clears the superseded history before installing the new
one. Command receipts and feedback have independent retention rules.
Filesystem cleanup follows the committed resource retirement.

## Composition and lifecycle

One serving Runtime holds the physical data-directory lease. [Assembly](../internal/bootstrap/assemble.go)
constructs execution and application services before recovery. Failed construction
unwinds acquired resources. [Startup](../internal/bootstrap/delivery.go) recovers
worktree forks, Session resource retirement, Skill moves and workspace mutations,
then reconciles interrupted model endpoints. Recovery that queries live backends
requires published host services. Startup and the worker use the same
recovery pass. Each pass looks up the accepted transition under admission,
then checks remaining Run trees and finally Goals. While an original
source or a claim is unavailable, the worker waits for a change notice.

The MCP directory reserves a connection before it publishes a change.
The pool starts the network handshake after publication. It owns the attempt
through replacement or shutdown and announces connection status changes.
An authorization outcome goes to the connector that accepted the sign-in.
A named lookup reads the server and its pending sign-in from the same
connector. Recovery reads one directory and admits each server against
its own launch grant. A missing grant blocks only that connection.
A waiting Run can resume once its original server and catalog are
verified, even if the full directory could not be restored.

A filesystem or Git effect can survive a failed database commit. Keep its
original intent until the receipt settles, and make repeating it finish what
an earlier attempt left behind. A file rollback holds its Session and working
tree until that commit, including while the receipt awaits replay. Startup
reacquires both before serving commands. A Git process can outlive the one that started
it. It holds a lease of its directory, which the next attempt joins first.
Accepted work therefore always ends: with its receipt, or with a refusal that
left the files as they were. [Task worktree](../../plugins/task-worktrees/README.md)
commands use the captured checkout and branch. A later branch tip invalidates
a stale handoff preview.

[Instance](../internal/bootstrap/lifetime.go) owns shutdown. Stop admission,
drain active work and close dependencies before releasing the lease. An attached
client can close its own connection independently. See the
[server guide](../README.md) for startup, data roots and embedding.

## Verification

Exercise the public operation on a fresh distribution. For a durability change,
interrupt it at the affected write, reopen the same data root and verify the
original receipt, resulting state and number of effects. The
[bootstrap tests](../internal/bootstrap) control process exits and storage
failures. The [HTTP tests](../../apps/web/tests/integration/runtime-http)
exercise the TypeScript client against real processes.
