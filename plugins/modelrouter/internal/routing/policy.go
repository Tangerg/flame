package routing

import (
	json "encoding/json/v2"
	"errors"

	"github.com/Tangerg/flame/sdk/go/errkind"
	"github.com/Tangerg/flame/sdk/go/exactint"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/core/chat"
	"github.com/Tangerg/scope/jsonschema"
)

var (
	ErrInvalidPolicy    = errkind.New("model router: invalid policy")
	ErrRevisionConflict = errors.New("model router: policy revision changed")
	ErrRevisionLimit    = errors.New("model router: policy revision exhausted")
)

const MaxRules = 3

// Rule sends every request of one use to a model. With a ceiling it sends only
// the requests that fit it.
type Rule struct {
	Use       flamemodel.Use       `json:"use"`
	Selection flamemodel.Selection `json:"selection"`
	Ceiling   *Ceiling             `json:"ceiling,omitzero"`
}

type Ceiling struct {
	MaxRequestBytes int64 `json:"maxRequestBytes" jsonschema:"minimum=1"`
	MaxOutputTokens int64 `json:"maxOutputTokens" jsonschema:"minimum=1"`
}

// A conversation outgrows the request that opens it, so its first request says
// nothing about the ones that follow.
func (c Ceiling) validate(use flamemodel.Use) error {
	if use == flamemodel.Interaction {
		return errors.New("model router: a conversation has no ceiling")
	}
	if c.MaxRequestBytes <= 0 || c.MaxOutputTokens <= 0 {
		return errors.New("model router: a ceiling requires positive limits")
	}
	return nil
}

func (c Ceiling) admits(request *chat.Request) (bool, error) {
	if output := request.Options.MaxOutputTokens; output == nil || *output > c.MaxOutputTokens {
		return false, nil
	}
	encoded, err := json.Marshal(request)
	return err == nil && int64(len(encoded)) <= c.MaxRequestBytes, err
}

type Snapshot struct {
	Revision int64  `json:"revision" jsonschema:"minimum=1"`
	Rules    []Rule `json:"rules"`
}

func (Snapshot) JSONSchemaConstraints() jsonschema.Constraints {
	return jsonschema.Constraints{Properties: map[string]jsonschema.Constraints{
		"rules": {MaxItems: new(uint64(MaxRules))},
	}}
}

type Policy struct {
	revision int64
	rules    []Rule
}

func NewPolicy() Policy { return Policy{revision: 1, rules: []Rule{}} }

func Restore(snapshot Snapshot) (Policy, error) {
	if snapshot.Revision < 1 || snapshot.Revision > exactint.Maximum || snapshot.Rules == nil || len(snapshot.Rules) > MaxRules {
		return Policy{}, ErrInvalidPolicy
	}
	seen := make(map[flamemodel.Use]bool, len(snapshot.Rules))
	for _, rule := range snapshot.Rules {
		if seen[rule.Use] {
			return Policy{}, ErrInvalidPolicy
		}
		if err := rule.Use.Validate(); err != nil {
			return Policy{}, ErrInvalidPolicy.Wrap(err)
		}
		if err := rule.Selection.ValidateExact(); err != nil {
			return Policy{}, ErrInvalidPolicy.Wrap(err)
		}
		if rule.Ceiling != nil {
			if err := rule.Ceiling.validate(rule.Use); err != nil {
				return Policy{}, ErrInvalidPolicy.Wrap(err)
			}
		}
		seen[rule.Use] = true
	}
	return Policy{revision: snapshot.Revision, rules: cloneRules(snapshot.Rules)}, nil
}

func (p Policy) Snapshot() Snapshot {
	return Snapshot{Revision: p.revision, Rules: cloneRules(p.rules)}
}

func (p Policy) Replace(expected int64, rules []Rule) (Policy, error) {
	if p.revision < 1 {
		return Policy{}, ErrInvalidPolicy
	}
	if expected != p.revision {
		return Policy{}, ErrRevisionConflict
	}
	if p.revision == exactint.Maximum {
		return Policy{}, ErrRevisionLimit
	}
	return Restore(Snapshot{Revision: p.revision + 1, Rules: rules})
}

func (p Policy) Select(use flamemodel.Use, proposed flamemodel.Selection, request *chat.Request) (flamemodel.Selection, error) {
	if p.revision < 1 {
		return flamemodel.Selection{}, ErrInvalidPolicy
	}
	for _, rule := range p.rules {
		if rule.Use != use {
			continue
		}
		if rule.Ceiling == nil {
			return rule.Selection, nil
		}
		admitted, err := rule.Ceiling.admits(request)
		if err != nil {
			return flamemodel.Selection{}, err
		}
		if admitted {
			return rule.Selection, nil
		}
	}
	return proposed, nil
}

func cloneRules(rules []Rule) []Rule {
	result := make([]Rule, len(rules))
	for i, rule := range rules {
		result[i] = rule
		if rule.Ceiling != nil {
			result[i].Ceiling = new(*rule.Ceiling)
		}
	}
	return result
}
