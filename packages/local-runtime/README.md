# Local Runtime handoff

This independent Go module owns the default local endpoint, process deployment
roots, strict token handoff, the original Frame runner executable and companion `plugins/` lookup. It is
shared by Runtime, CLI and the native Desktop host without importing their
business implementation.

Go integration suites use `disttest` to stage their own executable and companions.
To share companions between test processes, compile the suite into a private
directory and run it there with `-flame.prepare`. Set `FLAME_TEST_DISTRIBUTION`
to that directory for subsequent runs. Listing tests requires no companions.
The caller owns removal of the shared directory.

Use `disttest.TempDirectory(t)` for a disposable Runtime home or runner directory.
It keeps Unix socket paths short and removes read-only plugin contents at cleanup.

`webassets` owns delivery of a built Web distribution for Runtime HTTP and the
native embedded filesystem. It requires the current build policy, verifies the
exact served bytes before granting immutable caching, and projects the same
per-response nonce and main-document embedding rules in both hosts. Its opener
does not grant filesystem authority: Runtime retains `os.OpenInRoot` confinement;
Desktop supplies its embedded subtree. Private manifest paths are never served.
HTML is `no-store` with a fresh 200 response, so revalidation cannot pair a new
nonce header with an old body. Trusted preview documents retain same-origin embedding. Arbitrary program
documents and their separate inline-script policy have been removed.
Artifact policy version 2 requires referrer and permissions policies for HTML
responses. Rebuild the Web distribution together with its Runtime or Desktop host.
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

`DataDirectory` selects the fresh `flame-frame.db` database. Frame framework records and
Runtime business references commit in that one SQLite database. This breaking
cutover does not read or convert historical plugin state; retain old deployments
with their old data and start the new distribution in a fresh product root.

`node-release.json` owns the exact managed Node release, target artifacts,
checksums and launch arguments. `Distribution.Node` resolves it beneath the
captured `runtimes/node/<os>-<arch>/` directory. `Node.Verify` checks the
selected executable before plugin evaluation. There is no PATH, data-root,
workspace or download fallback. Missing companions leave only affected managed
activations unavailable. Native and UI-only plugins do not require Node.

Product assembly stages the complete upstream distribution, including notices,
through `tooling/node-companion.mjs`. Build preparation may acquire the pinned
archive; tests and runtime activation never do. Replacing a companion requires
a quiescent distribution. Retain old deployment/data together for unfinished
work; its engine identity is distinct from a business idempotency key.

`DefaultListenAddress` owns the default listener; `DefaultOrigin` derives its
HTTP origin for CLI and Desktop. Explicit endpoint configuration remains owned
by each consuming process.

`FLAME_HOME` selects an absolute product root. Empty selects the user's normal
Flame root; explicit values retain meaningful whitespace. Token files are
private process handoff, never a printable URL preference. Each delivered
executable carries its companion plugins directory as required by this module's
lookup contract.

Develop through root `go.work`; root setup/check discovers this member.
Independent source distribution selects its immutable candidate module version
before freezing source; product modules consume it through that pinned version.
