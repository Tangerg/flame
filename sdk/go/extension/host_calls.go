package extension

// The trusted host and the package publishers share these reserved identities.
// A package descriptor cannot change the audience of a reserved operation.
const (
	MemoryContract = "memory"
	WebContract    = "flame.web.v1"
)
