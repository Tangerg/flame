package runs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Tangerg/flame/sdk/go/identity"

	"github.com/Tangerg/flame/runtime/internal/application/invalidation"
	"github.com/Tangerg/flame/runtime/internal/application/ownership"
	"github.com/Tangerg/flame/runtime/internal/application/taskgroup"
	"github.com/Tangerg/flame/runtime/internal/application/workspace"
	"github.com/samber/lo"
)

type Segments struct {
	registry     registry
	tasks        taskgroup.Group
	epoch        replayEpoch
	retention    Retention
	observations ExecutionObserver
	releases     ExecutionReleaser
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
	Finalizer     SegmentFinalizer
	Runs          Projection
	ToolAttempts  openToolInvocationReader
	Admissions    *ownership.Gate
	Now           func() time.Time
	Retention     Retention
	NewRunID      func() identity.RunID
	NewSegmentID  func() identity.SegmentID
	Invalidations invalidation.Publish
}

type openToolInvocationReader interface {
	ListOpenToolInvocations(context.Context) ([]OpenToolInvocation, error)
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
	if deps.Retention.MaxEvents <= 0 || deps.Retention.MaxBytes <= 0 {
		return nil, errors.New("runs: replay retention budgets must be positive")
	}
	return &Segments{
		registry:     registry{runs: make(map[identity.RunID]liveSegment)},
		observations: deps.Observations,
		releases:     deps.Releases,
		finalizer:    deps.Finalizer,
		childStarts:  deps.ChildStarts,
		retention:    deps.Retention,
		epoch:        newReplayEpoch(),
		runs:         deps.Runs,
		toolAttempts: deps.ToolAttempts,
		admission:    deps.Admissions,
		publications: newRunPublications(deps.Publication, deps.Invalidations, deps.Now),
		newRunID:     deps.NewRunID,
		newSegmentID: deps.NewSegmentID,
	}, nil
}
