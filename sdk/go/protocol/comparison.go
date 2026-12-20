package protocol

//flame:enum
type ComparisonMode string

const (
	CompareAll      ComparisonMode = "all"
	CompareStaged   ComparisonMode = "staged"
	CompareUnstaged ComparisonMode = "unstaged"
	CompareBase     ComparisonMode = "base"
)

//flame:enum
type ComparisonBefore string

const (
	BeforeEmpty     ComparisonBefore = "empty"
	BeforeHead      ComparisonBefore = "head"
	BeforeIndex     ComparisonBefore = "index"
	BeforeMergeBase ComparisonBefore = "mergeBase"
)

//flame:enum
type ComparisonAfter string

const (
	AfterIndex    ComparisonAfter = "index"
	AfterWorktree ComparisonAfter = "worktree"
)

type Comparison struct {
	WorkspaceID  string           `json:"workspaceId"`
	RepositoryID string           `json:"repositoryId"`
	Revision     string           `json:"revision"`
	Mode         ComparisonMode   `json:"mode"`
	Branch       string           `json:"branch,omitempty"`
	Head         string           `json:"head,omitempty"`
	BaseCommit   string           `json:"baseCommit,omitempty"`
	Before       ComparisonBefore `json:"before"`
	After        ComparisonAfter  `json:"after"`
	IndexDigest  string           `json:"indexDigest"`
	TreeDigest   string           `json:"treeDigest,omitempty"`
}
