# First-party portable packages

Packages publish backend operations, graphical components, terminal views, or
content. The owning package README describes its feature. Runtime owns product
admission and projections. A backend owns its business effects and receipts.
Both an installed Tool and a human command enter that same backend.

## Package layout

- `backend/` composes the process that serves the package.
- `internal/` holds private policy and persistence for native backends.
- `component/` builds the optional client module against the public SDK and UI.
- `package/` contains the Agent Plugins manifest, declared resources, and
  generated release contents.

The `io.github.tangerg.flame` extension in `package/plugin.json` names one
local declaration with the public `plugincontract.Protocol`. Each callable
contribution has its own ID, contract and export. The one backend of a package
serves all of them. Installation inspects metadata before any activation.

Runtime accepts a declaration as a whole. An unknown member, a missing file, a
contract it cannot read or two entries that contradict each other refuse the
package, and the refusal names the entry. Only a field of `plugin.json` that
Flame does not know and a Skill that is not valid are left out, because the
package standard has a client go on without them. The release lists both under
`omissions`. The author tool refuses a package with either.

`plugin.json` says in one short sentence what the plugin does. The declaration
gives it a `title`, and `localizedTitles` and `localizedDescriptions` by
locale. Each of its `inputs` takes the same `title`, `description` and
translations: name the setting, then say what it is for and what to enter.
Clients show these words before any code loads, and fall back to the package
name and the input's ID. New wording does not make an input a different one.
The backend finds a configured input in the environment variable that its `key`
names. Beside these it sees only the variables of the user's account, so an input
that is not configured stays absent when Runtime was started with a variable of
its name.

Declare dependencies by local contract path, name, and optionality. Setup
receives the installed bindings. An absent optional collaborator is an empty
binding list. When a collaborator is enabled, disabled, updated or chosen anew,
Runtime starts the backend again with its new bindings. Go authors
read them from `backend.Setup.Requirements` and register cleanup with the setup
Lifetime; see the [Go plugin SDK](../sdk/go/plugin/README.md). TypeScript authors use the corresponding
[backend SDK](../sdk/typescript/backend/README.md). Irreversible effects
belong to typed commands with receipts. Use
`flame plugins resolve --request '<JSON>'` for `bindings.resolve`. Supply
`kind: "requirements"` and the exact owner source, or `kind: "composition"`
and the consumer contract document. Check `ready` before using any result.
Missing required slots block capture, while optional empty slots do not.
Use `flame plugins compositions` for explicit consumer order.

`flame plugins release --request '<JSON>'` takes `installationId` and `release`.
The package must be selected, staged or retained by that installation.
`flame plugins contract --request '<JSON>'` accepts the full `source` object
and returns the declared method schemas and audience. Use the exact contract
identity from the declaration when forming a source. Visibility of a signature
does not authorize execution. Methods reserved for the host are rejected at
the same boundary that supplies their audience to discovery.

A backend's standard error goes to [`plugins.log`](../runtime/README.md#run-the-server).

`backend` in the declaration names the packaged program and how to run it. With
`"onDemand": true` it starts with its first use. A plugin that works in the
background or offers Tools needs one that starts by itself.

### Isolated native operations

Use `"isolated": true` for explicit queries and commands served by a packaged
native backend on macOS. The release must satisfy the installed sandbox profile.
An install request with `isolated: true` requires that profile, including when
following newer releases. Unavailable confinement blocks activation.
See [native sandbox admission](sandbox/README.md).

## Build a distribution

From the repository root, build target-specific packages into a new directory:

```sh
node tooling/plugins/build-packages.mjs --os darwin --arch arm64 --output /absolute/new/packages
```

The builder compiles `pluginpack` once for the build machine and removes it
when the build ends. Pass `--package-tool /absolute/path/to/pluginpack` to
use an existing executable. An empty catalog needs no packaging tool.

Use `--preset /absolute/preset.json` to choose another catalog. The shipped
[`preset.json`](preset.json) declares the included package directories and
their initial enablement, explicit provider selections, and optional Run
instructions. An empty catalog is valid. A home receives every package once,
also one that a later build adds.
Startup checks enrolled installations against the bundled Frame manifests,
including when a rebuild changes a release digest at the same version.
Native builds omit repository revision metadata so unrelated commits alone
do not change a package. See
[Runtime initialization](../runtime/README.md#first-party-initialization).

`workspaceTools` is required. `coding` offers workspace reads, search, edits,
patches, and available Shell Tools. `read-only` offers reads and search.
`shell` and `workspaceGit` select trusted native adapters at Runtime startup.
Omit them to withdraw their capabilities. Accepted Runs retain the captured
workspace and executable bindings.

The builder assembles each release with Frame's `manifest.json` and exact
artifact inventory. Install packaged directories or ZIPs, using paths on the
Runtime host. Native archives contain the selected platform's executable.
Managed Node archives rely on the [pinned Runtime companion](../packages/local-runtime/README.md).
Source directories, installed ambient commands, and installed HTTP backends
are outside the portable release contract. Ordinary user MCP connections have
their separate admission rules.

Installed client modules execute trusted JavaScript in the product client.
Inspect a publisher before installing or enabling code. Use the isolated
bridge-free preview for untrusted HTML.

## Before and after a Run

Two public contracts let every enabled plugin take part in Runs, without a role
that the user has to choose. Export one with `flame-sdk contract run-context` or
`run-maintenance`.

- `flame.run-context.v2` is asked once, before a message starts a Run, and learns
  where the Run works. Standing text joins the instructions of the Run. Relevant
  text goes beside the message, under the plugin's name. A contributor that cannot
  answer keeps the Run from starting, and the user reads its refusal. Return
  nothing instead when the text would only have helped.
- `flame.run-maintenance.v2` tells what a completed root Run did. The user can
  already continue the conversation, also across a restart. Runtime tells one Run
  after the other and does not wait for a maintainer that failed.

[AGENTS.md documents](agentdocs/README.md), Knowledge base and Memory contribute
context. Memory and Skills learn from completed Runs. They read the conversation and call a model through the
[host methods](../sdk/go/plugin/README.md#host-methods) that every plugin has.

## Independent author projects and release packages

Export an independent project into a directory that does not yet exist:

```sh
node tooling/plugins/build-author-kit.mjs --plugin guardrails \
  --module-path example.com/author/guardrails --output /absolute/new/author --offline
node tooling/plugins/build-author-kit.mjs --plugin usagereports \
  --output /absolute/new/typescript-author --offline
```

[The consumer reference](../docs/reference/consumers.md#current-source-author-export)
owns source freezing, module artifacts, and independent package inputs.
Follow the generated project's README for the scripts it ships. Go author kits
vendor pinned modules. TypeScript kits carry packed dependencies, their own lock,
and prebuilt contract and release tools.

From an exported Go root:

```sh
GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOFLAGS=-mod=vendor go test ./...
GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none GOFLAGS=-mod=vendor go generate ./...
node build.mjs --source "$PWD" --os darwin --arch arm64 \
  --output /absolute/new/packages --archives /absolute/new/releases
```

For a managed TypeScript backend:

```sh
npm ci --ignore-scripts
npm run generate
npm run typecheck
npm run package -- --output /absolute/new/package --archives /absolute/new/releases
```

Run the kit's tests when present; packaging compiles its component. Keep archives
outside the build output. The release contains the complete declared resources and passes
immutable content verification before Runtime admits it.

To publish a catalog, build an archive with `--archive-url` and collect the
emitted entries in a JSON `releases` array. Each HTTPS entry carries package
identity, semantic version, archive digest, Frame release digest and native
target when applicable. Publish the archive before its entry. Optional
`title`, `description`, `localizedTitles` and `localizedDescriptions` are what
people read and search. Use the
[CLI package commands](../apps/cli/README.md#runtime-plugin-commands) to search,
acquire, stage, select, or opt into following a catalog. Tracking stages the
newest compatible stable release in the selected major version for review.
A staged candidate pauses polling and distribution updates. Explicit
selection pins the new release and stops tracking. A manually installed
archive cannot enroll in the distribution by reusing a package name.

## Writing tools for the model

The model calls a Tool of a plugin by the name its author gave it, and a Tool
of an MCP server by `<server>_<tool>`. When two sources offer the same name, both
get a suffix, so use the exact name in the current directory. The name
identifies a call, the title labels it for the user, and the description helps
the model choose and use it.

- Name a Tool `<plugin>_<verb>[_<object>]`, such as `web_search` or
  `schedules_create`. The first word says what the Tool belongs to.
- Describe the plugin's Tools in one sentence in Go's `Prepared.ToolSummary` or
  TypeScript's `toolSummary`. For an MCP server the directory uses the first
  line of the server's instructions.
- Give each Tool a short sentence-case action title without a trailing
  period, such as "Search the web" or "Delete a schedule". Make the
  object and any consequential action clear outside the plugin's page.
- Open the description with one imperative sentence that fits on one line.
  `search_tools` uses the title and first line for ranking and shows that
  line with the call name. Follow it with paragraphs for when to
  use the Tool, which sibling to use instead, prerequisites, side effects,
  and limits. Separate paragraphs with a blank line and do not hard-wrap.
- Refer to other Tools by the full name the model calls, such as
  `memory_search`. Write literal values in backticks only when the model
  must type them.
- Describe each parameter in one or two sentences. Give the unit, the
  source of any required identifier and the effect of omitting optional
  values. Declare supported choices and bounds in the schema.
- Keep copy precise and short. Say each fact once, in the place the model
  needs it.
- Leave out implementation vocabulary: receipts, recovery, captures,
  digests, Frame, Runtime internals, vendor names, and byte budgets the
  model cannot act on. Say what the model should do instead.
- Register a Tool that changes nothing outside as a query and any other as a
  command: `pluginsdk.NewQueryTool` and `pluginsdk.NewCommandTool` in Go,
  `queryTool` and `commandTool` in TypeScript. A command needs receipts. A query
  can be stopped at any time, and scripts may call it.
- Spell Tool arguments and result keys in snake_case, as built-in tools do,
  and use those names in descriptions. Published contracts keep camelCase:
  the Go constructors project the wire types; TypeScript backends rename keys
  at the Tool handler. A payload
  the model writes verbatim, such as the document in `content`, keeps
  its own vocabulary.
- Write model-facing Tool descriptions at Tool registration. A method
  contract description serves human and plugin callers.

## Publishing plugin contracts

An existing consumer owns its exact descriptor. Bind the published contract
from the author implementation. Skills binds the [public SDK contract](../sdk/go/plugin/skillprovider/contract.go).
Relocating an implementation never advances the consumer's contract identity.

For an owned Go descriptor, run `make generate` from the root. It runs the
canonical `contractgen/` before downstream projections. Go definition names
are part of a method's schema identity, so moving those definitions changes the
published descriptor. Regenerate the resource, implementations, and consumers
together.

A managed publisher defines `contracts/<name>.json` or
`contracts/<name>.ts` for its `<name>.generated.json`. A TypeScript descriptor
is the default export. Each descriptor owns its projection path. A Tool-only
backend needs no capability descriptor. See the
[Go plugin SDK](../sdk/go/plugin/README.md) and
[TypeScript backend SDK](../sdk/typescript/backend/README.md).

The generated descriptor in the selected package governs the current
operation, including scope, composition, ordering and optional participation
at an extension point. A missing extension point creates no implicit binding.
Inspect `plugins.contract` with the exact source. Its callable flag reflects
live admission for that caller. Respect the advertised serialized input,
result and stream budgets. Count UTF-8 JSON bytes, including escapes and
string quotes. The result budget covers a success value or the JSON string
of a refusal message. Runtime accounts for the bounded refusal code, the
process and RPC envelopes, and the backend's retained reply on lookup. An operation can be described while
unavailable for dispatch.

Declare `snapshotStreams` on a capability only for streaming queries whose
new subscription begins with a complete current snapshot. Method names are
unique and part of the capability identity. Every other stream reports
`resume: "none"`. Never resubmit a command to reconstruct a stream.

A backend keeps the [receipts](../sdk/go/plugin/README.md#outcomes-and-receipts)
of its commands in its own database, also across updates. Runtime asks the
installation how a command ended whose answer was lost. A disabled backend
answers after it is enabled again. Rebuild plugins and author kits with the
matching SDK and use a fresh home when the protocol changes.

When regenerating the distribution, rebuild filewatch and schedules against
captured workspace IDs. Paths remain useful for presentation and selection.
Rebuild guardrails, knowledgebase, modelrouter and providers together when the
shared model input, tool result or response types change. Plans carries the
step identities through updates and reads. Usage reports consumes its current
versioned descriptor. A release digest identifies the packaged bytes.
A role or ordered member accepts the contribution contract digest. Rebuilding
the package with an unchanged contract preserves that choice. A changed
contract requires a new explicit choice, even if the operation count stays
the same. Old receipts keep their captured source.

## Shared page resources

Components compile against the same shared exports as Web. The
[component SDK](../sdk/typescript/component/README.md) defines placements,
captured targets, and component lifetime. The package declaration selects the
entry. Each release build compiles `component/component.tsx` and validates its
exports before publishing the ESM and its graph. Rebuild and select the matching
release to exercise new component code.

## Installed settings

A `settingsPane` is part of the installed release. The host supplies navigation,
view lifetime and the captured target. The component owns its local draft and
uses public operations for accepted values. A removed or disabled package
withdraws its controls.

## Terminal views

A `terminalViews` list declares a query `method`, `rows`, row `key` and
`columns`. Optional `summary` reads the accepted result. Field paths are RFC 6901 JSON Pointers into objects. For example,
`/rows` selects the row array and `/latestRun/firedAt` selects a nested field.
Use `~1` for a slash, `~0` for a tilde and `/` for an empty member name.
Input keys, paging positions, column fields and row bindings all use that
syntax. Each input binds a distinct property. An ancestor and its descendant
cannot both be bound.

The terminal lays rows out as a table named by `key`, leaves out columns
without a value, and writes one record per row when the columns do not fit.
Point a column at a whole failure, an object with a `code`, and the terminal
says in words what went wrong. Declare the columns people compare. A row action
needs a unique `key`.

A view with a `contribution` can declare pagination and actions. Bind each
argument through a literal `value`, captured `row`, client `context`
(`workspace`, `workspaceId` or `timeZone`) or `form` field. Runtime checks the method,
binding paths, defaults and required fields against the admitted schema.
A view without a contribution declares a read-only Runtime query and refresh topic.

For a Runtime locator, bind the whole object with a workspace field.
`{"form":{"title":"Workspace","workspace":true,"default":{"context":"workspace"}}}`
shows the current folder and submits its captured ID. On edit, a default
such as `{"row":"/cwd"}` displays the saved path and leaves the locator out
until the field is edited. This requires an optional input. Entering a path
asks Runtime to select the folder there, even if the text ends up unchanged.
Clearing the field chooses the default workspace.

A `hostAction` is an alternative to a list. Available actions are
`recordFeedback`, `importSession`, `exportSession`, `showContext` and
`compactSession`. The terminal owns prompt and local file interaction.
Feedback targets the exact local contribution and sends `feedback.record`. The
others use public Session commands and take no contribution.

## Contextual Session actions

A `sessionAction` component receives the selected Session's captured identity,
revision and title. The package owns its form. The canonical Session mutation
and original receipt remain with Runtime.

## Workbench locales

Declare `{tag, title, entry}` in `locales`. Use a canonical
BCP-47 language tag. The host reserves `en` for its fallback. The entry must
be a `.json` file under the Flame namespace, at most 4 MiB, containing a
nonempty flat dictionary of unique message keys and string values.

Runtime reads the selected release. Removing a catalog retains the user's
language preference.
