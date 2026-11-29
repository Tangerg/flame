package background

type SourceKind string

const (
	Schedule     SourceKind = "schedules"
	FileWatch    SourceKind = "filewatch"
	GitHubIssue  SourceKind = "github"
	MethodChange SourceKind = "method-change"
	MethodReview SourceKind = "method-review"
)

func (SourceKind) Values() []string {
	return []string{
		string(Schedule), string(FileWatch), string(GitHubIssue), string(MethodChange), string(MethodReview),
	}
}
