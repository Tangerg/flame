package runs

import (
	"context"
	"errors"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/runtime/internal/dependency"
	"github.com/Tangerg/flame/sdk/go/identity"
)

var errClosed = errors.New("runs: segments closed")

type Segments struct {
	registry     registry
	tasks        taskgroup.Group
	observations ExecutionObserver
	releases     ExecutionReleaser
	namer        SessionNamer
	finalizer    SegmentFinalizer
	runs         Projection
	toolAttempts openToolInvocationReader
	admission    *ownership.Gate
	publications runPublications
}

type PublicationPorts struct {
	Openings    OpeningCommitter
	Events      EventCommitter
	Barriers    TreeBarrierCommitter
	FileChanges func(workspace.FileChangeNotice)
}

type SegmentDependencies struct {
	Observations  ExecutionObserver
	Releases      ExecutionReleaser
	Publication   PublicationPorts
	Namer         SessionNamer
	Finalizer     SegmentFinalizer
	Runs          Projection
	ToolAttempts  openToolInvocationReader
	Admissions    *ownership.Gate
	Now           func() time.Time
	Invalidations invalidation.Publish
}

type openToolInvocationReader interface {
	ListOpenToolInvocations(context.Context, identity.SessionID) ([]OwnedToolAttempt, error)
}

func NewSegments(deps SegmentDependencies) (*Segments, error) {
	if err := dependency.Require("runs", dependency.Set{
		"execution observer":          deps.Observations,
		"execution releaser":          deps.Releases,
		"opening committer":           deps.Publication.Openings,
		"event committer":             deps.Publication.Events,
		"tree barrier committer":      deps.Publication.Barriers,
		"workspace change publisher":  deps.Publication.FileChanges,
		"session namer":               deps.Namer,
		"segment finalizer":           deps.Finalizer,
		"run projection":              deps.Runs,
		"open tool invocation reader": deps.ToolAttempts,
		"admission gate":              deps.Admissions,
		"clock":                       deps.Now,
		"invalidations":               deps.Invalidations,
	}); err != nil {
		return nil, err
	}
	return &Segments{
		registry: registry{
			owners:        make(map[identity.RunID]*runTreeOwner),
			cancellations: make(map[identity.RunID]*Cancellation),
		},
		observations: deps.Observations,
		releases:     deps.Releases,
		namer:        deps.Namer,
		finalizer:    deps.Finalizer,
		runs:         deps.Runs,
		toolAttempts: deps.ToolAttempts,
		admission:    deps.Admissions,
		publications: newRunPublications(deps.Publication, deps.Invalidations, deps.Now),
	}, nil
}

func (s *Segments) BeginShutdown() { s.tasks.Cancel() }

func (s *Segments) AwaitShutdown(ctx context.Context) error {
	return s.tasks.Wait(ctx)
}
