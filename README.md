# Flame

<p align="center"><img src="assets/brand/flame-mark.png" alt="Flame" width="144" /></p>

Flame is an agent product with a Go Runtime, a terminal CLI, and one React application for Browser and Wails. Workflow providers decide Goal transitions and author Plan versions. Runtime owns their version-checked commits, durable Session and Run history, execution, and recovery. Clients own interaction and presentation. Scope supplies the agent framework and provider libraries.

## Repository

| Path                               | Owner                                                                      |
| ---------------------------------- | -------------------------------------------------------------------------- |
| `runtime/`                         | Semantic core, HTTP delivery, local Go binding and Host contract generator |
| `apps/cli/`                        | Scriptable `flame` command and interactive terminal                        |
| `apps/web/`                        | Shared Browser/Wails product UI                                            |
| `apps/desktop/`                    | Native Wails host and macOS packaging                                      |
| `sdk/go/`                          | Flame Go contracts, remote client and product-specific plugin author APIs  |
| `sdk/typescript/client/`           | `@flame/runtime-client`, generated wire projection and client              |
| `sdk/typescript/backend/`          | `@flame/backend-sdk`, TypeScript backend authoring API                     |
| `sdk/typescript/component/`        | `@flame/component-sdk`, installed React component authoring API            |
| `packages/local-runtime/`          | Process roots, token handoff and companion-distribution lookup             |
| `packages/ui/`, `packages/icons/`  | Shared controls/tokens and authored optical icon masters                   |
| `plugins/`                         | First-party backend, component, contract and package sources               |
| `examples/plugins/`                | Independent authoring and component-composition consumers                  |
| `assets/brand/`                    | Brand guide, approved artwork, and production assets                      |
| `tooling/`, `tooling/integration/` | Workspace coordination and public product integration                      |

## Development

Read [AGENTS.md](AGENTS.md) and [PROJECT_RULES.md](PROJECT_RULES.md).
[Development](DEVELOPMENT.md) covers prerequisites, verification and the
pre-release data policy. Start with `make setup` and `make generate`.
Use `make dev-web` or `make dev-desktop` for the shared UI.

## Connect to a Runtime

1. Run `make build-runtime` and follow [server configuration](runtime/README.md#run-the-server)
   to choose a provider and model. Keep the complete distribution together.
2. Start `make dev-runtime` in the foreground. On macOS you can instead run
   the distribution's `install-user-runtime` after configuring
   `${FLAME_HOME:-$HOME/.flame}/runtime/config.yaml`. Keep the distribution
   at its installed path. Before replacing it, stop the LaunchAgent with
   `launchctl bootout gui/$(id -u)/io.github.tangerg.flame.runtime`, then
   rerun the installer.
3. Run `make build-cli` for the command-line client or open the server in
   a browser.

After `make build-runtime build-cli package-desktop`, `make run-cli` and
`make run-desktop` open each client. Either one starts the built Runtime in the
background when none serves the local endpoint, and both share it.
`make stop-runtime` stops only that background Runtime.

CLI and Desktop read the local token for `http://127.0.0.1:17171`. In a
browser, open that URL and enter the token from the Runtime data directory
in Connection settings. For a remote CLI endpoint, set `FLAME_RUNTIME_TOKEN`.

```sh
./out/cli/darwin-arm64/flame --runtime-url http://127.0.0.1:17171
./out/cli/darwin-arm64/flame --runtime-url http://127.0.0.1:17171 run --workspace /server/project "Review this project"
```

Workspace paths refer to the Runtime host. Runs continue after a client
disconnects. Cancel a Run explicitly to stop work. For a separate
frontend build see [serving Web assets](runtime/README.md#serve-the-browser-application).

## Documentation

- [Workspace ownership and dependency direction](docs/architecture/workspace.md)
- [Public consumers and source-distribution rules](docs/reference/consumers.md)
- [Runtime architecture](runtime/docs/ARCHITECTURE.md)
- [CLI architecture](apps/cli/ARCHITECTURE.md)
- [Web architecture](apps/web/ARCHITECTURE.md)
- [Design rationale](DESIGN_PHILOSOPHY.md) and [structural-change method](REFACTORING.md)
- [Brand guide](assets/brand/README.md)
