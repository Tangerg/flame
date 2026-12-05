# First-party portable packages

First-party packages can declare backends, component modules, terminal views
and content. Packages such as Brand, the icon gallery and Notifications run
only in the client.
The [locale packages](#workbench-locales) supply optional translations.
MCP model Tools and human Runtime commands
enter the same existing backend owners. A component does not create a second store.

Goals (`goals`) supplies Goal lifecycle policy. Plans (`plans`) authors and
reviews Plan revisions and contributes the composer progress view. Runtime
commits the accepted state and preserves the original provider binding. See
[Goals](goals/README.md) and [Plans](plans/README.md).

Sales Analysis (`analysis`) owns source CSV revisions, reproducible monthly
calculations and retained results. Deliverables publishes the same result to
native editable Excel and Word revisions. See [Sales Analysis](analysis/README.md).

Code intelligence (`codeintel`) owns language-server queries and version-bound
formatting and diagnostics. Runtime retains the only file mutation path; the
provider computes against supplied snapshots and never commits those transformations.
See [`codeintel/README.md`](codeintel/README.md).

Code Mode (`code-mode`) evaluates JavaScript for the Run's read-only Tool grant.
Runtime owns Tool admission and the recorded outcomes. See
[`code-mode/README.md`](code-mode/README.md).

Model providers (`providers`) owns Scope vendor clients, provider catalogs,
token counting and Embedding execution. Runtime retains credentials, exact
selection, call evidence, accounting and recovery. Its installed settings page
owns graphical drafts and command observation through those public operations. See
[`providers/README.md`](providers/README.md).

The MCP connector (`mcp`) owns its server directory and OAuth attempts. Its
settings component owns drafts, import progress and original command observation.
Runtime retains host credentials, launch permissions, live connections and tool
approval. See [`mcp/README.md`](mcp/README.md).

Hooks (`hooks`) owns authored rule discovery and bounded command execution.
Runtime supplies project identity and trust, retains each captured source and
owns final event decisions and Tool authorization. See
[`hooks/README.md`](hooks/README.md).

Remote agents (`a2a`) owns A2A discovery, remote requests and durable task
bindings. Runtime retains Tool admission and internal delegation. See
[`a2a/README.md`](a2a/README.md).

ACP sessions (`acp`) owns connections to approved ACP agents and the evidence of
their native sessions, prompt turns, permissions and cancellation. Each agent
owns its native history. See [`acp/README.md`](acp/README.md).

Session search (`session-search`) offers the Work Index finder and its shortcut
through an installed client effect. See [Session search](session-search/README.md).

File browser (`file-browser`) presents the captured Workspace directory and
opens files through the workbench reader. See [File browser](file-browser/README.md).

Task worktrees (`task-worktrees`) provides the Workspace dock panel for creating,
reviewing and handing off tasks. Runtime retains the worktree record and Git
mutation receipts. See [`task-worktrees/README.md`](task-worktrees/README.md).

Background work (`project-background`) presents a Project's admission settings
and recent Runs. Runtime owns policy and receipts. See
[`project-background/README.md`](project-background/README.md).

Skill learning (`skills`) owns discovery choices, proposals, review decisions,
learning cadence and archive advice. Runtime grants bounded call-scoped history,
source-document and model access. It authorizes paths and publishes the approved
bytes through the original operation. See
[`skills/README.md`](skills/README.md).

Generated interfaces (`genui`) accepts a bounded interactive document through
`genui_ui_present`. Its immutable presentation captures official A2UI 1.0 messages, a trusted Flame
catalog and explicit action bindings. Runtime Tool history retains the accepted
document; the official A2UI processor owns local draft values. Queries and confirmed commands use real
captured plugin bindings and the existing Runtime command journal. Followups enter
the original Session through the shared Agent input owner. Generated output cannot install code, choose a catalog or broaden the Runtime bridge. See [`genui/README.md`](genui/README.md).

Computer use (`computer`) directly loads a selected installed CUA engine on
the Runtime host. Its public workspace component owns no permission or execution
state: it observes the backend's human-authorized control lease, exact live
permission requests and original command receipts. The backend serializes desktop
execution, retains original media, ends each upstream control turn, and retires
uncertain processes without replay. Installing the plugin does not launch a
desktop engine. Operator-console isolation and the real native prerequisites are
described in [`computer/README.md`](computer/README.md).

Each source plugin uses `backend/`, `component/` and `package/` for the capabilities it actually has. The Flame namespace in `package/plugin.json` references one local declaration file.
That strict declaration names each independent contribution ID, its contract file,
server and export. Composition belongs to the consumer contract. Multiple
contributions may share one backend; selection never equates their IDs with the
server name. Installation reads these files without executing package code.
The declaration uses the public `plugincontract.Protocol`, currently
`io.github.tangerg.flame/plugin/1`, the same Flame plugin protocol identity its
contracts carry. It is independent of the Frame portable descriptor and transport
versions.

A callable contribution may declare named `requires` entries with `id`, a local
`contract` resource path and `optional`. Resolution uses exact admitted contracts:
selection uses the configured installation/contribution, and collections return
the enabled members. `plugins requirements --request '{"installationId":"…","digest":"…","contribution":"…"}'`
projects these bindings through the same Runtime Go/Protocol/TypeScript query.
An absent optional collaborator has an empty binding list. Required activation
edges are checked across all contributions sharing an executable entry; optional
collection members do not introduce startup edges. Managed admission captures
one immutable dependency set, waits for required providers' already owned connection
attempts, verifies the exact backend exports and methods, and sends the named set
through `pluginmcp.SetUp` and its compiled `pluginmcp.SetupMethod` before publishing
the session or Tools. Fresh cross-plugin
installed calls check this captured set; a later selection changes a future
activation without changing an existing binding. Failed setup retires callbacks,
session and leased executable without changing desired enablement. The inspection
query resolves current metadata and does not activate code.

Go backend authors import `github.com/Tangerg/flame/sdk/go/plugin/mcp` as `pluginmcp` and
register `pluginmcp.Backend.OnSetup` before `Publish`. `pluginmcp.Setup.Contributions`
returns detached named bindings; an optional absence has an empty list. Return a
closer for acquired resources and honor the setup lifetime's cancellation. It is
closed once after failure or session retirement; `Backend.Close` cancels and joins
all setup lifetimes. TypeScript authors use the same generic setup contract
through `@flame/backend-sdk/mcp`. Setup prepares registrations and collaborators; irreversible
business effects belong to explicit operations with their command/receipt contract.
Point values and applicability are validated by the consumer-owned contract.
Requirement inspection and the existing MCP connection status explain selected
bindings and activation failures; transitive failures preserve the consumer path.
No separate readiness ledger advances those facts. CLI `plugins compositions`,
`plugins set-composition` and `plugins resolve-composition` inspect/change these
existing owners without loading a graphical component.

Use `onDemandServers` in the Flame declaration to name servers that serve
explicit capability calls. An enabled on-demand server remains disconnected
until the first such call or an explicit reconnect. Concurrent callers reuse
the same connection attempt. After a connected installed backend exits, the next
explicit capability call waits for its original instance to retire and opens a
fresh connection for the selected installation. Accepted commands retain their
original binding and receipt. Background and after-Run contributions require eager servers.
On-demand servers do not join MCP Tool discovery. The default distribution
uses this mode for Feedback, Session investigation, Lifecycle hooks, Model router,
Goals, Plans and Guardrails.

### Isolated native operations

Declare `"isolated": true` in the Flame declaration for a release that serves
explicit installation-scoped queries and commands through one packaged native backend.
The release is admitted with that execution profile. Its backend starts on
the first explicit call. It can read the sealed release and system libraries.
Its private installation directory is writable, and its environment is built
from those paths. macOS Seatbelt blocks access to other file contents, network
access and child processes. Commands can change the installation's private data.
Commit the private change and its receipt together using the ordinary command
contract. The profile grants only explicit operation calls with the installation's
own environment. Systems without Seatbelt report the backend unavailable.

An isolated installation can stage and select only isolated releases. This
also applies to followed catalogs. To require the profile at installation,
pass `isolated: true` in the Runtime install request. An ordinary native release
cannot satisfy that request.

Build target-specific packages from the repository's local `go.work`:

```sh
node tooling/plugins/build-packages.mjs --os darwin --arch arm64 --output /absolute/new/packages
```

The output directory must not exist. Native backend compilation accepts Darwin,
Linux and Windows on amd64 or arm64. Saved usage reports is a portable managed
Node backend; the distribution's selected companion targets live in
`packages/local-runtime/node-release.json`. A distribution build refuses targets
without a selected Node artifact. The builder uses this directory's `preset.json`
by default. Pass `--preset /absolute/research.json` to build another distribution.
Its `packages` object names source directories and gives the initial enablement
of each included package as a boolean. A false entry ships and installs the
release with its contributions withheld until the user enables it. The default
distribution ships the icon gallery this way. An empty object builds a catalog
without packages. The output carries the same preset beside the chosen releases.

The `providers` array selects initial providers by package identity and
contribution from the enabled packages. Runtime derives selection roles from
the published contracts and preflights the catalog before installation. Runtime
applies initial enablement and provider choices on first initialization.
The optional `instructions` text supplies the distribution's persona for new
Runs. Runtime captures it as the first instruction source, ahead of Project
instructions and agent documents. A preset also declares `workspaceTools`.
`coding` includes workspace reads, searches, edits, patches and the selected Shell
tools. `read-only` offers workspace reads and searches. A research distribution
can pair `read-only` with research instructions and the existing Knowledge base,
Web and Deliverables packages. Installed Tools keep their own admission and
approval. Accepted Runs retain the workspace Tool choice captured at opening.

The distribution selects the trusted native Shell and Git workspace adapters
with `shell` and `workspaceGit`. These choices take effect when Runtime starts.
A read-only distribution can leave both out. Workspace views and installed
Tools continue to use their own package enablement. The [Runtime
distribution contract](../runtime/README.md) describes the native program and
worktree writer requirements.
The same build copies each backend's generated contracts and declared resources.
It invokes the prebuilt `pluginpack` author command to write the neutral
`manifest.json`, using the same Flame-to-Frame projection as Runtime. Raw source
directories without that manifest are not installable releases.
GitHub uses the same package path with a declared optional secret token input;
its unset configuration supports public reads without blocking catalog initialization.
Package namespaces contain projections of their owner's canonical contracts.
Memory binds the public SDK contract. Each other native feature keeps its Go
contract definition in its own `contractgen/` publisher and carries the generated
`contracts/contract.generated.go` descriptor beside its implementation. Pure
`internal/wire` DTOs and schema hooks do not import that generated projection.
Runtime bindings use `pluginmcp.Implement` against the published descriptor; moving
an implementation to another Go module cannot advance the contract identity.
Run `make generate` from the repository root after changing definitions. It
publishes consumer contracts before backend, CLI and component projections;
the package builder copies those namespace resources into the output.
Runtime and CLI build targets place it in `plugins` beside their executable.
Runtime preflights the distribution's source identities before publishing any new
installation. An unreadable or unidentifiable source reports its path. A release with
admission findings is installed disabled, with its diagnostics available in plugin
management for staging a repaired release. Healthy packages stay eligible for their
declared default roles. No provider is required for management or history reads;
new model work requires an active provider. Restart preserves user decisions.
See [release packages](#independent-author-projects-and-release-packages) for
publishing updates and choosing how an installation receives them.

Installed native JavaScript components run as trusted host code. Their placement
in a file or tool-result renderer does not impose a read-only permission: the
component receives the live Flame client. Install native components only from
publishers trusted with that client. Third-party untrusted HTML is supported only
through the isolated, bridge-free preview; it cannot use native component APIs.

The source folders contain no compiled backend; installation never builds code or
installs dependencies. Executables are shipped in the admitted package. `--replace`
requires a completed catalog whose release manifests account for each file.
Keep authored copies outside the generated catalog. The builder stages the new
catalog before moving the previous one.

See [Memory](memory/README.md) and [Schedules](schedules/README.md) for fact owners
and lifecycle contracts, [Knowledge base](knowledgebase/README.md) for document
publication/retrieval, and [GitHub](github/README.md) for repository read/write operations and
credential/cache boundaries. [Model router](modelrouter/README.md) owns role and
captured-envelope routing policy. The installed [model adapter](providers/README.md)
owns actual Scope construction; Runtime retains captured facts, admission and accounting.
[Guardrails](guardrails/README.md) owns protected phrases and refuses matching
model-visible inputs before provider dispatch.
[Web research](web/README.md) owns Jina/Tavily calls and captured-page browsing;
its private archive preserves immutable source versions.
[Saved usage reports](usagereports/README.md) archives daily and weekly responses
from the public core accounting callback without creating another ledger.
[Native sandbox](sandbox/README.md) owns bounded code execution in private scratch
workspaces and original command outcomes through the shared native confinement.
[Professional deliverables](deliverables/README.md) owns immutable native Office/PDF
revisions, local edits, confined rendering and recalculation, source-bound review
evidence and delivery exports. Its component and model tools share that owner;
the host's public binary file-save capability owns only the final transfer.
[File watch](filewatch/README.md) owns configured file triggers and durable original
dispatch intents over the public Runtime workspace observation stream.
Other packages contain only their declared content or presentation resources.

Each native backend has one process entry in `<name>/backend` and private
implementation under `<name>/internal`. Domain types own deterministic policy;
Application owns workflows; private SQLite adapters own persistence and atomic
receipts; contract code publishes typed projections. Delivery, Tool codecs and
callback adapters live with the process that composes them. A plugin only keeps
the boundaries its behavior requires.

The first-party backends belong to the independent `plugins/go.mod` member of
`go.work`. They import the public SDK, never Runtime implementation; Go's
`internal` visibility rejects any import of Runtime implementation packages. Host
integration tests exercise published contracts and installed executables. Author export carries a selected plugin's
backend, required internal sources, component and release resources as one
independent module; it does not grant Memory's canonical publisher authority.
Frame owns methods, schemas, invocations, exact JSON, instances and lifetimes.
Flame's public MCP binding owns its setup, callback, stream and receipt vocabulary;
Go and TypeScript consume one generated transport definition. Its model roles,
Tool adapters and product contracts remain in their original public SDK.

## Completed Run maintenance

An installed contribution declares `"afterRun": true` to receive completed-Run
work. Its backend must be enabled. Selection contracts receive work when that
contribution is selected. Runtime captures the eligible installation, release
and contribution identities when the root Run completes and processes them in
installation and contribution ID order. After a Runtime process exit, its
outstanding work keeps those original targets. A failed contribution does not
prevent delivery to other eligible contributors.

A new maintainer implements the public `flame.run-maintenance.v1` collection in
`sdk/go/plugin/runmaintenance`. Its command receives the completed root
Run ID, Session ID, completed Tool call count and whether that Run compacted.
The callback grants used by the selected Memory and Skills contracts stay
scoped to their typed operations. The original Run and contributor identify each
command. For a dispatched command, Runtime can recover the original receipt.
Each backend owns its changes and their receipt.

## Independent author projects and release packages

Export one complete plugin outside the checkout:

```sh
node tooling/plugins/build-author-kit.mjs --plugin guardrails --module-path example.com/author/guardrails --output /absolute/new/author --offline
node tooling/plugins/build-author-kit.mjs --plugin usagereports --output /absolute/new/typescript-author --offline
```

Go authors own their explicit module namespace. TypeScript authors need no Go
module, DTO source or compiler. Their kit carries packed `@frame/sdk`,
`@flame/backend-sdk` (including its `/mcp` subpath), the public UI/client packages, its own npm
lock and prebuilt development-only
contract generators and `pluginpack` release builder. Backend and component sources use separate TypeScript programs
projected from this repository's respective compiler configurations.
New features publish one owned descriptor; implementations of existing consumer
contracts reuse the published exact schemas. Native feature kits carry their
original `contracts/` projection, while `contractgen/` stays with the publisher.
Author `go generate` refreshes package and UI projections from that descriptor,
not from schemas re-derived after moving the implementation types. Memory uses the public
[`sdk/go/plugin/memory`](../sdk/go/plugin/memory/README.md) contract, so its
author namespace cannot redefine the host's role. Go
production and tool dependencies are vendored from immutable workspace-member
module artifacts; SDK source and manifests are never rewritten or trimmed.
[Consumer distribution](../docs/reference/consumers.md) explains frozen candidate
versions, verified local materials and isolated offline execution. UI-backed
projects consume packed SDK/UI/icons packages and their own npm lock. JS
independent installation is separate from the Go offline guarantee.

Managed feature authors define exactly one `contracts/<name>.json` or
`contracts/<name>.ts` for each declared `<name>.generated.json` resource. A TypeScript
source exports its descriptor as the default value; it may derive schemas from the
same types used by its backend. Repository and exported-author generation share
one implementation. The generator uses the public exact JSON codec and preserves
wide numeric bounds. It stages every contract in the project and checks the
output paths before publishing any resource or component projection.
Independent descriptors require separate projection directories;
a component's generated method file has one descriptor owner. Tool-only backends
need no descriptor or contract generator. Native backends retain their Go-owned
generation path.

In the independent author directory:

```sh
GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOFLAGS=-mod=vendor go test ./...
GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOFLAGS=-mod=vendor go generate ./...
# UI-backed plugins additionally run npm ci --ignore-scripts, npm run typecheck and npm run build.
node build.mjs --source "$PWD" --os darwin --arch arm64 --output /absolute/new/packages --archives /absolute/new/releases
```

An exported TypeScript project with a managed backend provides these npm commands.

```sh
npm ci --ignore-scripts
npm run generate
npm run typecheck
npm run package -- --output /absolute/new/package --archives /absolute/new/releases
```

The exported README lists the scripts in that project's manifest. Run its test
and component build commands when present before packaging. Resource-only kits
package directly through `node build.mjs --source .`.
Place the archive directory outside the build output. A failed author build
removes the directory it created so the output path can be retried.
These commands run outside the Flame checkout without Go. The package builder
compiles a declared `backend/start.mjs` from author `backend/start.ts` with an
explicit compiler and includes its complete chunks, maps and package resources.
It rejects unresolved modules, computed module loading and native addons in
portable output. There is no dependency installation at activation.

The collection coordinator calls the same explicit source/output builder used by an exported author project. Install the resulting ZIP through the ordinary
Runtime `plugins.install` operation or CLI with its absolute Runtime-host path:

```sh
flame --runtime-url http://127.0.0.1:17171 plugins install --request '{"source":"/absolute/releases/plugin-flame.guardrails-1.0.0-darwin-arm64.zip"}'
```

Native ZIPs contain the platform's executable and declared resources, with
executable permissions preserved. Portable managed ZIPs have no platform suffix
or bundled interpreter. Both contain Frame's neutral manifest, lock and complete
artifact inventory. That manifest supplies the sole immutable release digest;
Runtime verifies it and admits the matching Flame metadata interpretation.
Installation needs no Go, system Node, compiler, source checkout or dependency installation.
Choose the Runtime host's OS/architecture. Native sandbox availability follows
the actual confinement mechanism.

Publish a catalog by collecting release entries in a JSON object with a
`releases` array. The author builder emits an entry on stdout when it builds a
ZIP with `--archive-url`.

```sh
node build.mjs --source "$PWD" --os darwin --arch arm64 \
  --output /absolute/new/package --archives /absolute/new/releases \
  --archive-url https://packages.example.org/releases/plugin-flame.guardrails-1.0.0-darwin-arm64.zip
```

Publish each ZIP at its declared URL before publishing its catalog entry. The
entry carries the manifest package and canonical semantic version, Frame release
digest, archive SHA-256 and native target if applicable. An optional
`description` is searchable. Use one portable entry or one entry per supported
OS/architecture for a package version. Serve the catalog and archives over HTTPS.

Use [`flame plugins search` and `acquire`](../apps/cli/README.md#runtime-plugin-commands)
to find the release and verify the downloaded bytes on the CLI machine. Runtime
admits the archive through the absolute source path. For upgrades, select a
staged digest manually or explicitly authorize following a catalog.

Installed process entries must be packaged executables or managed Node entries;
ambient commands and installed HTTP backends are refused. Ordinary user-configured
MCP connections retain their existing transport support.

The exporter includes `backend`, `component`, owned `contracts` and `package`,
and generates the project README with its selected author commands.
Contract definition tools stay with their publisher; the author's pinned public
dependencies carry existing consumer contracts. Local generation refreshes package
and UI projections without deriving a replacement role from relocated Go types.
New author-owned features may define their own schemas and consumers explicitly.
Pinned installations require explicit admission and selection of rebuilt packages. Original pending work
retains its old release and receipt route; finish it with the matching original
host/binary before upgrading. Private business schemas and core accounting ownership
are unchanged. No compatibility reader or automatic data conversion is supplied.

## Shared page resources

First-party components consume the shared `@flame/ui` and public SDK. Each
component owns its read requests, accepted pagination history and local drafts;
failed reads retain the last accepted snapshot and cursor. File and Tool result
renderers use ordinary components over public frozen captured data. Memory, Schedules, Skills, Diagnostics, Trajectory, Diff, Usage and Icon gallery are ordinary
React components built through the public SDK. Usage reads the existing public
Runtime accounting query; Diff reads the canonical workspace query using a captured
public context. Trajectory reads canonical Session history through a frozen public
Session ID, preserving accepted pages/cursors after failed reads. Skills reads canonical catalogs/documents and performs library/proposal commands
with captured revisions and original uncertain-command handles. It consumes the
existing public Runtime change subscription; no private Host forms remain.
Icon gallery bundles the icon owner's canonical exports.
Diagnostics uses the public SDK client-telemetry collaborator for detached local
reads and owner-directed clearing. These page resources use public Runtime or client capabilities. The Skills
backend separately contributes optional automatic learning advice.

Build `icons` and `ui` first, then run:

```sh
npm ci
npm run build --workspace @flame/icons
npm run build --workspace @flame/ui
npm run build --workspace @flame/plugins
npm run check --workspace @flame/plugins
```

`build-components.mjs` builds each `component/component.tsx` into the entry
selected by its package declaration. The same builder runs in exported author
projects. Compilation and export validation finish before publishing the ESM
module and its graph. `--check` verifies both files byte for byte.
The graphical loader supplies the actual shared host modules.

An installed `projectView` is offered from Project Home. It receives the
opened Project ID through the captured view target. Background work,
GitHub, Knowledgebase and Methods use this placement.

The retired HTML view and renderer sources, resources, channels and build paths are removed. Reinstall changed packages and
explicitly select their new digests.

## Installed settings

`settingsPane` components use the same installed resources and captured lifetimes
as workspace views. The host lists them in its Extensions settings group and
withdraws them when the installation becomes unavailable. Brand identity and
Hooks management are ordinary installed components; they have no compiled host
page or second settings registry. Hooks changes use canonical Runtime trust
commands and retain the original mutation for explicit reconciliation.

The Brand component consumes the canonical `@flame/brand-assets` package. Its
module embeds the original PNGs; `saveFile` transfers those same bytes through
the host's destination owner. The author kit packs this asset package whenever
the selected component imports it.

## Terminal views

A declaration's `terminalViews` give terminal clients a management screen
without compiled-in package types. A list declares a `method`, its `rows`
array, a row `key`, and labeled `columns`. Optional `summary` fields read
directly from the query result. Paths walk nested objects with `/`.

A view with a `contribution` calls that installed capability. It may add
cursor `paging` and `actions` on the `view` or a selected `row`.
Every input property is bound to exactly one source: a literal `value`, a `row`
field, a client `context` fact (`workspace` or `timeZone`) or a `form` field with
an optional default. Runtime refuses a view
whose methods, properties, row fields or required inputs disagree with the
contract and derives each form field's kind and choices from the bound schema.
Memory, Schedules and Usage reports declare terminal views.

A view without a contribution declares a read-only Runtime query and its
public Runtime `refresh` topic. Its input binds literals and captured context.
Package admission checks the query against the Runtime registry. The query
uses normal Runtime permissions and wire validation over embedded and remote
connections. Providers, MCP, Hooks and Skills use this shape for their lists.

A view may declare `hostAction` in place of its list. The package supplies the
command ID and title and the terminal supplies the native interaction. Available
actions are `recordFeedback`, `importSession` and `exportSession`.
`recordFeedback` must name a local contribution with the canonical Feedback
contract. It submits through `feedback.create` with the captured contribution
source. Session transfer actions use the canonical Session commands and the
terminal's local file interaction. A host action has no list or list actions.

## Contextual Session actions

A public component may declare Session scope and `sessionAction` placement. It is
registered in the existing Session row menu from local admitted metadata; the module
loads when opened. The SDK captures the accepted ID/revision/title. Trajectory owns
its naming form and calls canonical `sessions.update`, preserving unknown-command
reconciliation. No closed contributes.actions or plugins.renameSession wrapper remains.

## Workbench locales

`locale-*` packages carry JSON dictionaries. Runtime reads the dictionary from
the selected release. The graphical Host owns language preference, English
fallback, and dictionary withdrawal. Disabling or removing a locale withdraws
its dictionary while retaining the saved preference.

## Publishing plugin contracts

Go publishers derive schemas from their current owned types. Moving those types
changes Scope's qualified schema definition names and therefore the release
contract identity. Regenerate the canonical descriptor, SDK and client bindings,
backend resources and component together, then build and explicitly select the
complete new release. Former Go paths and schema aliases are not retained.
Descriptor-owned contracts, including Saved usage reports, keep their published
opaque definition names. Memory's implementation binds its canonical SDK contract;
only the separate canonical publisher can advance that contract. Native private
feature publishers follow the same ownership rule within their own plugin:
`make generate` runs the original `contractgen/` programs before regenerating
implementation, package and client projections. An exported author module binds
the published descriptor; it cannot redefine the original named contract merely
by deriving equivalent-looking schemas from its relocated local types.
