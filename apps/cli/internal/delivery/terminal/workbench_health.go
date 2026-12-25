package terminal

type workbenchConcern uint8

const (
	workbenchCancellationOwnership workbenchConcern = iota
	workbenchResumeOutbox
	workbenchRunOutbox
	workbenchSteerOutbox
	workbenchSessionFork
	workbenchDraft
	workbenchConcernCount
)

// unsaved names what a crash of this terminal would lose.
var unsaved = [workbenchConcernCount]string{
	workbenchCancellationOwnership: "record that the run was stopped",
	workbenchResumeOutbox:          "record your answers",
	workbenchRunOutbox:             "record your prompt",
	workbenchSteerOutbox:           "record your message to the run",
	workbenchSessionFork:           "record the fork",
	workbenchDraft:                 "save the draft",
}

type workbenchHealth struct {
	problems [workbenchConcernCount]string
}

func (w *workbenchHealth) update(concern workbenchConcern, err error) bool {
	problem := ""
	if err != nil {
		problem = "could not " + unsaved[concern] + ": " + err.Error()
	}
	if w.problems[concern] == problem {
		return false
	}
	w.problems[concern] = problem
	return true
}

func (w *workbenchHealth) problem() string {
	for _, problem := range w.problems {
		if problem != "" {
			return problem
		}
	}
	return ""
}

func (w *workbenchHealth) enterSession() {
	clear(w.problems[:])
}

func (a *app) reportWorkbenchIssue(concern workbenchConcern, err error) {
	if a.workbenchHealth.update(concern, err) {
		a.status.setProblem(a.workbenchHealth.problem())
	}
}
