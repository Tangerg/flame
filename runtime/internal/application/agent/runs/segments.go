package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/samber/lo"
)

var errClosed = errors.New("runs: segments closed")

type Segments struct {
	registry     registry
	tasks        taskgroup.Group
	observations ExecutionObserver
	releases     ExecutionReleaser
	namer        SessionNamer
	finalizer    SegmentFinalizer
	childStarts  ChildRunStartCommitter
	runs         Projection
	toolAttempts openToolInvocationReader
	admission    *ownership.Gate
	publications runPublications
	newRunID     func() identity.RunID
	newSegmentID func() identity.SegmentID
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
	ChildStarts   ChildRunStartCommitter
	Namer         SessionNamer
	Finalizer     SegmentFinalizer
	Runs          Projection
	ToolAttempts  openToolInvocationReader
	Admissions    *ownership.Gate
	Now           func() time.Time
	NewRunID      func() identity.RunID
	NewSegmentID  func() identity.SegmentID
	Invalidations invalidation.Publish
}

type openToolInvocationReader interface {
	ListOpenToolInvocations(context.Context) ([]OwnedToolAttempt, error)
}

func NewSegments(deps SegmentDependencies) (*Segments, error) {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"execution observer", deps.Observations},
		{"execution releaser", deps.Releases},
		{"opening committer", deps.Publication.Openings},
		{"event committer", deps.Publication.Events},
		{"tree barrier committer", deps.Publication.Barriers},
		{"workspace change publisher", deps.Publication.FileChanges},
		{"child run start committer", deps.ChildStarts},
		{"session namer", deps.Namer},
		{"segment finalizer", deps.Finalizer},
		{"run projection", deps.Runs},
		{"open Tool invocation reader", deps.ToolAttempts},
		{"admission gate", deps.Admissions},
		{"clock", deps.Now},
		{"run id generator", deps.NewRunID},
		{"segment id generator", deps.NewSegmentID},
		{"invalidations", deps.Invalidations},
	} {
		if lo.IsNil(required.value) {
			return nil, fmt.Errorf("runs: %s is required", required.name)
		}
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
		childStarts:  deps.ChildStarts,
		runs:         deps.Runs,
		toolAttempts: deps.ToolAttempts,
		admission:    deps.Admissions,
		publications: newRunPublications(deps.Publication, deps.Invalidations, deps.Now),
		newRunID:     deps.NewRunID,
		newSegmentID: deps.NewSegmentID,
	}, nil
}

func (s *Segments) BeginShutdown() { s.tasks.Cancel() }

func (s *Segments) AwaitShutdown(ctx context.Context) error {
	return s.tasks.Wait(ctx)
}
