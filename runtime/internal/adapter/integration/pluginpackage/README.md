# Flame release interpretation

[Frame](../../../../../docs/decisions/installed-backends-on-frame.md)
owns release bytes, digests and leases. This adapter checks that `plugin.json`
describes the same package and version as `manifest.json`. The author tool
and Runtime both use `plugins.ProjectFrameworkDeclaration`. A hidden unit,
changed import, substituted interpreter or relabeled contract fails admission.
Dynamic contributor and value-point declarations derive their Frame version
from the normalized Flame contract digest. A logical reference can therefore
have distinct installed revisions. A binding always resolves to the exact
contract its consumer accepted.

`readContents` reads `plugin.json`, the declaration and every file they name. An
error in them refuses the package. What the package standard has a client leave
out is kept in the release's `Omissions`. A file that the host fails to read is a
failure of the host and says nothing about the package.

[`BuildRelease`](author.go) includes the compiled module graph and executable
artifacts. A directory and its ZIP have the same release identity. Use
[`pluginpack`](../../../../cmd/pluginpack) with a new archive path outside
the input tree. The product declaration version is independent of Frame's
transport and contract versions.

## Content and process ownership

[`Materialize`](releases.go) acquires a content lease before returning a
candidate. Discard closes that lease and requests reclamation. The Store
checks installation, business and execution claims before collecting bytes.
Release metadata survives collection for audit.

Each claim makes the Store read and hash every file of the release. Runtime
makes one where work depends on the files: an import, a move to another release,
a process start and a resource read. Listing installations, admitting a Tool
call and borrowing a running backend read no package files. A failed proof
withholds the release. The next list repeats that proof, so a repaired release
returns.

A process retains its lease until exit is proven. Execution uses the packaged
native target or the distribution's pinned Node and the expected digest.
A missing target blocks activation. The physical parent of the data directory
is fixed at construction. Redirecting the namespace or an installation leaf
through a symlink is refused. Reading metadata creates no private directories.

## Browser modules

[The compiler](../../../../../sdk/typescript/component/README.md#build-the-declared-entry)
publishes the closed module graph, including dynamic imports. Browser
bootstrap receives that graph without private configuration. The executor
checks the [host profile](../../../../../sdk/typescript/component/runtime-profile.json)
and shared imports before loading trusted JavaScript. These checks provide
no sandbox.

[Locale catalogs](../../../../../plugins/README.md#workbench-locales) are
static data. A read names an installation, digest and declared language.
It verifies the leased bytes without evaluating a component.
