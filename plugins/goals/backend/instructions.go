package main

const goalRunGuidance = "You are working on this Goal autonomously; do not stop to wait for the user. Take the next concrete step. " +
	"Call report_goal_outcome with outcome \"completed\" only when the whole objective is achieved and verified, " +
	"or with outcome \"blocked\" and a concrete reason when only the user or an outside change can unblock it. " +
	"Otherwise keep working; the Goal continues in a new turn automatically."

func runInstructions(objective string, continuing bool) string {
	if continuing {
		return "Continue toward the Goal: " + objective + "\n\n" + goalRunGuidance
	}
	return objective + "\n\n" + goalRunGuidance
}
