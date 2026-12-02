# Flame CLI

Flame CLI provides scriptable commands and an interactive terminal client over the public Flame Runtime bindings.

```sh
# From the repository root
make setup
make build-cli
./out/cli/darwin-arm64/flame
./out/cli/darwin-arm64/flame run "explain the failing test"
./out/cli/darwin-arm64/flame sessions ls
```

The CLI distribution contains the client executable. Start the independently packaged Runtime with `make dev-runtime` or install its macOS user service before connecting.

Running without a subcommand opens the Oolong interface. The command acquires
terminal input and output before opening its Runtime binding. Use `flame run`
for redirected input or output. Runtime owns durable product state and
execution. CLI owns process behavior, terminal interaction, rendering, and
local authoring state.

## Agent Client Protocol

Configure an ACP v1 editor to launch the installed `flame` executable with
`["acp"]` as its arguments. The editor exchanges ACP messages over stdin and
stdout. Diagnostics go to stderr.

The command uses the same Runtime and model settings as other CLI commands. It attaches to the configured Runtime. Closing the editor releases the connection.

Flame uses the session's ACP `cwd` as a workspace path on the Runtime host.
Editors can create and list sessions, load their saved transcript, or resume a
session without replay. Runtime saves each text block and resource link in prompt
order. A link's name and URI become the label and captured value of a reference.
Session history displays both. Accessing the resource uses ordinary tool permissions. The editor receives assistant output, tool calls, plans and
one-time tool approval requests. Use Flame to answer a parked interactive
question.
Parts of the same assistant message preserve their original text when streaming,
completing and reopening a Session. The CLI adds citation and reference details
after that message's prose.

Opening or reconnecting to a Session reads its recent transcript and current
Run state. Use `flame sessions show <session-id>` to read the complete saved
transcript, including older pages. ACP `session/load` also replays those pages.
The terminal's `/timeline` loads the Run catalog when opened. Selecting a
finished Run opens its complete saved output in the reader. Selecting an
active Run jumps to its live transcript when visible.

A history rollback confirmation counts the later root Runs. Removing a root also
removes its descendants. The receipt reports the total number of Runs removed.

`/feedback` and `/copy-last` search the saved Session history newest first,
including replies outside the terminal window. Feedback attaches to the latest
finished assistant reply. Copy uses the latest saved assistant reply with text.

When the editor cancels a turn, Flame requests cancellation of that Run. A
provider call with an unconfirmed result can leave a durable `lost` outcome.

Supply an empty `mcpServers` array on session setup. Flame's installed MCP
connector configures available servers and controls their launch grants.

The wire implementation uses [`github.com/Tangerg/acp`](https://github.com/Tangerg/acp).

## Terminal interaction

Workbench prompt history is shared across Sessions. Consecutive identical
prompts occupy one recall entry. Recall keeps up to 1,000 prompts within a
16 MiB storage budget and evicts the oldest entries first. Switching Sessions
ends history navigation and loads the destination Session's draft.
Drafts preserve the exact text across restarts, including indentation and blank
lines. Sending requires nonblank text or an attachment. Clearing a draft moves
it to history in the same transaction, even when it exceeds the send limit.
If the draft alone exceeds the history budget, it stays in the editor.
Stashing a draft moves its visible content directly to a saved stash.
A terminal `/steer ` command preserves the instruction after the first separating
space, including indentation and trailing whitespace. The composer keeps the
source draft until the Workbench has staged the command and its attachments.
A pending start or steer keeps the prompt text and attachment metadata in the
Session record. A separate digest-checked record holds the captured attachment
blocks. Retry builds the original input from those two records.
Before switching formats in a development Workbench, finish any pending steer
or already staged start with attachments using its original CLI, or use a fresh
Workbench directory.
Steer recovery queries the original acceptance in the same Runtime store. A
recorded acceptance settles the Workbench entry even after its replay deadline.
The transcript confirms when the instruction enters the model context.
When a steer is refused, the Workbench restores its attachments to the current
draft and retires the original command in one commit.

MCP forms preserve command and directory bytes. Arguments are JSON arrays of
strings, and environment and header replacements are JSON objects with string
values. Empty strings and whitespace remain explicit process material. Runtime
owns final admission.

Busy operation admission keeps the original form and step. An admitted form is
read-only until settlement. A definite refusal restores editing; an uncertain
acknowledgement retains the original request, target, command identity and replay
deadline. Enter retries that exact request while replay remains available. An
unreplayable unknown outcome stays blocked. Success or explicit cancellation
clears the form's secret fields; closing a pending form does not undo an accepted
Runtime operation.

The installed Providers, MCP, Hooks and Skills packages supply `/providers`,
`/mcp`, `/hooks` and `/skill-library`. Each view reads the same Runtime
projection over the selected Runtime connection. Open the view again after
using a standalone configuration command to inspect the result.

When `/mcp-auth <server>` loses an acknowledgement, repeat the same command in
the same terminal to recover the original authorization attempt.

When a Session fork loses its acknowledgement, repeat the original `/fork` or
`flame sessions fork` request. The Workbench retains the original command
identity across process restarts and either entry point can recover its receipt.

Workspace `/diff --raw` displays the original patch, including file headers and
line-termination markers. `/diff --rows` renders Runtime's per-file rows with
old/new line numbers, rename paths, binary changes and truncation feedback.
The client does not parse raw patches into a second diff model.

The terminal captures the latest root Run and workspace in the rollback
confirmation. The Workbench retains the exact keyed command across a lost
reply. The original Runtime receipt supplies the dropped input for draft
recovery, including when the Session already contains later work. The Workbench
adds the recovered opening before distinct draft text and consumes the receipt
in the same local transaction. A recovered draft can be edited or stashed
even when its text or attachment count exceeds the limit for sending a message.

## Configuration

CLI preferences and Runtime configuration have separate owners.

- `.flame.yaml` in the selected local directory (`.` or `-C`) is the workspace-local CLI preferences file.
- The OS user configuration directory provides the default CLI preferences file.
- `--config` selects an explicit CLI YAML file.
- `FLAME_CLI_*` variables and flags override file values.
- `$FLAME_HOME/runtime/config.yaml` is Runtime-owned configuration.
- `FLAME_RUNTIME_CONFIG_DIR` selects the sole Runtime configuration directory.

`FLAME_HOME` is an absolute product root, resolved through `localruntime` with the
same rules as Runtime and Desktop. An empty value selects `~/.flame`. Explicit
paths retain significant whitespace; they are never trimmed into another deployment.

The process working directory is never an implicit Runtime configuration source. Source checkouts that use `runtime/config/config.yaml` select it explicitly with `FLAME_RUNTIME_CONFIG_DIR`.

Run subscriptions reconnect with bounded backoff until canceled.

The terminal preserves quoted arguments when opening an initial draft.
`flame run` reads nonterminal stdin through EOF before opening Runtime.
It joins positional arguments with one space and appends nonempty stdin after
two newlines when both sources are present. Each source keeps its indentation
and trailing line breaks. On Linux and macOS,
canceling that read interrupts its descriptor poll without closing the borrowed
input. Embedded callers may provide finite memory or regular-file readers; a
blocking reader must implement `ReadContext(context.Context, []byte) (int, error)`
and interrupt its own reads. Other platforms require that context-aware input
contract for raw pipes; an unsupported descriptor backend is refused before reading.

## Connect to a shared Runtime

CLI attaches to the local service at `http://127.0.0.1:17171` by default. Closing a terminal view detaches from its accepted Run. An explicit interrupt of a one-shot invocation requests cancellation and retains the Runtime’s resulting outcome. The process returns 130 for SIGINT and 143 for SIGTERM. A second interrupt forces immediate exit.

Set `--runtime-url`, `FLAME_CLI_RUNTIME_ENDPOINT`, or `runtime.endpoint` in user-level
or explicitly selected `--config` YAML to attach to an already running Runtime
through its HTTP/SSE binding. The value is the base URL, such as
`http://127.0.0.1:17171`; the client appends `/v2/rpc`.
`FLAME_RUNTIME_TOKEN` supplies the bearer credential separately from printable
preferences. The default local endpoint can also read the private token published in the Runtime data directory. Endpoint failure or protocol incompatibility remains an error; it
never starts a replacement Runtime or falls back to local storage.

A configured bearer requires HTTPS outside loopback. A remote Runtime listening on
HTTP can sit behind a TLS reverse proxy; configure its HTTPS base URL in CLI.

An automatically discovered workspace `.flame.yaml` cannot declare `runtime.endpoint`.
Such a file is rejected before Runtime discovery, including dynamic completion;
it cannot select the destination of a process-owned bearer. Remove that setting
from workspace preferences and choose the endpoint through one of the explicit or
user-level sources above. Passing `--config` explicitly authorizes the chosen file.
The automatic selector loads one file, not a merged user/workspace pair. When
workspace preferences are present, choose the endpoint with the environment or
flag, or select a trusted file explicitly with `--config`.

```sh
flame --runtime-url http://127.0.0.1:17171 sessions ls
flame --runtime-url http://127.0.0.1:17171 --session ses_example
flame --runtime-url https://agent.example/flame -C ./local-context \
  run --workspace /srv/project --file notes.md "review these notes"
```

For remote connections, `--workspace` names a path on the Runtime host. Omitting it
uses the Runtime's default workspace when creating a Session. `-C` remains the
client's local directory for CLI configuration and attached files. An existing
Session keeps its Runtime workspace; attaching a file never reads that workspace
through the client's filesystem. The terminal uses this same local directory for
attachments, prompt editing, imports, and exports throughout Session switches.
Remote workspace references retain their exact spelling and are interpreted and
validated by the executing Runtime, including when it uses another operating system.
The terminal sends the directory supplied to `/workspace` and `/relocate`
with the Session command. Runtime resolves it when committing the change.

Without `--session`, `flame run` commits the Session, first Run and acceptance
receipt together. A refusal during Run preparation leaves the Session catalog
unchanged.

Use `flame run --max-model-calls 8 "review the current changes"` to cap the
model calls attributed to the Run and its delegates. A parked Run retains its
original limit when resumed. Runtime reports an exhausted limit in the outcome.

Session export reports the selected file path even if durability confirmation or
staging cleanup fails after publication. An unconfirmed notice means the file is
visible but its crash durability was not established; it is not an instruction
to export another copy. Export never overwrites different existing content.

Closing a terminal attached to a shared Runtime detaches its observations and saves
its authoring state. It leaves accepted Runs running. `Ctrl-C` remains an explicit
Run cancellation; one-shot `flame run` also cancels its own Run when interrupted.
Neither action shuts down the shared Runtime. When a terminal input has an unknown outcome, `/retry-input <original-key>` explicitly submits the saved input. Reopening the session only checks its receipt. Use `/rollback retry` for a saved rollback whose reply was lost. Drafts, outboxes, deletion journals,
and history belong to a Runtime store. Remote partitions are grouped by canonical
endpoint beneath `$FLAME_HOME/cli/targets/`. Embedded partitions live beneath
`$FLAME_HOME/cli/stores/`. Each uses the Runtime's durable idempotency namespace
to select a private SQLite `authoring.db`. One writable Workbench holds the
partition lease from loading through Close. Draft transfers, stashing,
prompt settlement and session retirement publish their local changes in single
transactions. Pending Runtime commands retain their original keys across reconnects.
When a Start or Resume loses its opening observation, the CLI settles the outbox
from the original Runtime receipt and recovers the accepted Run's observation.
An interrupt review saves each decision with its original approval or question.
Retry submits those decisions to the original root Run, including decisions for delegated items.
Starting a Run observation retires any pending Session refresh. An approval
submitted during that refresh keeps its original request, and the CLI reads
the invalidated Session again when the observation settles.
Resetting or replacing the Runtime store at an endpoint opens a fresh Workbench.
Reconnecting to the original store restores its Workbench. Equivalent endpoint
spellings share a partition for the same store. Distinct reverse-proxy prefixes
have separate partitions. This development cutover leaves prior authoring
databases and JSON records in their original directories.

The terminal recovers pending Session commands when opening the Session they
belong to. An expired rollback stays in the Workbench and appears as an
unconfirmed outcome when that Session is opened.

`flame plugins get-command --request '<JSON>'` inspects the Core-owned original
request using its retained `namespace` and `key`. It returns the original
`route` and admitted `input`, including when that
producer has been uninstalled. It does not allocate a mutation identity or execute
the plugin. The original backend receipt remains the owner of the business
outcome. A different store namespace is refused; selection of a new provider cannot
replace the retained binding.

`flame plugins retire-command --request '<JSON>'` uses that same original
`namespace` and `key` to retire work only while Runtime can prove it was never
dispatched. Retirement preserves the identity and releases captured executable
dependencies. Dispatched unknown work cannot retire and remains receipt-only.
Runtime and CLI must use the same generated protocol contract. Incompatible host
storage requires a fresh data directory.

Dynamic value completion loads the effective configuration before opening Runtime
so it cannot silently query another target. Completion-script generation and help
remain independent of Runtime startup.

Terminal slash commands consume command text only after the command entrance accepts
the invocation. Unknown, unavailable and argument-cardinality failures preserve the
editor, attachments and cursor. Contributed commands accept after their cancellable
session operation starts; subsequent execution failure is reported through that
operation. Approval choices may lose a remembered scope, but keep their allow or deny
decision; unknown choices cannot create an answerable approval form.

Question editing uses Runtime's public `question.Contract`, including restored
drafts and accepted history. Submit an empty text field or a multiple-choice
field without selections to skip it; a single-choice field has an explicit
Skip option. An unconfirmed blank draft remains unfinished. Other accepts one
literal custom value, including commas; it is never split or silently trimmed.
Accepted skips render as skipped, and each accepted value has its own answer
row. Earlier drafts containing multiple custom values fail validation; retain
those records separately and reconcile any unresolved command with its Runtime
receipt before replacing it.

## Markdown, formulas, and diagrams

Assistant and reasoning messages render Markdown through Oolong, including fenced
code highlighting, tables, lists, quotes, and links. Display formulas use Oolong's
native terminal LaTeX layout: put `$$` on separate lines or use a `math` code fence.
Unsupported formulas keep their source and display the rendering diagnostic.

Mermaid code fences become inline diagrams after the message completes. Diagram
preparation runs asynchronously; incomplete streamed diagrams remain readable
source. Each message owns its images and pending work, which are released when
the message is discarded, its session is replaced, or the terminal closes.

Inline diagrams require a terminal supporting the Kitty graphics protocol and
pixel cell dimensions, plus the official Mermaid CLI (`mmdc`) and its Chromium
backend. Install the backend separately:

```sh
npm install -g @mermaid-js/mermaid-cli@11.17.0
```

Flame uses Oolong's bounded Mermaid renderer and does not download a browser at
startup. Missing terminal capabilities, a missing backend, or invalid diagram
syntax leave the source visible with a diagnostic. Scripted text and JSON output
retain the original content.

In the terminal, `/skills` lists available skills and local discovery diagnostics. `/skills <name>` reads the current resolver-selected document, including source path, revision, and instructions. Open skill readers refresh after Runtime skill-change events.

`/preview [--lines N] <path>` reads from line 1 through the same Runtime file-read
operation as `/read`. The default is 80 lines; an explicit count is honored within
the shared read byte budget. The reader reports the accepted window, whole-file
line count and any truncation. It does not impose a separate preview cap.
Reads retain complete source lines. If an explicit byte budget cannot hold a
line, the reader reports no complete lines; raise `--max-bytes` within Runtime's
existing cap to read it. Full reads also display Runtime's served coordinates.

Omitted search, read-byte and diff-row limits remain absent on the Runtime
request. Runtime owns their defaults and resource caps; CLI only forwards an
explicit positive choice. `/grep` therefore uses Runtime's current default
instead of the former client-owned 200-match default, and reports the actual
returned and observed match counts. The default search stops after a complete
file satisfies its retained-result budget. Partial counts are labeled "at least"
and retain unread and skipped file counts. `/grep --scan-all` asks Runtime to
continue through the catalog within its source budget; it does not hide skipped
binary, oversized, or unpageable files or promise complete coverage.

Provider selection is either an exact provider/model pair or absent. Absence means that Runtime applies the active Session selection; CLI never infers a provider from a model name.

The terminal model picker and catalog list models from configured providers. A failed provider discovery names the provider and leaves the other available models selectable.

## Architecture

[`ARCHITECTURE.md`](ARCHITECTURE.md) defines ownership, dependency direction, Runtime isolation, command construction, terminal state, and local authoring. Mandatory module rules live in [Module instructions](#module-instructions) below.

The directory map follows ownership. `domain/authoring` holds
pure local intent, while `domain/conversation` folds Runtime facts for presentation.
`application/workbench` owns authoring, outbox transactions and the complete
installed-command intent lifecycle; terminal code
commands that owner instead of coordinating durable and live queue state itself.
Typed Memory entries also retain original decision, patch and target admission;
terminal delivery consumes pending readouts and renders retry instructions.
`application/mutation` shares exact replay admission across Run and Session
workflows. Root composition opens Workbench lazily and supplies consumer-owned
Runtime ports. The CLI-local executable adapter lives in `adapter/sideload`,
with command contracts in `application/extensions`. Runtime-installed terminal
views use the public package catalog and captured invocation binding. Built-in
Oolong block and tool presentations stay private to terminal; command output
renderers stay private to `delivery/cmd`.

Tool presentation consumes the SDK's canonical built-in names, shell arguments
and normalized results, and Scope's filesystem and HTTP request types. Unknown
tools display complete raw JSON: a field named `command`, `path`, `output` or
`exitCode` does not declare its meaning. Raw arguments and results retain exact
numbers and remain available alongside known tool presentations. Rebuild CLI,
SDK and Runtime together for the moved Go contracts; wire shapes are unchanged.

## Verify

```sh
go test ./...
go build ./...
```

Use real Runtime scenarios for changed product flows and real PTY tests only when terminal behavior is the contract.
These commands use the repository's `go.work` and validate coordinated Runtime and CLI
changes without publishing modules. Before an independent CLI module release, run the
same checks with `GOWORK=off` against the matching published Runtime versions.

## Module instructions

Flame CLI owns command routing, process behavior, terminal interaction, rendering, and CLI-local authoring state. It consumes Runtime; it is not a second Runtime.

Read [`../AGENTS.md`](../../AGENTS.md), [`../DEVELOPMENT.md`](../../DEVELOPMENT.md), and [`ARCHITECTURE.md`](ARCHITECTURE.md) before changing this module.

- Runtime remains authoritative for Session, Run, Segment, Item, Goal, Plan, Interrupt, provider/model selection, execution, persistence, compaction, and recovery. Do not mirror their states, validation, errors, feature catalogs, or lifecycle transitions in CLI-owned types.
- Consume the public HTTP Runtime binding through narrow interfaces defined by CLI consumers. Use Runtime Protocol values at that boundary instead of translating them into a synonymous CLI data model.
- CLI-owned models are limited to presentation and interaction concerns such as Conversation folding, selection, drafts, prompt history, queue intent, stash, rendering, and terminal focus. Give a local aggregate behavior when it owns legal transitions; keep Runtime projections and rendering inputs as data.
- `main.go` selects one immutable Runtime target, owns signals and streams, and closes its binding once. The Runtime service owns its shutdown. Do not pass a service bag or service locator through commands, workflows, or terminal state.
- Cobra and Viper stay in `cmd` and the process composition path. Commands construct fresh trees, parse typed input, call one CLI use case with `cmd.Context()`, and write through Cobra streams.
- Oolong and terminal protocols stay in terminal delivery. Rendering reads state; it does not repair or advance Runtime state.
- Organize packages around cohesive CLI workflows and durable local owners. Prefer several responsibility-named files in `run`, `session`, `command`, `conversation`, or `terminal` over packages for each action, interface, request, or response. Merge single-consumer forwarding packages into that consumer unless they isolate an external boundary.
- Production code has one Runtime path. Keep fakes beside tests or in test-only support; do not ship a mock Runtime selected by environment configuration.
- Runtime events are observations. Completed Runtime Items and authoritative snapshots win after gaps, reconnects, and cold recovery.
- Preserve exact provider/model identity and model-owned options. Never infer a provider from a model name or retain credentials in history, frames, errors, or logs.
- Use `/Users/tangerg/Desktop/grok-build` as visual evidence for terminal hierarchy, density, streaming stability, and interaction feedback. Preserve Flame vocabulary and Oolong ownership; do not copy its internal architecture.
- Test user-visible one-shot and terminal flows. Use in-memory root-command tests for routing, deterministic render snapshots at fixed dimensions for visual regressions, and a real PTY only when terminal escape sequences, resize, focus, input decoding, or restoration are the contract.
- `internal/adapter/runtimebinding` is the single external translation boundary. Its `Connection` owns binding lifecycle, negotiation, the immutable capability `Profile`, and DTO translation but no product state machine; only the composition root may fan it out into consumer-owned ports. Keep production packages under the explicit `domain`, `application`, `adapter`, or `delivery` ring unless a cross-ring mechanism has proven peer consumers.

Tool policies use Runtime's source references. MCP commands address a server as
`<name>` for a user server or `<installation-id>/<name>` for an installation server; the
CLI parses that argument once into Runtime's structured `MCPServerID` and renders server
identities back in the same form; a tool source reads `builtIn/<name>`
or `mcp/<server>/<tool>` with the server in that form. `/mcp-tool <server> <tool>
<enable|disable|allow|deny>` changes exposure or creates a global standing rule.
`/rules` shows source identity, explicit subject match type, and stale authority; `/rule-delete` forgets a
specific rule. Connection forms contain connection configuration only. Setting
an allow or deny replaces the existing decision for the same scope, source, and
subject type and value; distinct matching patterns of equal specificity still favor deny.
Approval changes do not wait for MCP connection or authorization operations.
MCP secret forms validate their set/clear shape through the generated protocol
contract. Runtime owns environment and HTTP header admission. Environment keys
and values reach that owner unchanged, including empty and whitespace values;
an empty value sets `KEY=` rather than removing the variable.
`flame approvals ls` lists global rules; `--session` adds that session's visible
rules. `/mcp-tools` includes disabled tools across configured servers, and tool
listings show each instance-qualified model name and the sources sharing its short label.
A server's inline status problem is rendered from its closed category; a category
outside the one its state allows is reported as a Runtime contract violation rather
than printed as raw text. Runtime and clients must use the same protocol revision, and obsolete Runtime
approval databases require a fresh data directory rather than data migration.

`/utility default` uses the Runtime default model for subsequent utility calls;
`/utility <provider/model>` assigns an explicit model. An installed model selector
may change the final route. The former `/utility inherit` command is removed.

## Runtime plugin commands

The terminal's `/plugins` shows package name, version, source and status on both
execution hosts. Its Runtime rows use the same installation catalog as
`flame plugins list` and refresh on Runtime changes. Its local rows use the
CLI's discovered command packages. `/reload <name>` and `/unload <name>` control
those local commands and their dependents for the current CLI process.

`flame plugins call --request '<JSON>'` takes a `route` with the exact installation,
digest, contribution, contract, method and target, plus an `input` string containing
feature JSON. Installed packages publish their terminal management and native
actions through [terminal views](../../plugins/README.md#terminal-views).
The pending-command file uses the nested route and retains the original input
bytes.

`flame plugins providers` reads explicit provider choices. Use
`flame plugins select-provider --request '{"role":"memory","installationId":"…","contribution":"memory-provider"}'`
to select a declared installation/contribution for future calls. Enablement does
not select a provider; several candidates may be enabled. Disabling or removing
the selected provider leaves the choice unavailable rather than selecting another
one. Selection preserves private data and the original route of pending commands.

`flame plugins compositions` lists consumer-selected decorator chains in their
explicit outer-to-inner order. `flame plugins set-composition --request
'{"contract":"<canonical capability JSON>","members":[{"installationId":"…","contribution":"…"}]}'`
sets that order through the Runtime command owner; retain its printed command ID
for uncertain acknowledgement recovery. `flame plugins resolve-composition
--request '{"contract":"<canonical capability JSON>"}'` reports current exact
bindings in that same order. Unavailable members are errors, never silently
removed or replaced. These commands do not activate backends or create another
composition store.

`flame plugins list` inspects admitted releases, each installation's desired `enabled` value, Skill provenance, typed admission diagnostics, the
realization Runtime observes now (release availability and unavailable backends) and each
declared input's state. A configured secret input, including every header and
authorization input, reports `configured` and never carries its text.
Installation, explicit release selection and opting into a release catalog are
trust decisions. Selection preserves
desired enablement and refuses a candidate missing required retained inputs before mutation.

To require macOS isolation when installing an explicit-query package, use
the following form. `plugins list --json` exposes the selected release's
`isolated` property. Upgrade within the same execution profile.

```sh
flame plugins install --request '{"source":"/absolute/releases/query.zip","isolated":true}'
```

Search a publisher's HTTPS catalog by package name or description. The result
includes versions, target platforms, archive URLs, archive checksums and Frame
release digests. Omit the query to list the catalog.

```sh
flame plugins search review --catalog https://packages.example.org/catalog.json
```

To get the chosen ZIP on the CLI machine, use its archive URL and archive SHA-256.

```sh
flame plugins acquire 'https://packages.example.org/releases/review-1.2.0.zip' \
  --sha256 '<archive SHA-256>' --output /absolute/releases/review-1.2.0.zip
```

The command prints the verified local path. When using a remote Runtime, transfer
the archive to that host before passing its path to `install` or `stage`.
An upgrade uses `stage` followed by an explicit `select` with the installation
ID and release digest returned by Runtime. The archive checksum verifies
transport bytes. Frame derives the release digest from the manifest at admission.

To opt in to automatic updates, use the observed installation ID and selected
digest from `plugins list`.

```sh
flame plugins follow --request '{"installationId":"<id>","digest":"<selected digest>","catalog":"https://packages.example.org/catalog.json"}'
```

The Runtime host checks the catalog on opt-in, on startup and every 15 minutes
while running. It follows newer stable versions in the selected major for its
own OS and architecture. A manual staged release pauses following until the
user selects a release. Explicit selection pins the installation. You can also
pin the current release by running `plugins follow` with its ID and digest and
omitting `catalog`. `plugins list` shows the retained `followCatalog` and any
manual staged release. The Runtime logs failed checks and continues on the
original selected release.

`install`, `stage`, `select`, `follow`, `configure`, `set-enablement`, and `uninstall`
accept their exact Runtime JSON request through `--request`. Source paths refer to the
Runtime machine. Each mutation prints its command identity to stderr. The
`install`, `stage`, `select` and `configure` commands print the acknowledged
`installationId` and release `digest`.
`set-enablement` prints the original decision's `installationId` and `enabled`.
Use `flame plugins list` for current state. `uninstall` prints nothing on success.
Retain the identity and use
`--command-id` with the original request to recover an uncertain acknowledgement.
Configuration requests include the selected release's `digest` as well as `installationId`,
and are deltas: `valueChanges` sets or clears named inputs, and `serverChanges` and
`skillChanges` map component names to `enable` or `disable`. Unnamed inputs and components
keep their current value or enablement.

Session naming uses the existing `flame session rename <session-id> <title>` command,
with the same inspected revision and original command identity as canonical Session
editing. Public plugin components call that same `sessions.update` owner. The former
`plugins rename-session` wrapper is removed without an alias; do not translate an
unresolved old request into another method or identity.

Terminal Rename captures the selected Session's revision when its form opens.
Neither a catalog refresh nor a cold read can replace that precondition. Admission
keeps a busy form intact; a refused write restores the original form and draft with
its error. Cancel and reopen Sessions, then Rename, to inspect a fresh title and revision.
Favorite actions and `/rename` also submit their explicitly captured revision.

Runtime rejects a stale digest without applying inputs or component enablement changes;
do not replace the digest in an unresolved request with a newly selected release.
Authored JSON uses Runtime's strict request decoder. Explicit typed nulls cannot become
false enablement or empty change maps; use the declared clear variant. Include required
fields explicitly, including `enabled: false` and empty `serverChanges: {}`.
Invalid requests and replay identities are rejected before the CLI opens Runtime.

Installed MCP Tools use Runtime's existing Run/Interrupt path. Human plugin business
operations use the public installed call entrance; Core operations use their canonical
commands. The CLI owns terminal interaction, while approval, execution and receipts
retain their Runtime owners.

Installed operation and point requests carry feature input/attributes and complete
contracts as JSON strings. Returned feature output/values are JSON strings too.
Typed Go readers decode the original source, preserving full-width integers and
receipt lexemes. Rebuild Runtime and CLI together; inline payloads are refused.
Private receipts and local pending input records retain their original JSON and
owner.

An installed release can declare a terminal list with a row key and columns.
The bare `/<view-id>` command lists rows. Providers, MCP, Hooks and the Skill
library declare read-only Runtime queries, and Runtime validates their methods
and refresh topics against the public registry.

Memory, Schedules and Saved usage reports declare views backed by a callable
contribution. Runtime admits the declaration against its contract and resolves
the form field kinds. `/<view-id> <action> [key]` runs a view action or an action
on the row identified by its key or unique prefix. `application/pluginview`
binds the declared literals, row fields, captured workspace or time zone and
form values into one validated input.

A query action calls directly. A mutation stages its complete request, command ID
and replay guard in the workbench before dispatch under the intent
`plugin-view:<installation>/<view>/<action>/<key>`. After a lost acknowledgement
or restart, repeating that action resumes the original request instead of
preparing a new one; only an owner acknowledgement or business refusal retires it.
An open view re-reads its rows on `plugins.dataChanged`, and the view commands are
rebuilt on `plugins.changed`.

A terminal view can also name a native `hostAction`. The installation supplies
the command name and title. The terminal owns the interaction and captures its
original target. Feedback provides `/feedback <JSON>` for the
latest finished assistant reply and passes its own exact provider source to
`feedback.create`. Trajectory provides `/export <markdown|json> [filename]` and
`/import <path>`. The terminal handles its local files and import confirmation.
Runtime still validates and commits the portable Session through its canonical
API. With a remote Runtime, relative paths use the terminal's local directory.
Changing or disabling the contributing release withdraws its commands and closes
any pending import confirmation.

An admitted terminal view is always addressable as
`/view:<installation-id>:<view-id>`. An unambiguous local view name remains a
short command when no native command claims it. Paginated row actions require a
complete, non-cyclic result set so a truncated prefix cannot select the wrong row.


## Local CLI packages

A local command package uses the same Agent Plugins `plugin.json` identity and
metadata as a Runtime package. Place the package directory in a trusted
`plugins.directories` root from user configuration or an explicitly selected
`--config`, or pass its directory with `--plugin-dir`. Workspace configuration
cannot select executable package roots.

```json
{
  "$schema": "https://agent-plugins.org/schemas/1.0.0/plugin.schema.json",
  "name": "example.local-notes",
  "version": "1.0.0",
  "extensions": {
    "io.github.tangerg.flame.cli": {
      "protocol": 2,
      "entry": "bin/local-notes",
      "commands": [{"name": "local-notes", "title": "Read local notes"}]
    }
  }
}
```

The CLI loads this namespace only from its trusted local roots. Runtime admits
its own namespace and manages server execution on the Runtime host. A package
may carry both declarations under one name and version. The CLI declaration
can list other local package names in `requires`. A command can declare
`aliases`, `arguments` and `timeoutSeconds`.

The CLI captures the executable's digest at discovery and verifies a private
copy before launching it with the package directory as its working directory.
The executable reads one JSON request from stdin and writes one response with
`protocol: 2` and a `message`. The request carries `workspace`, an opaque
Runtime-side reference, and `localDirectory`, the client-side authoring root.
Use the latter to access local workspace files when Runtime is remote.
