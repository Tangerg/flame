package session

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/identity"
)

const MaximumCatalogSearchCharacters = 1024

type catalogFilterKind uint8

const (
	allCatalogEntries catalogFilterKind = iota + 1
	filteredCatalogEntries
)

// A filtered catalog carries at least one criterion; the closed kind keeps the
// zero value from reading as "all entries".
type CatalogFilter struct {
	favorite       *bool
	activity       Activity
	hasFailedChild *bool
	kind           catalogFilterKind
	search         string
	idPrefix       string
	workspace      string
	project        identity.ProjectID
}

func AllCatalogEntries() CatalogFilter { return CatalogFilter{kind: allCatalogEntries} }

type Activity string

const (
	ActivityRunning    Activity = "running"
	ActivityWaiting    Activity = "waiting"
	ActivityIdle       Activity = "idle"
	ActivityStopping   Activity = "stopping"
	ActivityRecovering Activity = "recovering"
)

type CatalogCriteria struct {
	Favorite       *bool
	Activity       Activity
	HasFailedChild *bool
	Search         string
	IDPrefix       string
	WorkspaceID    string
	Project        identity.ProjectID
}

func NewCatalogFilter(criteria CatalogCriteria) (CatalogFilter, error) {
	normalizedSearch, err := NormalizeCatalogText(strings.TrimSpace(criteria.Search))
	if err != nil {
		return CatalogFilter{}, fmt.Errorf("session: catalog search: %w", err)
	}
	if utf8.RuneCountInString(normalizedSearch) > MaximumCatalogSearchCharacters {
		return CatalogFilter{}, fmt.Errorf(
			"session: catalog search exceeds %d characters",
			MaximumCatalogSearchCharacters,
		)
	}
	if criteria.IDPrefix != "" {
		if err := identity.ValidateText(criteria.IDPrefix, identity.MaximumResourceCharacters); err != nil {
			return CatalogFilter{}, fmt.Errorf("session: catalog identity prefix: %w", err)
		}
	}
	workspaceID := criteria.WorkspaceID
	if workspaceID != "" {
		if err := identity.ValidateText(workspaceID, identity.MaximumResourceCharacters); err != nil {
			return CatalogFilter{}, err
		}
	}
	switch criteria.Activity {
	case "", ActivityIdle, ActivityWaiting, ActivityRunning, ActivityStopping, ActivityRecovering:
	default:
		return CatalogFilter{}, errors.New("session: unknown catalog activity")
	}
	if normalizedSearch == "" && criteria.IDPrefix == "" && workspaceID == "" && criteria.Project.IsZero() &&
		criteria.Favorite == nil && criteria.Activity == "" && criteria.HasFailedChild == nil {
		return CatalogFilter{}, errors.New("session: filtered catalog requires a criterion")
	}
	return CatalogFilter{
		kind: filteredCatalogEntries, search: normalizedSearch, idPrefix: criteria.IDPrefix,
		workspace: workspaceID, project: criteria.Project, activity: criteria.Activity,
		favorite: copyCriterion(criteria.Favorite), hasFailedChild: copyCriterion(criteria.HasFailedChild),
	}, nil
}

func NormalizeCatalogText(value string) (string, error) {
	if !utf8.ValidString(value) {
		return "", errors.New("text is not valid UTF-8")
	}
	if strings.ContainsRune(value, 0) {
		return "", errors.New("text contains NUL")
	}
	return strings.ToLower(value), nil
}

func (f CatalogFilter) Validate() error {
	switch f.kind {
	case allCatalogEntries, filteredCatalogEntries:
		return nil
	default:
		return errors.New("session: catalog filter mode is unknown")
	}
}

func (f CatalogFilter) Search() (string, bool) { return f.search, f.search != "" }

func (f CatalogFilter) IDPrefix() (string, bool) { return f.idPrefix, f.idPrefix != "" }

func (f CatalogFilter) WorkspaceID() (string, bool) { return f.workspace, f.workspace != "" }

func (f CatalogFilter) Project() (identity.ProjectID, bool) { return f.project, !f.project.IsZero() }

func copyCriterion(value *bool) *bool {
	if value == nil {
		return nil
	}
	return new(*value)
}

func (f CatalogFilter) Favorite() *bool       { return copyCriterion(f.favorite) }
func (f CatalogFilter) Activity() Activity    { return f.activity }
func (f CatalogFilter) HasFailedChild() *bool { return copyCriterion(f.hasFailedChild) }

func (f CatalogFilter) CursorIdentity() []string {
	boolean := func(value *bool) string {
		if value == nil {
			return ""
		}
		return strconv.FormatBool(*value)
	}
	return []string{f.search, f.idPrefix, f.workspace, f.project.String(), boolean(f.favorite), string(f.activity), boolean(f.hasFailedChild)}
}

type CatalogAnchor struct {
	favorite       bool
	lastActivityAt time.Time
	id             identity.SessionID
}

func NewCatalogAnchor(favorite bool, lastActivityAt time.Time, id identity.SessionID) (CatalogAnchor, error) {
	if lastActivityAt.IsZero() {
		return CatalogAnchor{}, errors.New("session: catalog anchor activity time is required")
	}
	if err := id.Validate(); err != nil {
		return CatalogAnchor{}, fmt.Errorf("session: catalog anchor: %w", err)
	}
	return CatalogAnchor{favorite: favorite, lastActivityAt: lastActivityAt.UTC(), id: id}, nil
}

func (a CatalogAnchor) Validate() error {
	if a.lastActivityAt.IsZero() {
		return errors.New("session: catalog anchor activity time is required")
	}
	return nil
}

func (a CatalogAnchor) Favorite() bool            { return a.favorite }
func (a CatalogAnchor) LastActivityAt() time.Time { return a.lastActivityAt }
func (a CatalogAnchor) ID() identity.SessionID    { return a.id }

type CatalogRead struct {
	filter CatalogFilter
	after  *CatalogAnchor
	limit  int
}

func NewCatalogRead(filter CatalogFilter, after *CatalogAnchor, limit int) (CatalogRead, error) {
	if err := filter.Validate(); err != nil {
		return CatalogRead{}, err
	}
	if limit <= 0 {
		return CatalogRead{}, errors.New("session: catalog read limit must be greater than zero")
	}
	read := CatalogRead{filter: filter, limit: limit}
	if after != nil {
		if err := after.Validate(); err != nil {
			return CatalogRead{}, err
		}
		cloned := *after
		read.after = &cloned
	}
	return read, nil
}

func (r CatalogRead) Validate() error {
	if r.limit <= 0 {
		return errors.New("session: catalog read limit must be greater than zero")
	}
	return r.filter.Validate()
}

func (r CatalogRead) Filter() CatalogFilter { return r.filter }
func (r CatalogRead) Limit() int            { return r.limit }

func (r CatalogRead) After() (CatalogAnchor, bool) {
	if r.after == nil {
		return CatalogAnchor{}, false
	}
	return *r.after, true
}
