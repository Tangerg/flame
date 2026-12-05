# Workspace ownership

The repository root coordinates `go.work` and npm workspaces. It is not a Go
module. Each maintained Go module has an independent compilation and dependency
boundary; packages within one module follow cohesive ownership rather than a
module-per-directory rule.

| Module directory                   | Responsibility                                                  |
| ---------------------------------- | --------------------------------------------------------------- |
| `packages/go-sdk`                  | Flame values, protocol, client and product-specific author APIs |
| `packages/local-runtime`           | Runtime process and companion distribution contracts            |
| `plugins`                          | First-party plugin implementations and publisher contracts      |
| `runtime`                          | Product domain, application, adapters and delivery              |
| `apps/cli`                         | Workbench and CLI/terminal delivery over the public protocol    |
| `apps/desktop`                     | Native host, pure bridge DTOs and source generator              |
| `tooling`                          | Repository coordination, API inventory and cross-product tests  |
| `examples/plugins/reviews/backend` | Independent author namespace                                    |

`tooling/check-boundaries.mjs` owns the allowed dependencies between these
modules. It checks them against each member's Go manifest. Domain and
Application imports in Runtime and CLI are checked against their inward
dependency rules using the packages selected by the Go toolchain.

Root npm workspaces own one lock. Exported author projects select their own
dependencies and locks. `sdk/typescript` keeps the Runtime client and the
component and backend authoring packages together. Each package has independent
exports and installs by its npm name. `module-candidates.json` maps an already
selected module version to immutable source; each dependent `go.mod` alone
selects its version.
The coordinator freezes its own source and recursively reads dependencies from
those pinned module commits, then writes standard Go module artifacts. It never
uses a mutable checkout to replace a published candidate.

A Flame distribution builds its CLI, standalone Runtime, Desktop companions and
first-party plugins against the same go.work graph. Independent consumers and
the independent-module checks use the immutable versions in their go.mod files.

Runtime owns durable product behavior. `runtime/internal/delivery` registers each
operation's name, Go name, shape, kind, capability and failure policy once.
`runtime/cmd/contractgen` projects that registry into local/remote Go methods,
remote metadata, protocol schemas, TypeScript and references. Local and remote
calls enter the same server delivery semantics. The remote client never imports
the host, Domain, Application, adapters, bootstrap or server transport.

`packages/go-sdk/protocol` owns wire shapes, strict request/response admission, call
options, shared problem vocabulary and strict RPC envelope admission. Native
JSON-RPC message types retain their released upstream owner; server request
metadata and handlers remain private.
`packages/go-sdk/identity` owns lexical declaration IDs and pure digest encoding. Backend SDKs, ordinary SDK tests and author commands consume these public
mechanisms without importing Runtime. SDK enum declarations carry closed-vocabulary
markers; the Host generator resolves their typed constants. Derived runtime-event
sets remain projections of their existing descriptor owners. Runtime's schema and TypeScript projections remain in its own contract generator;
`protocol.WireFields` and `DecodeWire` describe the same DTO field ownership, required
presence, timestamp and measurement rules. Opaque numbers use Frame's exact JSON codec.

Frame is an external dependency, pinned in Go and npm manifests. `frame`
and `frame/value` own portable schema admission, method identity and exact JSON;
the root owns Host and lifetimes. Browser, SQLite, process, runner and distribution
remain the framework's execution/storage owners. Flame's `plugin/contract` owns
product composition, scope and point declarations. `plugin/mcp` binds Flame's
business metadata, setup, streams and receipt vocabulary to the native MCP SDK;
its Go protocol generator emits the TypeScript transport constants. These bindings
use Frame methods and invocations rather than a second schema or session engine.
`flame-sdk feature` projects the product envelope through Frame's public
`portable/contractgen.Generate` API. Frame source and its toolchain are not vendored
into this workspace.
The Host command walks the operation registry. `tooling/goapi` reads the exported
Go declarations from the active workspace and writes the public API catalog.
Runtime production and ordinary testsupport never
import first-party implementation packages. Product integration uses public
bindings; private adapter/bootstrapping contract tests remain adjacent to the
boundary they exercise.

Web `app` composes product policy, `platform` supplies Browser/Wails effects,
`features` owns actual user capabilities and Frame supplies generic registration, lifetimes and React hosting.
The consumer adapters never import product features to select providers. Business point declarations, types and selectors live at the feature's
real public source. Connection owns endpoint/client/journal/generation retirement;
app injects product request metadata. Plugins owns installed component leases,
module evaluation and contribution retirement independently of Settings mounts.
Agent adapters retain wire-rich drivers and original opening retry handles;
Application/public views carry neutral input, receipt, key and display facts.

Settings composes public feature controls while features contribute Settings
panes. These are distinct modules and contracts in the same owner directories.
Cross-feature imports go through the owning feature's public modules. Review
cycles and dependency direction at the module level, including type imports
and re-exports. `tooling/check-source-imports.mjs` checks authored JavaScript and
TypeScript across product, lab, SDK, author and build sources before type erasure.
Rolldown resolves literal imports with the Web path aliases and StyleX source
export conditions. Imports between features must resolve to the target feature’s public directory.
The app composition root wires the concrete feature implementations. Test fixtures
and packaged distributions have separate checks. Agent public types expose neutral facts. Installed component
build checks verify their published modules and resources against the host's
shared module list.

Each plugin keeps executable composition in `backend/`, private Go behavior in
its feature-local `internal/`, optional browser UI in `component/`, and distributable
resources in `package/`. Cross-product fixtures consume published contracts and
real executables; they do not import private application, persistence or transport
packages. Memory retains its canonical publisher, while independent Reviews
retains the contract its analyzer consumes.
The builder accepts explicit source/output directories. Installation consumes an
assembled package in `out/`, never a source directory. Generated ESM and contracts
have the corresponding component/backend owner. Memory, Schedules and Skills
keep query/draft/command coordination separate from presentation without adding
a second command settlement mechanism.

Web feature construction captures explicit dependencies and creates each feature's mutable state and retirement in one owner instance. Rebinding a global port
slot cannot preserve state from a previous instance because such slots do not exist.

Desktop embeds generated `assets/web`, staged from the exact Web `dist` output.
Wails tasks delegate the shared build graph to the root. Native packaging inputs
remain source under `apps/desktop/build`; icon masters and brand originals remain
source under `packages/icons/source` and `assets/brand`.
