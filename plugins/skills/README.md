# Skills

`flame.skills` selects sources, proposes changes and owns human review
decisions. Runtime grants access to the captured sources and publishes what a
person approved under the selected library root.

## Find and review

**Available** resolves a name in repository, user and installed order.
Multiple installed matches without an override produce a diagnostic, listed
under **Needs attention**. A Run keeps the choices it started with, also when
this plugin is updated, disabled or removed meanwhile. On resume Runtime
opens the selected libraries and releases without asking the provider to
choose again. A Skill follows edits within its library, but another library
at the same path cannot supply it.

**Personal library** supports Archive and Restore independently of the
selected provider. The host binds these operations to the personal root,
directory, reviewed document and lifecycle state. Switching proposal
queues does not reassign an existing file or change its version. Recovery
uses the original library and bundle identities even if a bundle was moved
to a replacement library before restart.
**Proposals** lists the open ones. Open a proposal to read its provenance,
target and complete instructions, and to approve or reject it there. A
proposal shows the source of its instructions first, because their formatted
view leaves out unused link definitions. Its revision is the originating
command ID. A fork preserves the original proposal and source Session.

The page follows the Runtime's `skills` topic, which also reports edits to the
watched `SKILL.md` files. It needs no refresh.

Typing `/` in the Composer offers the Skills that the agent can load in the
folder of the message. Choosing one writes its name. The message goes to the
model, which loads that Skill and follows it with the rest of the text as the
task. A Skill never takes the name of a command.

The provider keeps every review with its draft and its decision. A review stays
with its provider when another one is selected, in whichever release that
provider runs. Its proposals wait while it is disabled and end when it is
uninstalled. Repository proposals belong to the workspace where they were
made. A new project at the same path cannot see or approve them. Personal
proposals are shared across projects.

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

The [learner](backend/learning.go) works after a Run, while the user can already
continue. Every third complex root Run of a Session earns an attempt. A complex
Run has at least eight completed Tool calls. The attempt asks the user's utility
model for a new Skill, or for the revision of one that the user's library has.
While another provider is selected nothing is learned.

A draft must be a complete, unfenced `SKILL.md` accepted by Scope. A
revision must retain the name of the inspected user Skill. Other drafts end as
`invalid_skill_draft`. Runtime then checks, through the
[host services](../../sdk/go/plugin/skillprovider/library.go) it grants to the
selected provider, that it would publish the draft once a person approves it.
The proposal, the count of complex Runs and the end of the attempt commit
together in `PLUGIN_DATA/skills.db`, so an interrupted attempt has staged
nothing. A failed attempt keeps its reason and is not repeated.

After every Run the [archivist](backend/archive.go) asks Runtime to archive the
Skills that an agent wrote and nobody used in the 30 days before. A first
observation starts the grace period. Human-authored Skills stay outside
automatic archival.
