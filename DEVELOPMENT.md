# Flame development workflow

Repository rules live in [`AGENTS.md`](AGENTS.md), design rationale in [`DESIGN_PHILOSOPHY.md`](DESIGN_PHILOSOPHY.md), and the structural method in [`REFACTORING.md`](REFACTORING.md). Module-specific boundaries live in [`apps/cli/ARCHITECTURE.md`](apps/cli/ARCHITECTURE.md), [`runtime/docs/ARCHITECTURE.md`](runtime/docs/ARCHITECTURE.md), and [`apps/web/ARCHITECTURE.md`](apps/web/ARCHITECTURE.md).

## Active boundary

The task defines the active boundary. A Runtime/CLI-only task does not authorize Desktop edits. Repository-wide ownership or directory work includes the requested modules and every affected in-repository consumer of a replaced contract; preserve unrelated product work.

Breaking changes are authorized. Migrate all in-scope consumers and leave one current shape.

## Workflow

1. Inspect `git status` before each batch.
2. Trace the real call path and identify the semantic owner.
3. Search source, dynamic entrypoints, storage, protocol catalogs, generated artifacts, tests, and docs.
4. Run a focused baseline.
5. Repair one ownership boundary and remove the obsolete contract completely.
6. Search again for retired names and paths.
7. Run focused checks, then proportionate module checks.
8. Inspect the full diff, stage explicit paths only, and commit and push the verified batch before starting another risky batch.

Reference repositories provide evidence, not layouts to copy:

| Reference                                   | Useful evidence                                                                                         |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------- |
| `/Users/tangerg/Desktop/scope`              | Framework and provider ownership, released contracts, strict construction, and public Go API discipline |
| `/Users/tangerg/Desktop/study/codex-server` | Protocol lifecycle, interruption, steering, compaction bounds, recovery, and integration-test evidence  |
| `/Users/tangerg/Desktop/grok-build`         | Terminal hierarchy, interaction feedback, streaming stability, and presentation density                 |
| `/Users/tangerg/Desktop/opencode`           | Provider discovery, exact identity, credential precedence, endpoint policy, and request lowering        |

Reference code is read-only evidence. Do not copy its directory tree, private protocol, compatibility burden, or framework abstractions into Flame without a Flame-owned requirement.

Keep unresolved upstream issues that affect Flame in the [open issue list](docs/audit/upstream-issues.md). Include the affected contract and the condition for removal. Use the upstream issue or Git history for resolved cases.

## Dependency discipline

Use released Scope modules and provider libraries. Do not copy their implementations into Flame, add a local `replace`, or preserve a removed Scope API behind a compatibility wrapper. Upgrade the direct module graph first, migrate every breaking contract in the owning batch, run `go mod tidy`, and inspect the selected transitive graph instead of pinning indirect versions without evidence.

An optional provider capability remains separate from the ordinary chat contract. Advertise it only when the concrete provider implements the exact behavior; do not approximate a missing capability in a generic Flame layer.

## Verification and toolchains

Use the Go version declared in `go.work` and the Node and npm versions
accepted by the root `devEngines`; npm refuses to run anything under older ones.
With nvm, `nvm install` in the repository and then `npm install --global npm@12.2.3`
bring both. CI [installs](.github/actions/toolchain/action.yml)
the Node release that distributions carry and one pinned npm. Desktop uses the exact
Wails v3 version selected in its module; macOS
is the supported native verification and distribution platform.

Run from the repository root:

| Command                                 | Responsibility                                                                                                                        |
| --------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `make setup`                            | Check the toolchain, prepare the Node archive for offline staging, install Go and npm dependencies and shared assets                  |
| `make generate`                         | Invoke SDK, publisher, Host, consumer and Native generators in dependency order                                                       |
| `make check`                            | Generated artifact consistency, independent Go member builds and product/distribution tests                                           |
| `make check-native`                     | Verify the signed macOS package and test/build Desktop                                                                               |
| `make check-author`                     | Export independent author namespaces, pack JS dependencies and verify Go vendor execution without external network or checkout access |
| `make dev-web` / `make dev-desktop`     | Browser/native development of the same Web product                                                                                    |
| `make build-runtime` / `make build-cli` | Headless executable and companion plugin distribution                                                                                 |
| `make dev-cli`                          | Open the built CLI, starting the built Runtime for that session when none serves the local endpoint                                   |
| `make package-desktop`                  | Complete Web staging and Wails/native packaging                                                                                       |

The coordinator discovers Go members from `go.work` and npm members from root
`workspaces`. Native requirements classify the Desktop member explicitly; a
non-native check runs only its pure `cmd/bridgegen` and `internal/bridge` packages;
full native verification still requires macOS. CI runs clean workspace
installation and checks on Apple Silicon and Intel macOS and on Linux, plus the
macOS native job. A failed check does not stop the others; `make check` ends with
the list of failures. Deliverables uses the pinned macOS LibreOfficeKit installation
described in [its execution guide](plugins/deliverables/README.md#macos-office-installation).
Backend test files run serially: their native processes must not compete with
other files for the CPU and memory needed by lifecycle deadlines.
Verification targets use `/tmp` as their temporary root so Runtime fixture
sockets fit the platform's Unix address limit.
Author generation, typechecking, builds and packaging deny checkout reads and
external networking. The verifier stages the pinned Node executable outside the
checkout for those commands. On macOS the deliverables backend suite runs
outside that enclosing sandbox because Seatbelt refuses a different nested
profile. Its real process tests verify the production per-invocation file,
network and fork denials, memory enforcement and refusal under an incompatible
inherited profile.
Each Go member runs test/build with `GOWORK=off` and read-only manifests, so
workspace substitution cannot hide missing dependencies. Package tests run
serially; process-backed fixtures own their compiler and backend concurrency,
and terminal output checks retain the library's delivery deadlines.
In-repo modules replace
each other with their checkout directories, so that check builds the same
source as the workspace. Author exports version the SDK from the exported
commit as described in the [consumer reference](docs/reference/consumers.md).
The Runtime distribution carries the Node companion, first-party plugins, native helpers and Web assets. The CLI distribution contains the standalone client. Their distributions and the signed Desktop app are
each assembled in a staging directory before publication.

Owner checks can be run directly, for example `go test ./runtime/...` or
`npm run typecheck --workspace @flame/web`. Use `npm ci` only at the root, then
`make setup`/`make generate` for prerequisites. Do not create package-local
locks or install graphs. `make check-generated` seeds a stale RPC revision, Go wire enums,
validators, client methods, backend descriptors and sample versions in a disposable copy. It
reruns generation and checks for added, deleted and changed outputs.

Only edit hand-authored sources. Registry-owned Go methods and metadata,
Runtime wire/schema/methods, SDK sample copies and plugin contracts are generated
projections. Component ESM is a build product: each release build compiles it from
source, and `npm run lab` compiles the copies the UI lab imports. Runtime owns the raw canonical JSON
samples in `runtime/contract/samples`.
The Runtime contract generator computes the sole accepted RPC revision from
the unversioned wire schema, method and event catalog, OpenRPC document and
HTTP contract. A change to a behavioral promise without a schema change must
be expressed in its system invariant. Regenerate the Go and TypeScript SDKs,
samples, and discovery metadata together. Never assign a revision by hand.
SDK generation binds closed wire enums to their typed Go constants first.
The build runs the compiled Runtime contract generator in a scratch directory
with Go module lookup disabled. It derives each Frame import descriptor from
the registered Runtime method signatures. Go backends admit these descriptors
directly. The compiled backend SDK projects the same contracts for Node.

Run `go mod tidy` for dependency changes and inspect every manifest/checksum
diff. Run `git diff --check`. Do not change global Go/npm configuration.

Use targeted race tests only for changed concurrent ownership. Use real PTY tests for terminal mode, input decoding, resize, focus, or restoration.

Use the [UI lab](apps/web/lab/README.md) to inspect components and interactions.
The [Runtime HTTP suite](apps/web/tests/integration/runtime-http) builds one distribution.
Each fixture starts an isolated Runtime and lists the packages it needs. Use
`packages: []` for core behavior and `packages: "all"` to test the shipped preset.
Set `FLAME_WORKSPACE_CONSOLE_TEST_CHROME` to a local Chrome executable to include
the console's real browser session against a local page.

Follow the [project test rules](PROJECT_RULES.md#tests) when adding, reviewing, or removing coverage.

`runtime/config/config.yaml` may be loaded through production configuration for an explicitly requested bounded live DeepSeek check. Use the production bootstrap and public binding or protocol, cover both success and provider-error paths, and never print or copy its credential. A scheduled build-cache cleanup is not a product failure; rebuild and continue without investigating it.

Commits and tests are the progress record. Do not add temporary audit reports, completed-plan documents, capability ledgers, or generated inventories to the repository.

## Pre-release data policy

Breaking pre-release storage changes replace the schema and all in-scope consumers in
one batch. Runtime refuses an incompatible data directory; opening it does not convert
installation declarations, tool policy, OAuth grants or waiting checkpoints. Use a fresh
data directory and retain the old directory separately. Do not add compatibility readers,
dual persistence, implicit migration or fallback decoding to make old state appear valid.
Completed historical content remains readable when its current owner can decode it.
