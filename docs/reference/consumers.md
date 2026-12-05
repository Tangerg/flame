# Public consumers

| Consumer                   | Entry                                                                |
| -------------------------- | -------------------------------------------------------------------- |
| Generic Go plugin host     | `github.com/Tangerg/frame/sdk/go`                                    |
| Flame Go MCP author        | `github.com/Tangerg/flame/sdk/go/plugin/mcp`                          |
| Flame TypeScript backend   | `@flame/backend-sdk/mcp`                                             |
| Generic browser host       | `@frame/sdk/browser`, `@frame/sdk/react`                             |
| Generic TypeScript values  | `@frame/sdk`, `@frame/sdk/json`                                      |
| Local Go host              | `github.com/Tangerg/flame/runtime`                                   |
| Remote Go client           | `github.com/Tangerg/flame/sdk/go/client` (package `client`)           |
| Go backend author          | `github.com/Tangerg/flame/sdk/go/plugin`                              |
| TypeScript backend author  | `@flame/backend-sdk`                                                 |
| Memory role implementation | `github.com/Tangerg/flame/sdk/go/plugin/memory`                       |
| Shared wire/options        | `github.com/Tangerg/flame/sdk/go/protocol`                            |
| TypeScript Runtime client  | `@flame/runtime-client`                                              |
| Installed React component  | `@flame/component-sdk`                                               |
| Shared controls and glyphs | `@flame/ui`, `@flame/icons/react`                                    |

Runtime Protocol `2026-12-05.2` uses the Frame 0.9 browser control protocol and returns recent Items in `sessions.snapshot`.
MCP server requests and responses carry `handshakeSeconds` as a whole number. Zero clears the handshake deadline. Omit the field on update to preserve the current timeout.
Go consumers use `runoutcome.Kind` for terminal Run records, portable artifacts and Goal evidence. The `flame.goal-workflow.v2` capability publishes the same outcome vocabulary and the pause reasons defined by `goalworkflow`.
Pass a returned `beforeItems` cursor to `items.list` with the same Session scope
and descending order to read earlier Items. Both reads accept `itemByteLimit`.
Item pages include the full Run references they need. Browse the complete Run
catalog with `runs.list`.
To subscribe with a snapshot, send `snapshot: {}` or an object containing that
limit. Omit the field to subscribe without one. Update SDK callers together
with Runtime. User messages carry `inputOrigin` and an ordered `input` array of
`InputBlock` values. Run start, steer, resume, and rollback use the same blocks.
Agent messages carry `content`, whose text may include model citations. Session
Artifact v35 uses the same fields. Start with a fresh Runtime data directory.

## First-party clients and SDK releases

The CLI uses the Go SDK client. Browser and Desktop use the same Web bundle and
`@flame/runtime-client`. The native Desktop host starts or connects to Runtime
and supplies platform services. Runtime's operation registry and the SDK wire
types generate the Go and TypeScript clients for the same Runtime Protocol.

Tag a reviewed Go SDK revision `sdk/go/vX.Y.Z`. Consumers use
`go get github.com/Tangerg/flame/sdk/go/client@vX.Y.Z` and import the public packages
from that module. For TypeScript, pack the workspaces under `sdk/typescript`
by their npm names with `npm pack --workspace <name>`. The current author export
ships the resulting tarballs and the lock for their dependencies, including
the shared UI and icons for component authors. See the independent export below.

Rebuild Runtime and plugins from the same SDK revision. Moving the Go types
changes definition names and Frame method identities in regenerated plugin
contracts. Install the rebuilt plugin releases in a fresh development product
root with `flame-frame.db`. Preserve the previous deployment and its data
together to recover unresolved work.

The TypeScript client explicitly exports its main client API, `wire`, `methods`,
`validation`, `testing` and `testing/samples/*`. Internal implementation paths are
not package APIs. `npm pack` is exercised by independent
author projects. Exact JSON values are owned by `@frame/sdk/json`; clients import it
directly. Raw JSON sample copies are generated from Runtime-owned bytes.

## Current-source author export

Freeze a reviewed commit after selecting a fresh candidate version in dependent
manifests. `tooling/moduleproxy` uses official `x/mod/zip` rules to publish immutable
`.mod`, `.info` and `.zip` artifacts. Every module is archived from its own immutable source directory; root coordination
files are not shipped inside the public SDK. Candidate versions cannot
be reused for changed source, and any release tag must identify that frozen source.
`make setup` populates the task-local file proxy from the checked-out commit.
For each first-party version required by a workspace or frozen dependency, record
its module directory tree ID and UTC publication time in `module-candidates.json`.
Obtain the ID with `git rev-parse <commit>:<module-directory>`. The file proxy
builds from that exact tree and checks existing bytes and metadata on republication.
Keep the pins reachable from this revision's manifests. To reproduce an earlier
export, check out its coordination commit and use the tooling and pins from it.
The discovery list exposes tagged versions in their original spelling. A pinned
pseudo-version resolves through its exact artifact path.
Each open discovery file retains the complete list published when it was opened.
Publishers serialize each module's discovery scan and list replacement.

```sh
node tooling/plugins/build-author-kit.mjs \
  --plugin memory --module-path example.com/author/memory \
  --output /absolute/new/memory-author --revision HEAD
node tooling/plugins/build-author-kit.mjs \
  --plugin usagereports --output /absolute/new/typescript-author --revision HEAD
```

The destination must be new. The current checkout must match the selected
commit for the export inputs. The exporter reads plugin declarations, source,
shipped build scripts, and the Node selection directly from that commit.

Use an author's own module namespace; the Flame first-party prefix overlaps the
maintained module namespace and is rejected. Only that author's backend imports/generation identity
are rewritten. Public consumer contracts retain their publisher's namespace and
exact schemas. Its Go manifest declares actual generator tools and includes their
vendor dependencies. The standard SDK module retains its identity and manifest.
Go author exports start from `plugins/go.mod` and `plugins/go.sum` in the same
frozen commit as their source. `go mod tidy` keeps the dependencies used by the
exported plugin and its declared tools. The author uses the same
`backend/component/package` layout and explicit builder.
Contract-definition tools stay with the publisher. Memory author exports bind the
public `sdk/go/plugin/memory` contract, including after regeneration, and
can be selected by the unchanged host consumer. Source relocation is not a new
capability identity. Build scripts convert file URLs with Node's `fileURLToPath`;
author directories may contain spaces, Unicode and URL-reserved characters.

`--offline` resolves Go artifacts from the prepared file proxy and verified Go
cache with `GONOPROXY=none`, local toolchain and candidate-only `GONOSUMDB`. Missing
materials fail. `make check-author` additionally denies external network and checkout
reads, empties build/module caches and runs test/generate/build using vendor.
The Providers author check compares exported Go dependency versions with the
frozen plugins module and exercises the backend over loopback.
Go tests may use loopback HTTP for SDK callback fixtures. A sandbox probe verifies
that local callbacks work while external connections and checkout reads stay denied;
generation, builds and managed JavaScript checks retain the complete network denial.
Only that isolated verified-vendor phase disables checksum database requests.
The Go toolchain must already be installed; it is not vendored.
TypeScript-only exports have no Go module or DTO source prerequisite. They include
the host-specific prebuilt `flame-sdk` contract generator and Runtime's
`pluginpack` release builder. Exported test files determine whether the project
includes a test script and its Node companion. The generated JavaScript ZIP
remains portable. The independent check denies Go execution through the author
PATH as well as network and checkout reads while regenerating, checking, testing
and packaging that project.
The generator uses the Go SDK selected by the frozen plugins manifest. The
release builder uses the Runtime selected by the frozen tooling manifest. Each
executable builds against its selected module's dependency graph and committed
checksums. The binary records the selected module version.
The release builder publishes the final ZIP name once all bytes have been
written. Use a new archive path on a volume that supports hard links.
The check includes a Memory author directory with spaces and Unicode, then installs
the independent release ZIP, selects its exact Memory role, invokes it and verifies
its original private command outcome after Runtime/backend restart.

JS author projects consume real packed SDK/UI/icons archives, their own manifest
and lock, and are checked outside the workspace. The initial lock projects external
selections from the frozen root lock and replaces workspace links with packed
artifacts. npm prunes unused dependencies during installation, so export works
with the tarball cache populated by a clean root `npm ci`, without relying on
registry metadata from earlier installs. `make check-author` reinstalls from the
exported lock and checks types and builds while network and checkout reads are
denied. Independent installation still requires ordinary dependency availability;
this does not claim all JS transitive or platform dependencies are included for a
fully offline install.
