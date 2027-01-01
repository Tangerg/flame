package identity

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"regexp"
	"strings"

	frame "github.com/Tangerg/frame/sdk/go"
)

func requireConstructed(kind, text string) error {
	if text == "" {
		return fmt.Errorf("%s identity is empty", kind)
	}
	return nil
}

type kind interface{ name() string }

type (
	sessionKind struct{}
	runKind     struct{}
	segmentKind struct{}
	itemKind    struct{}
	projectKind struct{}
)

func (sessionKind) name() string { return "session" }
func (runKind) name() string     { return "run" }
func (segmentKind) name() string { return "segment" }
func (itemKind) name() string    { return "item" }
func (projectKind) name() string { return "project" }

type ID[K kind] struct{ text string }

type (
	SessionID = ID[sessionKind]
	RunID     = ID[runKind]
	SegmentID = ID[segmentKind]
	ItemID    = ID[itemKind]
	ProjectID = ID[projectKind]
)

func parseID[K kind](text string) (ID[K], error) {
	var k K
	if err := ValidateResource(k.name(), text, MaximumResourceCharacters); err != nil {
		return ID[K]{}, err
	}
	return ID[K]{text: text}, nil
}

func parseOptionalID[K kind](text string) (ID[K], error) {
	if text == "" {
		return ID[K]{}, nil
	}
	return parseID[K](text)
}

func ParseSession(text string) (SessionID, error) { return parseID[sessionKind](text) }
func ParseRun(text string) (RunID, error)         { return parseID[runKind](text) }
func ParseSegment(text string) (SegmentID, error) { return parseID[segmentKind](text) }
func ParseItem(text string) (ItemID, error)       { return parseID[itemKind](text) }
func ParseProject(text string) (ProjectID, error) { return parseID[projectKind](text) }

func ParseOptionalSession(text string) (SessionID, error) { return parseOptionalID[sessionKind](text) }
func ParseOptionalRun(text string) (RunID, error)         { return parseOptionalID[runKind](text) }
func ParseOptionalItem(text string) (ItemID, error)       { return parseOptionalID[itemKind](text) }
func ParseOptionalProject(text string) (ProjectID, error) { return parseOptionalID[projectKind](text) }

func (id ID[K]) String() string { return id.text }

func (id ID[K]) IsZero() bool { return id.text == "" }

func (id ID[K]) Compare(other ID[K]) int { return strings.Compare(id.text, other.text) }

func (id ID[K]) Validate() error {
	var k K
	return requireConstructed(k.name(), id.text)
}

func (id ID[K]) MarshalText() ([]byte, error) { return []byte(id.text), nil }

func (id *ID[K]) UnmarshalText(text []byte) error {
	return id.set(string(text))
}

func (id *ID[K]) set(text string) error {
	parsed, err := parseOptionalID[K](text)
	if err != nil {
		return err
	}
	*id = parsed
	return nil
}

func (id ID[K]) Value() (driver.Value, error) { return id.text, nil }

func (id *ID[K]) Scan(source any) error {
	switch stored := source.(type) {
	case nil:
		*id = ID[K]{}
		return nil
	case string:
		return id.set(stored)
	case []byte:
		return id.UnmarshalText(stored)
	default:
		var k K
		return fmt.Errorf("%s identity cannot be scanned from %T", k.name(), source)
	}
}

func ValidateSession(text string) error { _, err := ParseSession(text); return err }
func ValidateRun(text string) error     { _, err := ParseRun(text); return err }
func ValidateItem(text string) error    { _, err := ParseItem(text); return err }

// Both expressions apply to one value. This keeps the canonical spelling
// and the nonzero requirement portable across Go and JSON Schema.
var installationIDPatterns = [...]*regexp.Regexp{
	regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`),
	regexp.MustCompile(`[1-9a-f]`),
}

func InstallationIDPatterns() []string {
	patterns := make([]string, len(installationIDPatterns))
	for i, expression := range installationIDPatterns {
		patterns[i] = expression.String()
	}
	return patterns
}

type InstallationID struct{ text string }

func ParseInstallation(text string) (InstallationID, error) {
	for _, expression := range installationIDPatterns {
		if !expression.MatchString(text) {
			return InstallationID{}, errors.New("installation identity must be a canonical nonzero UUID")
		}
	}
	return InstallationID{text: text}, nil
}

func ParseHostInstallation(id frame.InstallationID) (InstallationID, error) {
	return ParseInstallation(string(id))
}

func (i InstallationID) String() string  { return i.text }
func (i InstallationID) Validate() error { return requireConstructed("installation", i.text) }

func (i InstallationID) Host() frame.InstallationID { return frame.InstallationID(i.text) }

func (i InstallationID) MarshalText() ([]byte, error) { return []byte(i.text), nil }

func (i *InstallationID) UnmarshalText(text []byte) error {
	if len(text) == 0 {
		*i = InstallationID{}
		return nil
	}
	parsed, err := ParseInstallation(string(text))
	if err != nil {
		return err
	}
	*i = parsed
	return nil
}
