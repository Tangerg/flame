# File watch

This optional backend owns one persistent trigger per installation, its revision,
accepted observations and immutable dispatch intent. The File watch workspace
view can follow the active Session, stop future observations and reopen retained
observations and their original Session. Runtime owns path admission, OS observation, bounded subscription delivery
and canonical Session/Run acceptance, execution and accounting.

Build `go build -o plugins/filewatch/bin/filewatch ./plugins/filewatch/backend`,
then install the package and enable its declared background contribution through
the ordinary plugin lifecycle. The public generated contract exports `get`,
`configure`, `status`, `events` and `event` under `flame.filewatch.v1`. Regenerate with
`make generate`.

`configure` replaces the inspected revision with one trigger; omitting `trigger`
disables observation. Use an available canonical workspace returned by
`workspaces.resolve`, 1–32 exact workspace-relative paths, a title and instructions.
Supply an exact Provider/Model selection or set `targetSessionId` to follow a
Session that owns the watched workspace with its current model selection.
Selecting that Session requires a human invocation. Reasoning effort belongs to
an explicit model selection.
Paths cannot escape the workspace through traversal or symlinks. Model construction
and availability checks remain in Runtime. Changing configuration, including an
identical rearm, advances its revision. Configuration acceptance is a desired rule;
`status` reports the actual observed revision, phase and errors.

The activation uses the existing public `runtime.subscribe` file-watch mechanism.
There is no new callback Tool, webhook listener, private fsnotify loop or event bus.
Files observe bounded content, then metadata above Runtime's byte limit;
directories observe immediate entry metadata, never recursive contents. Missing
targets remain observed through their nearest existing parent. OS notifications
may coalesce. Only notifications attributed to this watch can originate ordinary
observations. Git invalidation, subscription resync or a sequence gap instead
captures a `resync` observation requesting inspection of every configured path.
The cursor ignores repeated or late sequences in the same watch generation.
Each resync asks for a fresh inspection. The original instructions and a JSON
observation block become the captured Run input. By default it contains path
metadata only.

For a followed Session, explicitly enable `capturePartitions` to treat the exact
paths as required UTF-8 data partitions. Each observation retains the separately
read text and its SHA-256 (up to 2048 bytes per file) or its missing, truncated or
unavailable status. The Run input includes the evidence and the read/expected
denominator. Each partition reflects its own file inspection. Repeated file
notifications with identical, determinate evidence under the same configuration
keep one dispatch. Resync remains a separate observation.

An initialization or streaming failure stops that watch and remains visible until
an explicit configuration rearm. No blind reconnect hides a coverage gap. Disable,
replacement and shutdown cancel and join the subscription. Startup establishes a
new observation baseline; changes while no subscription existed are not replayed.
This is an active observation source, not a durable write audit or exactly-once
filesystem event service. Triggered agents can write watched paths and cause more
observations; select source paths and instructions with that feedback in mind.

The backend holds an exclusive `PLUGIN_DATA` lease and opens `filewatch.db` only.
Configuration commands and their standard SDK receipts commit atomically. Before
any Run call, a private transaction retains the original observation generation,
sequence, definition revision, instructions, paths, timestamp and automatic
installation invocation. A new Session opening captures its exact model and
Session/Run IDs. An existing Session opening captures the original Session ID
and uses the Run ID returned by Runtime on acceptance. Later configuration
changes never rewrite captured work. The private store is bound to one Runtime
idempotency namespace and refuses another store.

Dispatch always queries `runs.getAcceptance` with that exact original opening and
key before `runs.start`. The start carries that same captured namespace, allowing
Runtime to atomically refuse a replaced replay store. A lost response or private commit leaves the intent pending;
the activation reconciles it through the same public owner after restart. Accepted
or retired core acceptance settles the private intent, including after Run deletion.
Detaching the returned execution stream does not cancel the independently accepted
Run. The persisted admitted Run ID confirms the opening and supplies both status
views. Runtime owns the Run lifecycle and accounting. Use a fresh Filewatch data
directory for the current schema and retain any previous directory separately.

At most 32 pending intents and 256 total observations are retained. New observations
prune only the oldest confirmed historical rows. Pending rows are never removed.
`events` returns compact headers; `event` reads one full immutable capture so large
instruction/path archives do not exceed the callback's response frame budget.
Capacity exhaustion stops observation explicitly; pending reconciliation continues.
Runtime plugin-data notices make the watcher re-read its configuration, and Run
changes resume pending intents. Only a failed read or admission retries on a
backoff clock; a read failure reopens the current configuration once it reads again.
Accepted intents continue reconciliation even after the rule is disabled. An
unavailable model or refused Run opening stays pending with `dispatchError` rather
than changing its selection or inventing success. Uninstalling a package removes
its activation; preserve its private data to retain pending work.

## Contract publication

The plugin's `contractgen/` program owns its Portable definition. `make generate`
from the repository root refreshes `contracts/contract.generated.go` before the
package and client projections. Handwritten DTOs and schema hooks in
`internal/wire` remain independent of that generated descriptor. The backend and
exported author implementation bind the published contract with `plugincontract.BindMethod`;
an author's local `go generate` refreshes projections without redefining identity
from relocated Go types.
