# Native Desktop host

The Wails v3 client embeds the [Web application](../web/README.md) and
[connects to a Runtime](../../README.md#connect-to-a-runtime). Runtime owns
execution and provider credentials. A path on a remote Runtime grants no
access to the Mac's filesystem.

## Develop and ship on macOS

Run these commands from the repository root.

| Command | Result |
| --- | --- |
| `make setup` | Prepare dependencies using the versions in [go.work](../../go.work) and [go.mod](go.mod) |
| `make dev-desktop` | Start Wails with Go reload and Vite HMR on the Taskfile's `VITE_PORT` |
| `make generate` | Refresh the bridge, native constants, Task metadata and plists |
| `make check-native` | Run native tests and build and verify a signed package in temporary storage |
| `make package-desktop` | Publish the verified app under `out/desktop/darwin-<architecture>` |

The [Taskfile](Taskfile.yml) selects one architecture per build. Edit
[product identity](../web/src/app/product.ts) for the name and slug and
[native settings](build/product.mjs) for bundle metadata, deployment target
and linker policy. Staging replaces `assets/web` with the complete Web build.
Startup requires its asset policy.

The deployment target alone cannot guarantee the required WebKit features.
Keep macOS 14 updated for Safari/WebKit 26. Web bootstrap checks capabilities.
Shadow DOM readers need composed selection ranges for accurate clipboard text.

## Bridge

[DesktopHost](desktop_host.go) defines callable methods.
[Bridge declarations](internal/bridge) own wire types and notifications.
[bridgegen](cmd/bridgegen) generates the [Web projection](../web/src/platform/desktop.generated.ts)
on macOS or Linux. `make check-generated` checks for drift.
[Desktop calls](../web/src/platform/desktopCall.ts) validate arguments, replies
and Wails failures against that projection. Rejections carry a local `code` and
`message`. Runtime error handling and command retries never apply to native actions.

- A connection reads the current native token and discards late results
  after retirement. Resetting an explicit endpoint credential resumes native
  lookup. Desktop can reconnect when a local Runtime starts later.
  The startup screen stays visible while the native token read is pending.
  When isolating development instances, give each Runtime and its clients
  the same private `FLAME_HOME` outside the checkout. A data directory under
  Desktop or Documents can prompt for folder access before the first RPC.
- Reload, force reload, window close and application quit keep the WebView
  alive while the document closes its Frame Realm. Only the latest native
  request can resume that action. Leaving with an unconfirmed exit does
  not release the Runtime's protection of the original plugin installation.
- Typed punctuation reaches the page as typed. The system setting for smart
  punctuation would turn `--flag` into `—flag`.
- Notification requests prompt only for an undecided OS setting. Desktop
  reads the setting again after the request. Sending requires a current grant.
- The latest installed-view link waits for workbench navigation. Connect to
  the Runtime that owns the linked Project and installation.
- Each local HTTP(S) preview gets an isolated, nonpersistent WKWebView
  without Wails handlers or app schemes. Redirects face the same policy.
  Downloads and new windows are blocked. The Web adapter tracks visibility
  and bounds, AppKit applies zoom, and renderer retirement removes the views.

## File exports

The native save panel starts one [exclusive transfer](export_transfer.go).
Each chunk carries up to 1 MiB of raw bytes and must start at the staged
file's current length. A rejected chunk
revokes that transfer. A late message from a previous transfer cannot cancel
its successor. Finish requires the actual file length to equal the declared
byte count, including zero for an empty file. Creation is exclusive. A
replacement rechecks the selected version immediately before rename and
requires a new selection if the destination changed.

Cancellation, main-frame navigation, shutdown or failure revokes the handle
immediately. Publication and cleanup both verify the identity of the staged
file so a replacement at the same path is left untouched. If cleanup fails,
the next save must finish it before opening a new picker. While the file
remains inaccessible, the caller receives the cleanup error.
