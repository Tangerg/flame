package skill

type Scope string

const (
	Repository   Scope = "repository"
	User         Scope = "user"
	Installation Scope = "installation"
)

type ProposalOrigin string

const (
	Requested ProposalOrigin = "requested"
	Mined     ProposalOrigin = "mined"
)

type ReviewStatus string

const (
	Open     ReviewStatus = "open"
	Approved ReviewStatus = "approved"
	Rejected ReviewStatus = "rejected"
)

const MaxPendingProposalsPerScope = 128
