# Session planning

The selected `plan-workflow` contribution authors immutable Plan revisions.
Runtime captures the original author and commits accepted changes to the
Session's Plan.

An enabled release contributes Plan progress above the composer. The host
supplies the current steps from the same captured Session history used by
Task Overview. Composer status components consume that projection through
`ComposerStatusInput`. The trigger shows the current step (or the
next pending one) and its position on one line. Its reader opens at that step
with the whole plan. Task Overview shows the same plan while the composer
waits for a decision.

The release also reads each accepted `set_plan` call in the conversation as the
steps it recorded. A refused call shows the reason instead. Disabling the
package withdraws both views. Plan history remains accessible from Runtime and
the conversation.

Install and enable `flame.plans`, then select its `plan-workflow` contribution
under `flame.plan-workflow.v1`. A new Plan requires an available selected
provider. Review and revisions of an existing Plan use its captured author.
Existing entries and active review evidence remain readable through Runtime.

Select `plan-compaction` for `flame.compaction.v1` to summarize long Runs around
verified progress, the next executable step, and blockers. The Plan workflow
remains independently selectable. Runtime keeps the current Plan in the live
model context and owns history replacement.
The backend activates on its first workflow or compaction call.

A replacement provider implements the same [Plan workflow contract](../../sdk/go/plugin/planworkflow/contract.go).
