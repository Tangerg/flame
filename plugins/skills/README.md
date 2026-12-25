# Skills

`flame.skills` selects sources, proposes changes and owns human review
decisions. Runtime grants access to the captured sources and publishes what a
person approved under the selected library root.

## Find and review

**Available** resolves a name in repository, user and installed order.
Multiple installed matches without an override produce a diagnostic, listed
under **Needs attention**. A Run keeps the choices it started with, also when
this plugin is updated, disabled or removed meanwhile. New choices apply to new
Runs.

**Personal library** supports Archive and Restore independently of the
selected provider. The host binds these operations to the personal root,
directory, reviewed document and lifecycle state. Switching proposal
queues does not reassign an existing file or change its version.
**Proposals** lists the open ones. Open a proposal to read its provenance,
target and complete instructions, and to approve or reject it there. A
proposal shows the source of its instructions first, because their formatted
view leaves out unused link definitions. Its revision is the originating
command ID. A fork preserves the original proposal and source Session.

The page follows the Runtime's `skills` topic, which also reports edits to the
watched `SKILL.md` files. It needs no refresh.

The provider keeps every review with its draft and its decision. A review stays
with its provider when another one is selected, in whichever release that
provider runs. Its proposals wait while it is disabled and end when it is
uninstalled.

## Publication and recovery

An approval is final, and the skill can receive a new proposal at once. Runtime
then publishes exactly the text that the person read. It first compares the
active file with the one the proposal was written against, and refuses when that
file has changed. A revision replaces the description and instructions while
preserving other frontmatter and bundle resources.

Runtime journals one publication per review and records the staged file's
identity before placement. If the acknowledgement is lost, use **Check the
result**. The [component](component/useSkills.ts) retries the original mutation,
which completes the placement or recognizes the staged file at its destination.

## Learning policy

The [learner](backend/learning.go) considers every third successful complex
root Run in a Session. A complex Run has at least eight completed Tool calls.
Mining requires at least four committed messages. Its call-scoped grant
allows one conversation read, one current Skill read and up to two utility
model calls. The [contract](../../sdk/go/plugin/skilllearning/contract.go)
sets input and output limits.

A draft must be a complete, unfenced `SKILL.md` accepted by Scope. A
revision must retain the name of the inspected user Skill. Runtime checks
the source and provenance. Invalid drafts settle as `invalid_skill_draft`.
The proposal and original mining receipt commit together in
`PLUGIN_DATA/learning.db`, so an interrupted attempt has staged nothing. A
failed attempt keeps its reason and is not repeated.

After every Run, Runtime asks which idle Skills to archive. It checks the
inclusive 30-day inactivity cutoff under the library lease. A first observation
starts the grace period. Human-authored Skills stay outside automatic archival.
A restart of the backend resets the learner's count of successful Runs and keeps
committed decisions.
