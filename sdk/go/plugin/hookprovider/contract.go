package hookprovider

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/Tangerg/flame/sdk/go/extension"
	"github.com/Tangerg/flame/sdk/go/hook"
	plugincontract "github.com/Tangerg/flame/sdk/go/plugin/contract"

	frame "github.com/Tangerg/frame/sdk/go"
)

const (
	MaxCommandInputBytes  = 512 << 10
	MaxCommandOutputBytes = 64 << 10
)

type Discovery struct {
	CWD               string `json:"cwd"`
	RepositoryRoot    string `json:"repositoryRoot"`
	Home              string `json:"home,omitempty"`
	IncludeRepository bool   `json:"includeRepository"`
}

func (d Discovery) Validate() error {
	if !filepath.IsAbs(d.CWD) || !filepath.IsAbs(d.RepositoryRoot) || (d.Home != "" && !filepath.IsAbs(d.Home)) {
		return errors.New("hooks: absolute discovery directories are required")
	}
	relative, err := filepath.Rel(d.RepositoryRoot, d.CWD)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("hooks: directory is outside the captured repository root")
	}
	return nil
}

type Command struct {
	Command       string     `json:"command"`
	CWD           string     `json:"cwd"`
	Input         hook.Input `json:"input"`
	TimeoutMillis int64      `json:"timeoutMillis" jsonschema:"minimum=1"`
}

func (c Command) Validate() error {
	if c.Command == "" || !utf8.ValidString(c.Command) || !filepath.IsAbs(c.CWD) || c.Input.CWD != c.CWD || c.TimeoutMillis <= 0 || c.TimeoutMillis > hook.MaxTimeoutMillis {
		return errors.New("hooks: invalid command envelope")
	}
	return errors.Join(c.Input.ValidateCommandMaterial(), (hook.Hook{Event: c.Input.Event, Command: c.Command, TimeoutMillis: int(c.TimeoutMillis)}).Validate())
}

type FailureKind string

const (
	Failed   FailureKind = "failed"
	Canceled FailureKind = "canceled"
	TimedOut FailureKind = "timedOut"
)

func (FailureKind) JSONSchemaEnum() []string {
	return []string{string(Failed), string(Canceled), string(TimedOut)}
}

type Failure struct {
	Kind    FailureKind `json:"kind"`
	Message string      `json:"message"`
}

type Result struct {
	Decision *hook.CommandDecision `json:"decision,omitzero"`
	Stderr   string                `json:"stderr,omitempty"`
	ExitCode int                   `json:"exitCode"`
	Failure  *Failure              `json:"failure,omitzero"`
}

func (r Result) Validate() error {
	if r.ExitCode == 0 && r.Failure == nil && (r.Decision == nil || !r.Decision.Verdict.Valid()) {
		return errors.New("hooks: successful command requires a valid decision")
	}
	if r.Decision != nil && !r.Decision.Verdict.Valid() {
		return errors.New("hooks: invalid command decision")
	}
	if r.Decision != nil && len(r.Decision.Reason)+len(r.Decision.InjectContext)+len(r.Decision.RewriteArguments) > MaxCommandOutputBytes {
		return errors.New("hooks: command decision exceeds its output envelope")
	}
	if r.Failure != nil && ((r.Failure.Kind != Failed && r.Failure.Kind != Canceled && r.Failure.Kind != TimedOut) || r.Failure.Message == "") {
		return errors.New("hooks: invalid command failure")
	}
	if len(r.Stderr) > MaxCommandOutputBytes {
		return errors.New("hooks: command diagnostics exceed their output envelope")
	}
	return nil
}

const Reference = "flame.hooks.v1"

// InvalidConfigurationCode refuses discovery when a rule file cannot be used.
// The message is for the author of the file: its path, the place and the reason.
const InvalidConfigurationCode = "invalid_configuration"

type Evaluation struct {
	Rules           []hook.Hook `json:"rules"`
	Input           hook.Input  `json:"input"`
	DeclarativeOnly bool        `json:"declarativeOnly,omitzero"`
}

func (e Evaluation) Validate() error {
	if err := hook.ValidateHookCascade(len(e.Rules)); err != nil {
		return err
	}
	if !e.Input.Event.Valid() || !filepath.IsAbs(e.Input.CWD) {
		return errors.New("hooks: invalid event or working directory")
	}
	if err := e.Input.ValidateCommandMaterial(); err != nil {
		return err
	}
	for _, rule := range e.Rules {
		if err := rule.Validate(); err != nil {
			return err
		}
	}
	return nil
}

type Diagnostic struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}
type Advice struct {
	Decision    hook.CommandDecision `json:"decision"`
	Diagnostics []Diagnostic         `json:"diagnostics"`
}

func (a Advice) Validate() error {
	if !a.Decision.Verdict.Valid() || len(a.Diagnostics) > hook.MaxHooksPerCascade {
		return errors.New("hooks: invalid event advice")
	}
	if a.Decision.Verdict == hook.CommandDeny && a.Decision.RewriteArguments != "" {
		return errors.New("hooks: denied event cannot rewrite arguments")
	}
	if len(a.Decision.Reason) > MaxCommandOutputBytes {
		return errors.New("hooks: event reason exceeds capacity")
	}
	for _, diagnostic := range a.Diagnostics {
		if diagnostic.Message == "" || len(diagnostic.Message) > MaxCommandOutputBytes {
			return errors.New("hooks: invalid event diagnostic")
		}
	}
	if len(a.Decision.RewriteArguments) > hook.MaxArgumentsBytes || len(a.Decision.InjectContext) > hook.MaxHooksPerCascade*MaxCommandOutputBytes {
		return errors.New("hooks: event advice exceeds capacity")
	}
	return nil
}

var discoverMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Discovery, []hook.Hook], frame.MethodConfig{Name: "flame.hooks/discover.v1", Kind: frame.Query, Target: extension.ScopeInstallation, Description: "Read ordered lifecycle rules. Exclude all repository configuration when the Runtime has not admitted its trust."})

func DiscoverMethod() (frame.TypedMethod[Discovery, []hook.Hook], error) { return discoverMethod() }

var evaluateMethod = plugincontract.DeclareMethod(frame.NewTypedMethod[Evaluation, Advice], frame.MethodConfig{Name: "flame.hooks/evaluate.v1", Kind: frame.Command, Target: extension.ScopeInstallation, Description: "Evaluate one captured lifecycle event and return advice. The Runtime retains trust, command material bounds and final authorization."})

func EvaluateMethod() (frame.TypedMethod[Evaluation, Advice], error) { return evaluateMethod() }

var published = plugincontract.DeclareCapability(plugincontract.CapabilityConfig{Reference: Reference, Composition: plugincontract.Selection, Scope: extension.ScopeInstallation}, discoverMethod, evaluateMethod)

func Contract() (*plugincontract.Capability, error) { return published() }
