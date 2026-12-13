package tool

type SafetyClass string

const (
	// Network-reaching tools are not safe even when they only read remote state.
	SafetyClassSafe    SafetyClass = "safe"
	SafetyClassWrite   SafetyClass = "write"
	SafetyClassExec    SafetyClass = "exec"
	SafetyClassNetwork SafetyClass = "network"
)

func (s SafetyClass) Valid() bool {
	switch s {
	case SafetyClassSafe, SafetyClassWrite, SafetyClassExec, SafetyClassNetwork:
		return true
	default:
		return false
	}
}

type FileMutationScope string

const (
	FileMutationNone             FileMutationScope = "none"
	FileMutationWithinWorkspace  FileMutationScope = "withinWorkspace"
	FileMutationOutsideWorkspace FileMutationScope = "outsideWorkspace"
	FileMutationUnknown          FileMutationScope = "unknown"
)

func (f FileMutationScope) Valid() bool {
	return f == FileMutationNone || f == FileMutationWithinWorkspace ||
		f == FileMutationOutsideWorkspace || f == FileMutationUnknown
}
