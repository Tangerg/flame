package sessions

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/Tangerg/flame/packages/go-sdk/identity"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/samber/lo"
)

// The callback must not perform storage I/O while the snapshot owns the database
// connection.
type usageSource interface {
	VisitEndpointInvocations(context.Context, identity.SessionID, time.Time, func(modelref.EndpointObservation) error) error
}

type UsageCoverage struct {
	ReportedCalls  int
	PricedCalls    int
	StartedCalls   int
	CompletedCalls int
	FailedCalls    int
	UnknownCalls   int
}

func (c UsageCoverage) Calls() int {
	return c.StartedCalls + c.CompletedCalls + c.FailedCalls + c.UnknownCalls
}

type UsageBucket struct {
	Key          string
	Usage        accounting.Totals
	RecordedCost accounting.Cost
	Coverage     UsageCoverage
}

type UsageReport struct {
	Total        accounting.Totals
	RecordedCost accounting.Cost
	Coverage     UsageCoverage
	ByModel      []UsageBucket
}

type UsageSummary struct {
	UsageReport
	ObservedAt time.Time
	Since      time.Time
	ByProvider []UsageBucket
	ByDay      []UsageBucket
	ByOrigin   []UsageBucket
	ByScope    []UsageBucket
	Sessions   int
	Runs       int
}

type UsageDependencies struct {
	Source usageSource
	Now    func() time.Time
}

type UsageReporter struct {
	source usageSource
	now    func() time.Time
}

func NewUsageReporter(deps UsageDependencies) (*UsageReporter, error) {
	if lo.IsNil(deps.Source) {
		return nil, errors.New("sessions: physical usage source is required")
	}
	if deps.Now == nil {
		return nil, errors.New("sessions: usage clock is required")
	}
	return &UsageReporter{source: deps.Source, now: deps.Now}, nil
}

func (r *UsageReporter) Session(ctx context.Context, sessionID identity.SessionID) (UsageReport, error) {
	if err := sessionID.Validate(); err != nil {
		return UsageReport{}, err
	}
	return r.collect(ctx, sessionID, time.Time{}, nil)
}

func (r *UsageReporter) Summary(ctx context.Context, period UsageSummaryPeriod) (UsageSummary, error) {
	observedAt := r.now().UTC()
	since, err := period.Since(observedAt)
	if err != nil {
		return UsageSummary{}, err
	}
	providers, days, origins, scopes := usageGroups{}, usageGroups{}, usageGroups{}, usageGroups{}
	sessions := map[identity.SessionID]struct{}{}
	runs := map[identity.RunID]struct{}{}
	report, err := r.collect(ctx, identity.SessionID{}, since, func(call modelref.EndpointUsage) error {
		scope := usageScopeUnattached
		if !call.SessionID.IsZero() {
			sessions[call.SessionID] = struct{}{}
			scope = usageScopeSession
		}
		if !call.RunID.IsZero() {
			runs[call.RunID] = struct{}{}
			scope = usageScopeRun
		}
		return addUsage(call, providers.bucket(call.Model.Provider()), days.bucket(call.StartedAt.UTC().Format(time.DateOnly)),
			origins.bucket(string(call.Origin)), scopes.bucket(scope))
	})
	if err != nil {
		return UsageSummary{}, err
	}
	return UsageSummary{
		UsageReport: report, ObservedAt: observedAt, Since: since,
		ByProvider: providers.bySpend(), ByDay: days.byKey(), ByOrigin: origins.byKey(), ByScope: scopes.byKey(),
		Sessions: len(sessions), Runs: len(runs),
	}, nil
}

const (
	usageScopeUnattached = "unattached"
	usageScopeSession    = "session"
	usageScopeRun        = "run"
)

func (r *UsageReporter) collect(ctx context.Context, sessionID identity.SessionID, since time.Time, addSummaryGroups func(modelref.EndpointUsage) error) (UsageReport, error) {
	var total usageAccumulator
	models := usageGroups{}
	err := r.source.VisitEndpointInvocations(ctx, sessionID, since, func(observation modelref.EndpointObservation) error {
		call, err := observation.Usage()
		if err != nil {
			return err
		}
		if err := addUsage(call, &total, models.bucket(call.Model.String())); err != nil {
			return err
		}
		if addSummaryGroups != nil {
			return addSummaryGroups(call)
		}
		return nil
	})
	if err != nil {
		return UsageReport{}, err
	}
	return UsageReport{Total: total.usage(), RecordedCost: total.cost, Coverage: total.coverage, ByModel: models.bySpend()}, nil
}

type usageAccumulator struct {
	tokens   accounting.Tokens
	cost     accounting.Cost
	coverage UsageCoverage
}

func addUsage(call modelref.EndpointUsage, buckets ...*usageAccumulator) error {
	for _, bucket := range buckets {
		if err := bucket.add(call); err != nil {
			return fmt.Errorf("sessions: aggregate endpoint %q: %w", call.ID, err)
		}
	}
	return nil
}

func (u *usageAccumulator) add(call modelref.EndpointUsage) error {
	next := *u
	if next.coverage.Calls() == math.MaxInt {
		return errors.New("usage call count overflows")
	}
	switch call.State {
	case modelref.InvocationStarted:
		next.coverage.StartedCalls++
	case modelref.InvocationCompleted:
		next.coverage.CompletedCalls++
	case modelref.InvocationFailed:
		next.coverage.FailedCalls++
	case modelref.InvocationUnknown:
		next.coverage.UnknownCalls++
	}

	if call.Tokens != nil {
		tokens, err := next.tokens.Add(*call.Tokens)
		if err != nil {
			return err
		}
		next.tokens = tokens
		next.coverage.ReportedCalls++
	}
	if _, priced := call.Cost.NanoUSD(); priced {
		if next.coverage.PricedCalls == 0 {
			next.cost = call.Cost
		} else {
			sum, err := next.cost.Add(call.Cost)
			if err != nil {
				return err
			}
			next.cost = sum
		}
		next.coverage.PricedCalls++
	}
	*u = next
	return nil
}

func (u *usageAccumulator) usage() accounting.Totals {
	value := accounting.Totals{Tokens: u.tokens}
	if u.coverage.PricedCalls == u.coverage.Calls() {
		value.Cost = u.cost
	}
	return value
}

type usageGroups map[string]*usageAccumulator

func (groups usageGroups) bucket(key string) *usageAccumulator {
	value := groups[key]
	if value == nil {
		value = &usageAccumulator{}
		groups[key] = value
	}
	return value
}

func (groups usageGroups) buckets() []UsageBucket {
	result := make([]UsageBucket, 0, len(groups))
	for key, value := range groups {
		result = append(result, UsageBucket{Key: key, Usage: value.usage(), RecordedCost: value.cost, Coverage: value.coverage})
	}
	return result
}

func (groups usageGroups) bySpend() []UsageBucket {
	result := groups.buckets()
	slices.SortFunc(result, func(a, b UsageBucket) int {
		return cmp.Or(cmp.Compare(costOf(b.RecordedCost), costOf(a.RecordedCost)), cmp.Compare(b.Usage.InputTokens, a.Usage.InputTokens), cmp.Compare(a.Key, b.Key))
	})
	return result
}

func (groups usageGroups) byKey() []UsageBucket {
	result := groups.buckets()
	slices.SortFunc(result, func(a, b UsageBucket) int { return cmp.Compare(a.Key, b.Key) })
	return result
}

func costOf(value accounting.Cost) int64 {
	nano, _ := value.NanoUSD()
	return nano
}
