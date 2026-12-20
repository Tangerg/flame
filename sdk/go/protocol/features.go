package protocol

const (
	FeatureApproval          = string(RequestApproval)
	FeatureQuestion          = string(RequestQuestion)
	FeatureReasoning         = "reasoning"
	FeatureMultimodal        = "multimodal"
	FeatureCompaction        = "compaction"
	FeaturePlan              = "plan"
	FeatureGoals             = "goals"
	FeatureSkills            = "skills"
	FeatureMCP               = "mcp"
	FeaturePlugins           = "plugins"
	FeatureGit               = "git"
	FeatureCheckpoints       = "checkpoints"
	FeatureFileWatch         = "fileWatch"
	FeatureSessionExport     = "sessionExport"
	FeatureRelocate          = "relocate"
	FeatureIsolation         = "isolation"
	FeatureChildRuns         = "childRuns"
	FeatureToolResultHistory = "toolResultHistory"
)

func FeatureKeys() []string {
	return []string{
		FeatureApproval, FeatureQuestion,
		FeatureReasoning,
		FeatureMultimodal,
		FeatureCompaction,
		FeaturePlan,
		FeatureGoals,
		FeatureSkills,
		FeatureMCP,
		FeaturePlugins,
		FeatureGit,
		FeatureCheckpoints,
		FeatureFileWatch,
		FeatureSessionExport,
		FeatureRelocate,
		FeatureIsolation,
		FeatureChildRuns,
		FeatureToolResultHistory,
	}
}
