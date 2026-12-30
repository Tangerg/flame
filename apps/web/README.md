# Shared Web product

Flame uses one React application in browsers and in the [Wails desktop host](../desktop/README.md).
The [Web architecture](ARCHITECTURE.md) maps feature owners, public boundaries,
connection lifetimes, and client state. Runtime provides durable state through
the [TypeScript client](../../sdk/typescript/client/README.md).

## Develop

Run from the repository root.

```sh
make setup
make dev-web
```

Use `make dev-desktop` to run the native host. Root npm workspaces share one
install and lock. `make generate` refreshes generated source. `make stage-web`
builds the production Web distribution and stages it for the Desktop host.
See the [development workflow](../../DEVELOPMENT.md) for toolchain versions.

## Connect to Runtime

Follow the [repository setup](../../README.md#connect-to-a-runtime) to start
Runtime and connect a local client. To connect a remote Runtime, use **Trust
and connect** in Connection settings. Enter its HTTPS URL, name, and access
token. Use the same registered Runtime ID when connecting another device.
The client saves the selected address and registration together. Enter the
token again after restarting or switching away. The HTTP connection verifies
that each request reaches the registered store.

A failed workspace observation leaves session observation intact. The shared
catalog watch reconnects without the failed path and refreshes projections
that may have changed during the interruption.

Session observation can resume after a Runtime restart while installed
components still require a new document. Frame revalidates the original
executions against their authority. If it returns `cleanupOnly`, the window
keeps the transcript and has to load again to open a new Realm. The old Realm
can finish cleanup but cannot originate new component work. A window without
focus reloads itself once its drafts are saved, no dialog or filled field is
open and no typed token would be lost. In every other case it offers
**Reload window**. A conversation opens where its reader left it.

The composer and submission path select a single input action from the observed
Session. They use the current root's steer condition or the Session's start
condition. Waiting roots accept answers through the request set. A blocked
action preserves the draft and can display Runtime's reason even while idle.

A controlled reload waits for the original document to seal access and
deliver Frame exit proofs. On an external reload or tab close the client
starts retirement at page exit, but the browser can terminate the document
before it finishes. `plugins.retention` still lists outstanding obligations.
A later login cannot release them on behalf of the previous document.

## Plugin updates

The package menu can pin an installation or follow its bundled release on
the next Runtime startup. Only manual installations can track a catalog for
review. Provider settings show the persisted choice even when the provider
is missing, disabled or incompatible. Message actions match the resolved
source for the current role. A release change refreshes the catalog and
retires the old component context.

## Approval modes

The composer shows the current session's effective permissions. Its menu
and **Default approval mode** in Settings change the default for all clients.
Auto-review sends eligible tool arguments to the utility model. YOLO allows
ordinary calls without a model review. If the Runtime restricts a session to
read-only access, changing the default preserves that restriction. Review
a proposed plan in the conversation.

## Build and serve

[The Component SDK runtime profile](../../sdk/typescript/component/runtime-profile.json)
sets the browser targets for Web, the Lab, and installed components.
The native app also requires the WebKit capabilities listed in the
[Desktop guide](../desktop/README.md). The [Web bootstrap](src/bootstrap.ts)
checks those capabilities before loading React and reports an upgrade or
module-load failure on the startup page.

[The HTML template](index.template.html) defines the startup document.
[Presentation generation](../../tooling/presentation.mjs) projects the product
identity and mark, appearance, native packaging values, and localized startup
copy. Edit their owners and run `make generate`.

[The Web policy](webPolicy.mjs) defines document security headers.
[The artifact build](webArtifacts.vite.mjs) records the policy with a complete
inventory of the published files and their final digests. Runtime and Wails
serve that distribution through
[`local-runtime/webassets`](../../packages/local-runtime/webassets).
Each main HTML response pairs a fresh script nonce with its CSP, prevents
embedding, and uses `no-store`. Immutable assets require a build-owned
fingerprint and verified bytes. Lab previews declare same-origin embedding.

The build emits `.vite/flame-artifact-graph.json` from the final HTML, chunks,
and declared entry points. The bundle check uses it to measure the startup
closure and additional lazy assets. Web, Lab, and Vitest select the shared UI's
`stylex` export so the same transform compiles application and shared styles.

## Verify

```sh
npm run check --workspace @flame/web
npm run lab --workspace @flame/web
```

The Web gate typechecks the app and runs published contract validation,
Runtime HTTP integration, locale and generated-resource checks, and the
production bundle checks. The HTTP suite starts disposable Runtime, runner,
and plugin processes against a scripted provider without live credentials.
Cross-product distribution tests live in [tooling](../../tooling/integration).

Use the [UI Lab](lab/README.md) for rendered fixtures and the [native
review](lab/README.md#native-review) for native interaction acceptance. Follow the
[design specification](DESIGN.md) for layout and shared visual decisions.
Run `make check-native` for macOS packaging verification.

Installed components use the [Component SDK](../../sdk/typescript/component/README.md).
Rebuild their published resources after editing component sources. Verify the
selected release when testing an installed component.

To profile preview batches locally, set `performance.mark("flame.session")`
before opening the Session watch. `flame.session.batch` measures the time
from the first accepted chunk in each batch to projection.
`flame.session.preview` covers pruning and publishing that batch to the
store. Neither interval includes React paint.

For a local loading profile, set `performance.mark("flame.components")`
in the document before opening the component. Inspect the
`flame.component.*` measures in the browser Performance panel.
`connect` covers the Realm connection. `acquire` includes the Frame
`queue`, Host admission (`admit`) and the local Use. These spans can
overlap component setup. `module` covers Frame evaluation, including
`asset` lookup and the integrity-checked `read`. `delegate` ends when the
scoped client is ready. `draw` ends at the component root's first layout
effect. That commit can still show a placeholder. Use a fresh document
for a cold measurement. Clear the mark to stop tracing new mounts.
The trace stays local and carries no source identifiers or component input.
