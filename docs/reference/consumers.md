# Public consumers

| Consumer                   | Entry                                                                |
| -------------------------- | -------------------------------------------------------------------- |
| Generic Go plugin host     | `github.com/Tangerg/frame/sdk/go`                                    |
| Generic browser host       | `@frame/sdk/browser`, `@frame/sdk/react`                             |
| Generic TypeScript values  | `@frame/sdk`, `@frame/sdk/json`                                      |
| Local Go host              | `github.com/Tangerg/flame/runtime`                                   |
| Remote Go client           | `github.com/Tangerg/flame/sdk/go/client` (package `client`)           |
| Go backend author          | `github.com/Tangerg/flame/sdk/go/plugin`, `.../plugin/backend`         |
| TypeScript backend author  | `@flame/backend-sdk`                                                 |
| Plugin build tools         | `@flame/plugin-build/backend`, `@flame/plugin-build/component`         |
| Shared wire/options        | `github.com/Tangerg/flame/sdk/go/protocol`                            |
| TypeScript Runtime client  | `@flame/runtime-client`                                              |
| Installed React component  | `@flame/component-sdk`                                               |
| Shared controls and glyphs | `@flame/ui`, `@flame/icons/react`                                    |

Use [Runtime's operation guide](../../runtime/README.md#public-surfaces) for
discovery, request contracts, history pagination, and command recovery. The
versioned schemas define the current protocol and artifact fields.

## First-party clients and SDK releases

The [CLI](../../apps/cli/README.md) uses the Go client. Browser and Desktop
share the [Web client](../../apps/web/README.md) and TypeScript SDK.
[Frame](../decisions/installed-backends-on-frame.md) supplies method identity
and exact JSON. Import `@frame/sdk/json` directly for exact values.

- Tag the reviewed SDK commit `sdk/go/vX.Y.Z`. Consumers install
  `go get github.com/Tangerg/flame/sdk/go/client@vX.Y.Z`.
- Pack TypeScript workspaces by npm name with `npm pack --workspace <name>`.
  Use the package's declared exports. The [client manifest](../../sdk/typescript/client/package.json)
  lists supported entry points.
- Install [plugin build tools](../../sdk/typescript/build/README.md) as a
  development dependency. Each builder uses the target in its installed SDK.

Rebuild Runtime and plugins together when changing types used in generated
contracts. A changed Go definition name can change a Frame method identity.
Use the [development data policy](../../DEVELOPMENT.md#pre-release-data-policy)
when replacing an incompatible distribution.

## Current-source author export

Follow the [author commands](../../plugins/README.md#independent-author-projects-and-release-packages)
to create a project in a new absolute directory. The
[exporter](../../tooling/plugins/build-author-kit.mjs) freezes one revision
(`--revision HEAD` by default). Checkout inputs must match that commit.

| Kit | What travels with it |
| --- | --- |
| Go | The author's module, generator tools, vendor tree and SDK dependency at the commit's pseudo-version |
| TypeScript | The compiler, SDK and UI packages as needed, a project lock and host binaries for `flame-sdk` and `pluginpack` |

Projects with npm scripts inherit the frozen revision's Node and npm requirements
in `package.json` under `devEngines`.

The release plan identifies the backend and component sources. Those sources
and the declared TypeScript contracts remain production entry points even
when tests import them. The exporter puts packages used only by tests and
their helpers in `devDependencies`.

Use a Go module path outside the Flame namespace. The exporter rewrites the
author's imports and leaves public contract identities intact. The
[module proxy](../../tooling/moduleproxy) packages `sdk/go` from the frozen
commit. Install the Go toolchain separately. TypeScript-only kits can build
without Go. Their development tools are host-specific and the resulting
JavaScript ZIP is portable.

`--offline` requires prepared dependency caches. A new npm installation
still needs access to its locked dependencies. Publish archives outside the
input tree at a new path on a volume that supports hard links.

[`make check-author`](../../tooling/check-author.mjs) exercises the exported
projects without checkout or external network access. Go tests can use
loopback for callbacks. Verification includes running an independently built
Memory and recovering its original receipt after restart.
