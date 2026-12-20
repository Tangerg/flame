package sessions

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	json "encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/Tangerg/flame/runtime/internal/application/operation"
	"github.com/Tangerg/flame/runtime/internal/domain/modelref"
	"github.com/Tangerg/flame/runtime/internal/domain/run/accounting"
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/Tangerg/flame/sdk/go/instant"
	"github.com/Tangerg/flame/sdk/go/pagination"
	"github.com/samber/lo"
)

var ErrUsageRange = errors.New("sessions: invalid usage range")

type usageSource interface {
	VisitEndpointInvocations(context.Context, identity.SessionID, time.Time, time.Time, func(modelref.EndpointObservation) error) error
}

type UsageFilter struct {
	SessionID       identity.SessionID
	ProjectID       identity.ProjectID
	RunID           identity.RunID
	Provider, Model string
	From, Until     time.Time
	Zone            string
	GroupBy         []string
}

type UsageKey struct {
	Day, Provider, Model, Origin, SessionID, ProjectID string
}

func (k UsageKey) compare(other UsageKey) int {
	return cmp.Or(cmp.Compare(k.Day, other.Day), cmp.Compare(k.Provider, other.Provider),
		cmp.Compare(k.Model, other.Model), cmp.Compare(k.Origin, other.Origin),
		cmp.Compare(k.SessionID, other.SessionID), cmp.Compare(k.ProjectID, other.ProjectID))
}

func (f UsageFilter) includes(call modelref.EndpointUsage) bool {
	return (f.RunID.IsZero() || f.RunID == call.RunID) &&
		(f.ProjectID.IsZero() || f.ProjectID == call.ProjectID) &&
		(f.Provider == "" || call.Model.Provider() == f.Provider) &&
		(f.Model == "" || call.Model.Model() == f.Model)
}

func (f UsageFilter) key(call modelref.EndpointUsage, zone *time.Location) UsageKey {
	var key UsageKey
	for _, dim := range f.GroupBy {
		switch dim {
		case "day":
			key.Day = call.StartedAt.In(zone).Format(time.DateOnly)
		case "provider":
			key.Provider = call.Model.Provider()
		case "model":
			key.Model = call.Model.Model()
		case "origin":
			key.Origin = string(call.Origin)
		case "session":
			key.SessionID = call.SessionID.String()
		case "project":
			key.ProjectID = call.ProjectID.String()
		}
	}
	return key
}

type UsageBucket struct {
	UsageKey
	Calls                                                   int
	Possible, Settled, Failed, Unknown, Reported, Estimated int
	Tokens                                                  accounting.Tokens
	Estimate                                                accounting.Cost
}

type UsageReport struct {
	Page              pagination.Page[UsageBucket]
	Totals            UsageBucket
	ObservedAt, Until time.Time
	Zone              string
	Sessions, Runs    int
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

func (r *UsageReporter) Report(ctx context.Context, f UsageFilter, limit int, cursor string) (UsageReport, error) {
	const namespace = "usage.report"
	var report UsageReport
	if f.Zone == "" {
		f.Zone = "UTC"
	}
	zone, err := time.LoadLocation(f.Zone)
	if err != nil || f.Zone == "Local" || instant.Validate(f.From, f.Until) != nil {
		return report, ErrUsageRange
	}
	filters := []string{operation.ScopedKey(ctx, namespace), f.SessionID.String(), f.ProjectID.String(), f.RunID.String(), f.Provider, f.Model, f.From.UTC().Format(time.RFC3339Nano), f.Until.UTC().Format(time.RFC3339Nano), f.Zone}
	filters = append(filters, f.GroupBy...)
	key, err := pagination.Decode(cursor, namespace, filters)
	if err != nil {
		return report, err
	}
	report.ObservedAt = r.now().UTC()
	var start UsageKey
	if key != nil {
		if len(key) != 3 {
			return report, pagination.ErrInvalidCursor
		}
		at, err := time.Parse(time.RFC3339Nano, key[0])
		if err != nil || at.After(report.ObservedAt) || instant.Validate(at) != nil || json.Unmarshal([]byte(key[1]), &start) != nil {
			return report, pagination.ErrInvalidCursor
		}
		report.ObservedAt = at
	}
	report.Zone = f.Zone
	report.Until = f.Until
	if report.Until.IsZero() {
		report.Until = report.ObservedAt
	}
	if !f.From.IsZero() && !f.From.Before(report.Until) {
		return report, ErrUsageRange
	}
	groups := map[UsageKey]*usageAccumulator{}
	sessions := map[identity.SessionID]struct{}{}
	runs := map[identity.RunID]struct{}{}
	total := newAccumulator(UsageKey{})
	// A late settlement can change a bucket without moving its start time.
	// Reject that continuation so one report cannot mix two sets of evidence.
	digest := sha256.New()
	err = r.source.VisitEndpointInvocations(ctx, f.SessionID, f.From, report.Until, func(observation modelref.EndpointObservation) error {
		call, err := observation.Usage()
		if err != nil {
			return err
		}
		if !f.includes(call) {
			return nil
		}
		if !call.SessionID.IsZero() {
			sessions[call.SessionID] = struct{}{}
		}
		if !call.RunID.IsZero() {
			runs[call.RunID] = struct{}{}
		}
		if err := total.add(call); err != nil {
			return err
		}
		if len(f.GroupBy) == 0 {
			return nil
		}
		fmt.Fprintf(digest, "%s:%s\n", call.ID, call.State)
		k := f.key(call, zone)
		if groups[k] == nil {
			groups[k] = newAccumulator(k)
		}
		return groups[k].add(call)
	})
	if err != nil {
		return report, err
	}
	report.Sessions, report.Runs = len(sessions), len(runs)
	report.Totals = total.bucket
	seal := hex.EncodeToString(digest.Sum(nil))
	keys := slices.SortedFunc(maps.Keys(groups), UsageKey.compare)
	if key != nil {
		index, found := slices.BinarySearchFunc(keys, start, UsageKey.compare)
		if !found || seal != key[2] {
			return report, pagination.ErrInvalidCursor
		}
		keys = keys[index+1:]
	}
	if len(keys) > limit {
		keys = keys[:limit]
		encoded, err := json.Marshal(keys[len(keys)-1])
		if err != nil {
			return report, err
		}
		report.Page.NextCursor, err = pagination.Encode(namespace, filters, []string{report.ObservedAt.Format(time.RFC3339Nano), string(encoded), seal})
		if err != nil {
			return report, err
		}
	}
	for _, k := range keys {
		report.Page.Rows = append(report.Page.Rows, groups[k].bucket)
	}
	return report, nil
}

type usageAccumulator struct {
	bucket UsageBucket
	calls  map[string]struct{}
}

func newAccumulator(key UsageKey) *usageAccumulator {
	return &usageAccumulator{bucket: UsageBucket{UsageKey: key}, calls: make(map[string]struct{})}
}

func (u *usageAccumulator) add(call modelref.EndpointUsage) error {
	u.calls[call.CallerID] = struct{}{}
	b := &u.bucket
	b.Calls = len(u.calls)
	b.Possible++
	switch call.State {
	case modelref.InvocationCompleted:
		b.Settled++
	case modelref.InvocationFailed:
		b.Failed++
	case modelref.InvocationUnknown:
		b.Unknown++
	case modelref.InvocationStarted:
	default:
		return errors.New("sessions: unknown endpoint outcome")
	}
	if call.Tokens != nil {
		tokens, err := b.Tokens.Add(*call.Tokens)
		if err != nil {
			return err
		}
		b.Tokens = tokens
		b.Reported++
	}
	// The endpoint records the captured catalog price. No provider currently
	// reports a bill, including when the estimated price is exactly zero.
	if _, ok := call.Cost.NanoUSD(); ok {
		if b.Estimated == 0 {
			b.Estimate = call.Cost
		} else {
			sum, err := b.Estimate.Add(call.Cost)
			if err != nil {
				return err
			}
			b.Estimate = sum
		}
		b.Estimated++
	}
	return nil
}
