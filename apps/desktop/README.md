# Native Desktop host

`apps/desktop` owns the Wails v3 host, native window/chrome, platform bridge,
local Runtime credential handoff and macOS packaging. The product UI is the shared
[Web application](../web/README.md), with architecture at
[Web ownership](../web/ARCHITECTURE.md). Browser and Wails do not have separate
product state or a second protocol client.

Use the Go version in `go.work` and the exact Wails v3 version selected in
`go.mod`. macOS is the shipping target. Framework v2 commands and generated
binding conventions do not apply.

```sh
# From the repository root
make setup
make dev-desktop
make check-native
make package-desktop
```

Root staging builds shared icons/UI, installed components and `apps/web/dist`.
It copies the complete bundle before replacing ignored `assets/web`. The embedded
distribution includes its build-owned Web policy; the shared `local-runtime/webassets` handler applies the
same script nonce, embedding and verified-cache rules as Runtime HTTP. A missing
or invalid policy refuses startup instead of falling back to unprotected HTML. The host embeds only that package-local
staging directory. Edit Web sources in `apps/web`; do not edit staged assets.
The native Taskfile delegates this shared graph to the root and owns platform
compilation, icon packaging and signing steps. Product name and slug belong to
`apps/web/src/app/product.ts`; native identifier, version, description and copyright
belong to `build/product.mjs`. `tooling/presentation.mjs` projects these owners and
the Web theme canvas into the native Go constants, Task metadata and both plists.
Run `make generate` after changing an owner; generated files are not packaging
configuration. Deliveries are under `out/desktop/darwin-<architecture>`.

`build/product.mjs` also owns the macOS deployment target and native compiler/linker
policy. Wails compilation, independent Go checks and generated plists consume the
same values. Native verification checks the resulting Mach-O deployment target.
The installation floor does not identify the installed WebKit version. macOS 14
requires software updates supplying the Web Host's required Safari/WebKit 26
capabilities. The shared Web bootstrap diagnoses missing capabilities before
loading application dependencies; it does not infer support from the OS version.
Installed Shadow DOM readers additionally require native composed selection
ranges for precise clipboard text. The Component SDK runtime profile owns the
shared browser compilation floor.
Linker warnings are fatal except the duplicate system-library diagnostic produced
by Go's per-package Objective-C linkage ([Go #67799](https://github.com/golang/go/issues/67799)).

Each macOS distribution targets one explicit `amd64` or `arm64` architecture.
`ARCH` selects `TARGET_ARCH` for Go compilation and the build output directory.
The Mac app contains the native Desktop client and its presentation assets.
Packaging signs the assembled bundle in a staging directory and publishes it
after signature verification succeeds.

For local use, run `make build-runtime` and start `flame-runtime` from its
distribution directory under `out/runtime`. That distribution contains its own
first-party plugins and verified Node and Go companions. Desktop attaches to
the configured local endpoint through the credential handoff. It can also
connect to a remote Runtime.

The actual exported `DesktopHost` receiver methods own the native IPC entrance.
`internal/bridge` owns its pure wire types, typed notification constants and value
refinements. `cmd/bridgegen` reads those declarations without compiling Wails,
reuses the SDK's pure `wiregen` Schema/TypeScript renderer and emits the Web method,
type and Zod projection. Unsupported types or schema keywords fail generation.
The component SDK owns the notification permission vocabulary. The bridge
keeps its own closed values, and the generated schema's SDK type annotation
fails type checking if Desktop could report a value the SDK does not define.
On macOS, authorization reads the operating system's full notification setting.
Desktop asks for permission only while that setting is undecided, then reads
the same setting again. Wails owns the request, delivery and opened callbacks.

The macOS app registers the installed-view URL scheme. It hands the latest
incoming view address to the shared Workbench when its navigation is ready.
The Workbench opens the installed view, which resolves the target through its
ordinary calls to the attached Runtime. Open report links with the Runtime
that owns the original Project and installed view.

From `apps/desktop`, regenerate the bridge with:

```sh
go run ./cmd/bridgegen --source . --receiver DesktopHost \
  --out ../web/src/platform/desktop.generated.ts
```

The generator is pure and runs on Linux as well as macOS. The repository's
`make check-generated` and `tooling/integration` compare the actual generator
output with the checked-in Web projection byte for byte. Full service binding and native I/O still require
`make check-native` on macOS. The Web adapter owns
in-flight bootstrap sharing, endpoint normalization, cancellation translation and unmeasured
window geometry; the generator does not replace those behaviors. Browser uses its
own host adapter. Selecting a remote Runtime does not grant native filesystem
identity to server paths. Runtime owns provider credentials and execution.

Each connection inspection that uses native credentials reads the current host
observation. The connection lifetime rejects a read that finishes after its
inspection is retired. User-configured credentials stay bound to their selected
endpoint; resetting the connection selects the live native observation again.
A Desktop opened before Runtime can therefore recover when Runtime creates its
token, without restarting the renderer. Failed native reads can also be retried.

Vite owns frontend HMR at the one `VITE_PORT` selected by the Taskfile. Wails
watches native Go sources and ignores generated Web staging. Teardown closes the
window generation and its client resources; the native host attaches to its configured local Runtime and reads its credential through local-runtime.

The workbench hosts local HTTP(S) previews in separate WKWebView children.
The native layer creates a fresh nonpersistent data store and configuration
per view, with no application URL schemes or Wails handlers. It applies the
navigation policy even to redirects and refuses downloads and new windows.
The Web adapter measures the Dock rectangle in CSS pixels, sends changes in
order and withdraws covered views. AppKit applies the workbench page zoom.
Observations return as structured values to the workbench. Replacing the
renderer or closing its window removes all children.

The native save panel owns each export destination. Each save uses the same exclusive
transfer from destination selection through publication. The Web client sends bounded
base64 chunks at the current file offset. Finish publishes the staged file after all
declared bytes are present. A new export uses exclusive publication. For a replacement,
Finish checks the selected file version immediately before renaming. A changed destination
requires a new selection. An empty file can finish without an append.
Cancellation, a main-frame navigation, shutdown, and failed transfers discard staged bytes.
Cleanup errors remain visible. The transfer retains ownership of a staging file after a
failed removal and blocks another export until the staging file is removed.

`make check-native` packages and verifies the signed Wails app in a temporary
output directory and runs the native Go tests and build.
