# Skills

`flame.skills` selects sources, proposes changes and owns human review
decisions. Runtime grants access to the captured sources and publishes
approved bytes under the selected library root.

## Find and review

**Available** resolves a name in repository, user and installed order.
Multiple installed matches without an override produce a diagnostic, listed
under **Needs attention**. A Run keeps its original discovery decision and
admitted readers across recovery. New choices apply to new Runs.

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

Switching providers selects another queue. A previous queue still needs its
original installation, in whichever release that runs. Disabling or
uninstalling it prevents its pending work from publishing.

## Publication and recovery

Approval reserves the proposal. Runtime compares the active file with the
reviewed preimage and records the staged file's identity before placement.
A revision replaces the description and instructions while preserving other
frontmatter and bundle resources.

If acknowledgement is lost, use **Check the result**. The
[component](component/useSkills.ts) retries the original mutation. A retry
can complete placement under the same permit or recognize the staged file
at the destination. Missing evidence leaves publication unconfirmed. A new
submission can create a different command.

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
`PLUGIN_DATA/learning.db`. Recovery reads that receipt and never repeats an
unconfirmed model call.

Archive advice runs independently, at most once every six hours. Runtime
checks the inclusive 30-day inactivity cutoff under the library lease.
A first observation starts the grace period. Human-authored Skills stay
outside automatic archival. Backend restarts reset the scheduling counters
and keep committed decisions.
