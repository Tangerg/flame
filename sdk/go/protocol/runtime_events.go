package protocol

import (
	"reflect"
	"slices"
	"time"
)

//flame:enum
type TopicName string

const (
	TopicSessions     TopicName = "sessions"
	TopicRuns         TopicName = "runs"
	TopicRequests     TopicName = "requests"
	TopicSettings     TopicName = "settings"
	TopicGoals        TopicName = "goals"
	TopicPlan         TopicName = "plan"
	TopicProjects     TopicName = "projects"
	TopicBackground   TopicName = "background"
	TopicWorkspaces   TopicName = "workspaces"
	TopicWorkspace    TopicName = "workspace"
	TopicTasks        TopicName = "tasks"
	TopicShells       TopicName = "shells"
	TopicModels       TopicName = "models"
	TopicUsage        TopicName = "usage"
	TopicTrajectory   TopicName = "trajectory"
	TopicFeedback     TopicName = "feedback"
	TopicPolicy       TopicName = "policy"
	TopicTools        TopicName = "tools"
	TopicHooks        TopicName = "hooks"
	TopicSkills       TopicName = "skills"
	TopicMCP          TopicName = "mcp"
	TopicPlugins      TopicName = "plugins"
	TopicBackends     TopicName = "backends"
	TopicComponents   TopicName = "components"
	TopicBindings     TopicName = "bindings"
	TopicContribution TopicName = "contribution"
)

const MaxSubscriptionTopics = 32

func TopicNames() []TopicName {
	names, _ := WireEnumValues(reflect.TypeFor[TopicName]())
	out := make([]TopicName, len(names))
	for i, name := range names {
		out[i] = TopicName(name)
	}
	return out
}

type Topic struct {
	Name        TopicName `json:"name"`
	SessionID   string    `json:"sessionId,omitzero"`
	ProjectID   string    `json:"projectId,omitzero"`
	WorkspaceID string    `json:"workspaceId,omitzero"`
	Source      *Source   `json:"source,omitzero"`
	WatchID     string    `json:"watchId,omitzero"`
	Paths       []string  `json:"paths,omitempty"`
}

func (t Topic) Clone() Topic {
	if t.Source != nil {
		t.Source = new(*t.Source)
	}
	t.Paths = slices.Clone(t.Paths)
	return t
}

func CloneTopics(topics []Topic) []Topic {
	out := make([]Topic, len(topics))
	for i, topic := range topics {
		out[i] = topic.Clone()
	}
	return out
}

type WatchRuntimeRequest struct {
	Topics []Topic `json:"topics"`
}

type CatalogStart struct {
	Topics  []Topic   `json:"topics"`
	ReadyAt time.Time `json:"readyAt"`
}

// Invalidation carries no decision. Re-read the named scope to obtain its current state.
type Invalidation struct {
	Topic        Topic     `json:"topic"`
	Ref          *Ref      `json:"ref,omitzero"`
	At           time.Time `json:"at"`
	ChangedPaths []string  `json:"changedPaths,omitempty"`
}

//flame:enum
type ResyncReason string

const (
	ResyncGap      ResyncReason = "gap"
	ResyncOverload ResyncReason = "overload"
)

type CatalogResync struct {
	Topics []Topic      `json:"topics"`
	Reason ResyncReason `json:"reason"`
}

type CatalogEvent struct {
	Invalidate *Invalidation  `json:"invalidate,omitzero"`
	Resync     *CatalogResync `json:"resync,omitzero"`
}

func (e CatalogEvent) Affects(names ...TopicName) bool {
	if e.Resync != nil {
		return slices.ContainsFunc(e.Resync.Topics, func(topic Topic) bool { return slices.Contains(names, topic.Name) })
	}
	return e.Invalidate != nil && slices.Contains(names, e.Invalidate.Topic.Name)
}

// SessionID identifies the affected Session when the event narrows the
// change to one. An empty ID means to refresh the subscribed scope.
func (e CatalogEvent) SessionID() string {
	if e.Invalidate == nil {
		return ""
	}
	if ref := e.Invalidate.Ref; ref != nil && ref.Type == "Session" {
		return ref.ID
	}
	return e.Invalidate.Topic.SessionID
}

func (t Topic) Equal(other Topic) bool {
	return t.Name == other.Name && t.SessionID == other.SessionID && t.ProjectID == other.ProjectID &&
		t.WorkspaceID == other.WorkspaceID && t.WatchID == other.WatchID &&
		sameSource(t.Source, other.Source) && slices.Equal(t.Paths, other.Paths)
}
