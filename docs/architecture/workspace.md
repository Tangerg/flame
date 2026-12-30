# Workspace ownership

Use the [repository map](../../README.md#repository) to find a feature.
[`go.work`](../../go.work) lists the Go modules. The root coordinates builds
and owns the npm lock. Modules require local siblings at `v0.0.0` and replace
them with checkout paths so `GOWORK=off` builds the same source.
[Author exports](../reference/consumers.md#current-source-author-export)
give the SDK a version and the exported project its own dependency graph.

## Dependency direction

- [Runtime](../../runtime/docs/ARCHITECTURE.md#dependency-direction) and
  [CLI](../../apps/cli/ARCHITECTURE.md) keep domain decisions independent of
  adapters. [Go boundary checks](../../tooling/check-boundaries.mjs) inspect
  module manifests and the packages selected by the Go toolchain.
- [Web](../../apps/web/ARCHITECTURE.md) composes features at the application
  root. Cross-feature imports go through the target's public directory.
  [Source checks](../../tooling/check-source-boundaries.mjs) resolve aliases,
  type imports and re-exports before TypeScript erases them.
- [Shared components](../../packages/ui/README.md#add-a-component) come in two
  levels. Complete tasks are composed of basic controls, and only those touch
  the primitives. The same source checks hold the direction and keep the
  insides of a component to the library.
- [Desktop](../../apps/desktop/README.md) stages the built Web bundle in
  `assets/web`. Native packaging inputs live in `apps/desktop/build`.
- [Plugins](../../plugins/README.md#package-layout) compile against the SDK.
  Runtime exercises assembled packages through published contracts.
  First-party implementation packages stay private to their module.

## Contract generation

| Change | Edit here | Derived artifacts |
| --- | --- | --- |
| Runtime operation, capability or failure policy | [Delivery registry](../../runtime/internal/delivery) | Local and remote Go methods, TypeScript client, schemas and references |
| Wire values, presence rules or closed vocabulary | [Go protocol](../../sdk/go/protocol) | Strict decoders, schemas and client types |
| Product contribution and point contracts | [Plugin SDK](../../sdk/go/plugin/contract) and the [publisher](../../plugins/README.md#publishing-plugin-contracts) | Frame descriptors, schemas and caller types |

Frame supplies portable method identity, exact JSON, execution and release
integrity. Flame supplies product policy and admission. Run
[`make generate`](../../DEVELOPMENT.md) from the root after changing a
contract. Ship Runtime, its companions and plugins from the same graph.
