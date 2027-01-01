# Local Runtime handoff

This independent Go module owns the default local endpoint, process deployment
roots, strict token handoff, the original Frame runner executable and companion `plugins/` lookup. It is
shared by Runtime, CLI and the native Desktop host without importing their
business implementation.

Go integration suites use `disttest` to stage their own executable and companions.
The product and test distributions build the same companions through
`tooling/runtime-companions.mjs`. The HTTP suite builds the shipped Runtime and
CLI together. Each fixture that limits the plugin catalog links the Runtime and
its companions from that build, including the selected Node executable.
To share companions between test processes, compile the suite into a private
directory and run it there with `-flame.prepare`. Set `FLAME_TEST_DISTRIBUTION`
to that directory for subsequent runs. Listing tests requires no companions.
The caller owns removal of the shared directory.

Use `disttest.TempDirectory(t)` for a disposable Runtime home or runner directory.
It keeps Unix socket paths short and removes read-only plugin contents at cleanup.
Use `disttest.OpenExistingSQLite` to inspect a database or inject a write failure
while its owner is running. The suite must register the `sqlite` driver.
When a test registers a SQLite function, start it with
`if !disttest.RunSQLiteFixture(t, timeout) { return }` so the function
cannot affect the next test in the same binary.

`webassets` owns delivery of a built Web distribution for Runtime HTTP and the
native embedded filesystem. The build policy names every public artifact and
binds it to the served bytes. Only published, verified assets can earn immutable
caching. Both hosts use the same per-response nonce and main-document embedding rules. Its opener
does not grant filesystem authority: Runtime retains `os.OpenInRoot` confinement;
Desktop supplies its embedded subtree. Private manifest paths are never served.
HTML is `no-store` with a fresh 200 response, so revalidation cannot pair a new
nonce header with an old body. Trusted preview documents retain same-origin embedding.
HTML responses carry referrer and permissions policies.
Policy admission rejects unknown or duplicate JSON members, contradictory document
roles and noncanonical digests. Artifact identities own validation and byte matching;
document delivery owns each nonce and its paired headers and body. Unavailable
declared artifact reads return 503 with no-store on unexpected I/O failure.
Missing and unpublished paths remain 404, including refused lookups outside the
captured filesystem authority.

`CurrentDistribution` resolves the running executable and captures its physical
directory. The first-party catalog, Frame runner, preset-selected worktree
writer, plugin sandbox launcher and managed Node use this captured distribution.
Launching through a symlink selects the companions beside the executable it points to.

The original runner owns process creation, fencing and wait proofs; Runtime never
substitutes a PID observation or a new runner's empty ledger for that authority.
The distribution stages it beside the Runtime executable before activation.

`DataDirectory` locates `flame-frame.db`. Frame records and Runtime business
references commit in that SQLite database.

`node-release.json` owns the exact managed Node release, target artifacts,
checksums and launch arguments. `Distribution.Node` resolves it beneath the
captured `runtimes/node/<os>-<arch>/` directory. `Node.Inspect` checks that the
selected executable is present without reading its bytes. The runner compares
those bytes with the release digest when it starts a plugin. An isolated plugin
starts through the sandbox launcher, so Runtime calls `Node.Verify` for it first.
There is no PATH, data-root, workspace or download fallback. Missing companions
leave only affected managed activations unavailable. Native and UI-only plugins
do not require Node.

Product assembly stages the complete upstream distribution, including notices,
through `tooling/node-companion.mjs`. Build preparation may acquire the pinned
archive; tests and runtime activation never do. Replacing a companion requires
a quiescent distribution. The engine and business command have separate identities.

`DefaultListenAddress` owns the default listener; `DefaultOrigin` derives its
HTTP origin for CLI and Desktop. Explicit endpoint configuration remains owned
by each consuming process.

`FLAME_HOME` selects an absolute product root. Empty selects the user's normal
Flame root; explicit values retain meaningful whitespace. Token files are
private process handoff, never a printable URL preference. Each delivered
executable carries its companion plugins directory as required by this module's
lookup contract.

Develop through root `go.work`; root setup/check discovers this member.
Product modules replace it with this checkout directory.
