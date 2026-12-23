package extension

// The trusted host and the package publishers share these reserved identities.
// A package descriptor cannot change the audience of a reserved operation.
const (
	MemoryContract  = "memory"
	SandboxContract = "flame.sandbox.v1"
	SandboxExecute  = "flame.sandbox/execute.v1"
	WebContract     = "flame.web.v1"
)
