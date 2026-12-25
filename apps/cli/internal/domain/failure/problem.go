// Package failure words the problems that the Runtime and its providers report.
package failure

import (
	"cmp"
	"strings"
	"time"

	"github.com/Tangerg/flame/sdk/go/protocol"
)

// impliedWait comes with every problem that a later attempt can solve.
const impliedWait = time.Second

// Explain says what a problem means for the user, in a clause that can follow
// what failed.
func Explain(problem *protocol.FailureData) string {
	if problem == nil {
		return ""
	}
	explanation := reason(problem)
	if wait := time.Duration(problem.RetryAfterMS) * time.Millisecond; wait > impliedWait {
		explanation += ", try again in " + wait.Round(time.Second).String()
	}
	return explanation
}

func reason(problem *protocol.FailureData) string {
	if problem.Plugin != nil && problem.Plugin.Message != "" {
		return problem.Plugin.Message
	}
	if final := decided[problem.Code]; final != "" {
		return final
	}
	if problem.Message != "" {
		return problem.Message
	}
	explanation := cmp.Or(implied[problem.Code], strings.ReplaceAll(problem.Code, "_", " "))
	if problem.Field != "" {
		explanation += " (" + strings.TrimPrefix(problem.Field, "/") + ")"
	}
	return explanation
}

// Diagnostic keeps what the Runtime reported, for a report of the problem.
func Diagnostic(problem *protocol.FailureData) string {
	if problem == nil {
		return ""
	}
	parts := []string{problem.Code}
	if problem.Message != "" {
		parts[0] += ": " + problem.Message
	}
	if problem.Field != "" {
		parts = append(parts, "field "+problem.Field)
	}
	if problem.RetryAfterMS > 0 {
		parts = append(parts, "retry after "+(time.Duration(problem.RetryAfterMS)*time.Millisecond).String())
	}
	return strings.Join(parts, "; ")
}

// decided words the codes whose message speaks of the protocol or repeats a
// provider, neither of which helps the user.
var decided = map[string]string{
	string(protocol.ErrUnauthenticated):   "the Runtime did not accept this terminal's token",
	string(protocol.ErrMethodNotFound):    "the connected Runtime does not offer this",
	string(protocol.ErrRevisionMismatch):  "the CLI and the Runtime are different versions, update both",
	string(protocol.ErrScopeMismatch):     "it belongs to another Runtime or data directory",
	string(protocol.ErrKeyConflict):       "the same request was already made with other contents",
	string(protocol.ErrCommandProcessing): "the first request is still being carried out",
	string(protocol.ErrDeadline):          "the Runtime took too long to answer",
	string(protocol.ErrSessionBusy):       "the session is busy",
	string(protocol.ErrRunFinished):       "the run has already ended",
	string(protocol.ErrRunWaiting):        "the run waits for an answer",
	string(protocol.ErrConditionStale):    "it has changed in the meantime",
	protocol.ProblemRateLimited:           "too many requests",
	protocol.ProblemInvalidCredentials:    "the API key was rejected",
	protocol.ProblemInsufficientBalance:   "the account has run out of credit",
	protocol.ProblemTimeout:               "the request to the model service timed out",
	protocol.ProblemProviderUnavailable:   "the model service is temporarily unavailable",
	protocol.ProblemProviderRejected:      "the model service did not accept this request",
	protocol.ProblemReplyInterrupted:      "the connection dropped before the reply was complete",
	protocol.ProblemIncompleteOutput:      "the model returned an empty or incomplete answer",
	protocol.ProblemModelCallLimit:        "the run reached its model call limit",
	protocol.ProblemAgentStuck:            "the agent stopped making progress",
}

// implied words the codes that often come without a message. Any other code
// reads well enough by itself.
var implied = map[string]string{
	string(protocol.ErrForbidden):             "this is not allowed here",
	string(protocol.ErrInternal):              "the Runtime hit an internal error",
	string(protocol.ErrNotFound):              "not found",
	string(protocol.ErrCapabilityUnavailable): "the connected Runtime does not offer this",
	string(protocol.ErrCommandRetired):        "the request was withdrawn before it took effect",
	string(protocol.ErrDispatchUnconfirmed):   "it is not known whether this took effect",
	string(protocol.ErrOutcomeUnknown):        "it is not known whether this took effect",
	string(protocol.ErrVersionConflict):       "it has changed in the meantime",
	string(protocol.ErrPreviewExpired):        "the preview is out of date, open it again",
	string(protocol.ErrPreviewChanged):        "the preview is out of date, open it again",
	string(protocol.ErrCursorInvalid):         "the list has changed, open it again",
	string(protocol.ErrCursorExpired):         "the list has changed, open it again",
	string(protocol.ErrHistoryChanged):        "the conversation has changed in the meantime",
	string(protocol.ErrTooLarge):              "it is too large",
	string(protocol.ErrQuotaExceeded):         "the quota is used up",
	string(protocol.ErrUnavailable):           "the Runtime is temporarily unavailable",
	string(protocol.ErrAnswerInvalid):         "the answer does not fit the question",
	string(protocol.ErrAnswersIncomplete):     "a question has no answer yet",
	string(protocol.ErrArchiveInvalid):        "the file is not a valid session export",
	string(protocol.ErrArchiveRevision):       "the file comes from another version of Flame",
	string(protocol.ErrAuthExpired):           "the sign-in has expired, start it again",
	string(protocol.ErrAuthInProgress):        "a sign-in is already in progress",
	string(protocol.ErrAuthUnsupported):       "the server does not support this sign-in",
	string(protocol.ErrBindingLocked):         "the session already has work, start a new one instead",
	string(protocol.ErrBoundaryInvalid):       "only a complete turn can be used",
	string(protocol.ErrBudgetExceeded):        "the budget is used up",
	string(protocol.ErrConfigInvalid):         "the configuration is not complete",
	string(protocol.ErrContentGone):           "the content is no longer there",
	string(protocol.ErrDependencyInUse):       "something else still uses it",
	string(protocol.ErrEffectUnresolved):      "an earlier action may have taken effect, check it first",
	string(protocol.ErrExportTooLarge):        "the session is too large to export",
	string(protocol.ErrGoalExists):            "the session already has a goal",
	string(protocol.ErrGoalLocked):            "the goal cannot be changed right now",
	string(protocol.ErrGoalStale):             "the goal has changed in the meantime",
	string(protocol.ErrGrantRequired):         "this needs a permission that was not granted",
	string(protocol.ErrIdentityConflict):      "the name is already in use",
	string(protocol.ErrMaintenancePending):    "the history is still being compacted",
	string(protocol.ErrMediaUnsupported):      "this kind of file is not supported",
	string(protocol.ErrModeForbidden):         "this approval mode is not allowed here",
	string(protocol.ErrModelUnavailable):      "the model is not available, choose another one",
	string(protocol.ErrNotResumable):          "it cannot be continued",
	string(protocol.ErrOutputReleased):        "its output is no longer kept",
	string(protocol.ErrPathForbidden):         "the path is outside the folder",
	string(protocol.ErrPlanUnavailable):       "this version of the plan is no longer there",
	string(protocol.ErrPluginInUse):           "the plugin is still in use",
	string(protocol.ErrPluginRefused):         "the plugin declined this",
	string(protocol.ErrPluginUnavailable):     "a plugin this needs is not available right now",
	string(protocol.ErrProposalChanged):       "the proposal has changed in the meantime",
	string(protocol.ErrRecoveryRequired):      "an interrupted operation has to be settled first",
	string(protocol.ErrRememberForbidden):     "this decision cannot be remembered",
	string(protocol.ErrRequestClosed):         "the request was already answered",
	string(protocol.ErrResultUnavailable):     "the full result is no longer there",
	string(protocol.ErrRuleConflict):          "another rule already covers this",
	string(protocol.ErrRunStopping):           "the run is already stopping",
	string(protocol.ErrServerBusy):            "another change to this server is still running",
	string(protocol.ErrServerDisabled):        "the server is turned off",
	string(protocol.ErrServerExists):          "a server with this name already exists",
	string(protocol.ErrServerManaged):         "a plugin manages this server, change it there",
	string(protocol.ErrServerUnavailable):     "an MCP server this needs is not connected",
	string(protocol.ErrShellRunning):          "the command is still running",
	string(protocol.ErrSourceChanged):         "it has changed in the meantime",
	string(protocol.ErrSourceUnsettled):       "it is still being written",
	string(protocol.ErrTaskConflict):          "the worktree has conflicts",
	string(protocol.ErrTaskInUse):             "the worktree is still in use",
	string(protocol.ErrTaskNotReady):          "the worktree is not ready yet",
	string(protocol.ErrVcsUnavailable):        "the folder is not a Git repository",
	string(protocol.ErrWorkspaceChanged):      "the files have changed in the meantime",
	string(protocol.ErrWorkspaceUnavailable):  "the folder cannot be opened",

	string(protocol.MCPStatusAuthorizationRequired): "it requires a sign-in",
	string(protocol.MCPStatusAuthorizationFailed):   "the sign-in did not complete",
	string(protocol.MCPStatusDialFailed):            "it cannot be reached, check its command or URL",
	string(protocol.MCPStatusToolDiscoveryFailed):   "it did not return a usable list of tools",
	string(protocol.MCPStatusConfigurationFailed):   "its settings or saved credentials could not be used",
	string(protocol.MCPStatusTimedOut):              "it did not answer in time",
}
