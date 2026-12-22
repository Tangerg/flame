# Reviews example

This plugin exposes one review through a React board, the `list_reviews`,
`update_review` and `analyze_review` model Tools, a `review` Skill and typed installed calls.
They all read or update the [same backend](backend/cmd/reviews). It stores
the review and command receipts in the installation's declared `receiptDatabase`. Runtime
owns approval, Run history and dispatch. Read the backend for current status.

## Build and install

From the repository root, run `make setup` to prepare dependencies.
Choose a fresh output directory for each build. The following commands
target the current Go platform.

```sh
mkdir -p out/plugins
release="$(mktemp -d "$PWD/out/plugins/reviews.XXXXXXXX")"
cp -R examples/plugins/reviews/package/. "$release/"
node tooling/plugins/build-components.mjs --project examples/plugins/reviews --resources "$release"
mkdir -p "$release/bin"
go build -trimpath -ldflags='-s -w' -o "$release/bin/reviews" ./examples/plugins/reviews/backend/cmd/reviews
go run ./runtime/cmd/pluginpack --source "$release" --os "$(go env GOOS)" --arch "$(go env GOARCH)"
```

For a cross-build, use the Runtime host's `GOOS` and `GOARCH` for the
executable and the same target for packaging. For composition, install and
enable the [analyzer](analyzer/README.md) first.

With `release` still set to the complete directory containing `manifest.json`,
[upload and enable the release](../../../apps/cli/README.md#upload-and-enable-a-release).
To update the same installation, stage the new upload and explicitly select
its digest.

Open Reviews in the workbench or ask the Agent to list reviews and update
the returned ID at the observed revision. Approve through the Tool prompt.
The Tool takes `id`, `expected_revision` and `status` (`open` or `resolved`).
The typed operation uses `expectedRevision`. Read again after the change.

## Change a contract

1. Edit the [Go contracts](backend/contract/contracts.go), [review values](backend/contract/review.go)
   or [analyzer point](backend/contract/analyzers.go). Run `go generate ./contract`
   from `backend` to regenerate the package descriptors, references and
   TypeScript bindings for both packages.
2. Implement the method in the backend. The [declaration](package/io.github.tangerg.flame/declaration.json)
   binds `review-operations` to that server and the `Board` export.
3. In the [board](component/component.tsx), bind the generated `CAPABILITY_JSON`
   unchanged. Re-encoding exact numbers can change contract identity.
   Rebuild and install the affected packages together.

## Analyzer composition

The analyzer receives an inspected snapshot and returns findings for that ID
and revision. It has no access to Reviews' database. The board offers Analyze
when `bindings.point` returns a match for the board's installation, the
`analyzers` point and the committed `reviewStatus`. Analysis itself uses
`io.github.tangerg.flame.examples/reviews.analyzers` on `review-operations`,
an installation target and `{}` input.

A resolved review or empty optional collection yields no findings. Invalid
evidence or a missing captured provider fails the call. Reviews captures
optional dependencies at setup. Disabling an analyzer retires the dependent
instance. After changing the collection, reload Reviews and discover the
new instance before calling it.

## Mutation and recovery

| Observation | Next action |
| --- | --- |
| Malformed wire input | Correct the request. Structural rejection happens before command admission. |
| `invalidUpdate` or `revisionConflict` | The decision has a receipt. Inspect current state before submitting new intent with a fresh key. |
| `key_conflict` or `invocationConflict` | Runtime or the backend detected changed input under the original identity. Recover with the original arguments. |
| `result_unavailable` | The provider cannot supply the body for an observed decision. Check `commands.get` and refresh the review before authoring another edit. |
| Missing reply or uncertain commit | Keep the original command, binding and revision. Check for its receipt before allowing another edit. |

The backend uses the SDK's SQLite command transaction for both typed
updates and model Tools. The declared database exposes a read-only receipt
view so the host can verify a decision after disablement without launching
the package or returning its private reply. Replaying a command with a
matching receipt returns the original decision even after restart or a later edit.
`commands.get` returns the captured source and operation on the receipt.
The caller keeps the original input.
The backend's [receipt query](../../../sdk/go/plugin/receipt.go) reads the
original reply without executing the change.
The board lists each unresolved command and keeps previous data on a failed
refresh. A missing release or receipt leaves the command unresolved.

## Verification

From the repository root run the focused checks below. The example's
[Go module](backend/go.mod) selects the checkout SDK through a local
replacement. For an independent export see [public consumers](../../../docs/reference/consumers.md).

```sh
(cd examples/plugins/reviews/backend && GOWORK=off go test -mod=readonly ./...)
npm run check --workspace @flame/reviews-example
(cd runtime && GOWORK=off go test -mod=readonly -count=1 ./internal/bootstrap -run '^Test(Review|InstalledReviewsPoint|InstalledToolEntryReachesDeclaredAnalyzerDependency)')
```

The installed tests exercise approval, identity conflicts, historical receipts,
response loss, restart and analyzer lifetime. Use `make check-native` for
native Host integration.
