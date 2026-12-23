# Session goals

`flame.goals` supplies the Goal lifecycle policy for starting, updating,
pausing, completing and continuing the pursuit of an objective. Runtime
captures the author with each Goal and commits transitions, Run links and
consumption against the current Session state.

Install and enable the package, then select its `goal-workflow` contribution
under `flame.goal-workflow.v2`. Starting a Goal requires an available selected
provider. Existing Goals and their history remain readable. Decisions for an
existing Goal use its captured author, in the release that installation runs
now, while a new Goal uses the current selection.
The backend activates when Runtime first requests a Goal decision.

The package also supplies the objective editor in the graphical workbench.
It opens from the current Goal and edits that captured incarnation through
Runtime's existing Goal command owner. The workbench continues to display Goal
status, reasons and recorded history when its editor is unavailable.

A replacement provider implements the same [Goal workflow contract](../../sdk/go/plugin/goalworkflow/contract.go).
