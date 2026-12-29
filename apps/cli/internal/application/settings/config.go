package settings

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	localruntime "github.com/Tangerg/flame/packages/local-runtime"
	"github.com/Tangerg/flame/sdk/go/identity"
	flamemodel "github.com/Tangerg/flame/sdk/go/model"
	"github.com/Tangerg/scope/httpguard"
)

const defaultTranscriptRetain = 24

type Action string

const (
	ActionSend            Action = "send"
	ActionMultiline       Action = "multiline"
	ActionSteer           Action = "steer"
	ActionJump            Action = "jump"
	ActionSidebar         Action = "sidebar"
	ActionPlan            Action = "plan"
	ActionLiveOutput      Action = "live-output"
	ActionNewline         Action = "newline"
	ActionCancelRun       Action = "cancel-run"
	ActionQuit            Action = "quit"
	ActionCommandPalette  Action = "command-palette"
	ActionShortcuts       Action = "shortcuts"
	ActionSessions        Action = "sessions"
	ActionDashboard       Action = "dashboard"
	ActionTimeline        Action = "timeline"
	ActionSearch          Action = "search"
	ActionManageQueue     Action = "manage-queue"
	ActionChooseModel     Action = "choose-model"
	ActionApprovalMode    Action = "approval-mode"
	ActionToggleDetails   Action = "toggle-details"
	ActionHistoryPrevious Action = "history-previous"
	ActionHistoryNext     Action = "history-next"
	ActionPromptHistory   Action = "prompt-history"
	ActionAttachFile      Action = "attach-file"
	ActionAttachments     Action = "attachments"
	ActionStashPrompt     Action = "stash-prompt"
	ActionNewSession      Action = "new-session"
	ActionNextMatch       Action = "next-match"
	ActionPreviousMatch   Action = "previous-match"
	ActionScrollPageUp    Action = "scroll-page-up"
	ActionScrollPageDown  Action = "scroll-page-down"
	ActionScrollTop       Action = "scroll-top"
	ActionScrollBottom    Action = "scroll-bottom"
	ActionExternalEditor  Action = "external-editor"
	ActionVoice           Action = "voice"
)

type Config struct {
	Runtime  Runtime             `json:"runtime" mapstructure:"runtime"`
	Provider string              `json:"provider" mapstructure:"provider"`
	Model    string              `json:"model"    mapstructure:"model"`
	Approval Approval            `json:"approval" mapstructure:"approval"`
	UI       UI                  `json:"ui"       mapstructure:"ui"`
	Plugins  Plugins             `json:"plugins"  mapstructure:"plugins"`
	Keys     map[Action][]string `json:"keys"     mapstructure:"keys"`
}

type Runtime struct {
	Endpoint string `json:"endpoint" mapstructure:"endpoint"`
}

// OnThisMachine reports that a path means the same folder to the Runtime and to
// this process.
func (r Runtime) OnThisMachine() bool {
	endpoint, err := httpguard.ParseEndpoint(r.Endpoint)
	return err == nil && endpoint.Loopback()
}

func (r Runtime) Validate() error {
	endpoint, err := httpguard.ParseEndpoint(r.Endpoint)
	if err != nil || endpoint.HasQuery() || endpoint.HasFragment() {
		return Unusable("runtime.endpoint", "must be an address such as "+localruntime.DefaultOrigin+", without credentials, query or fragment")
	}
	return nil
}

type Approval struct {
	Remember RememberPreference `json:"remember" mapstructure:"remember"`
}

type RememberPreference string

const (
	RememberNone      RememberPreference = "none"
	RememberSession   RememberPreference = "session"
	RememberWorkspace RememberPreference = "workspace"
	RememberGlobal    RememberPreference = "global"
)

type UI struct {
	Mouse            bool `json:"mouse"             mapstructure:"mouse"`
	Notifications    bool `json:"notifications"     mapstructure:"notifications"`
	ToolDetails      bool `json:"toolDetails"       mapstructure:"tool-details"`
	VimMode          bool `json:"vimMode"           mapstructure:"vim-mode"`
	TranscriptRetain int  `json:"transcriptRetain"  mapstructure:"transcript-retain"`
}

type Plugins struct {
	Directories []string `json:"directories" mapstructure:"directories"`
}

// User-sideloaded plugins live in the home authored directory, which does not move
// with a relocated product root.
func DefaultPluginDirectory(home string) string {
	return filepath.Join(home, identity.AuthoredDirectory, "plugins")
}

func Default() Config {
	return Config{
		Runtime:  Runtime{Endpoint: localruntime.DefaultOrigin},
		Approval: Approval{Remember: RememberNone},
		UI:       UI{Mouse: true, Notifications: true, ToolDetails: false, TranscriptRetain: defaultTranscriptRetain},
		Keys: map[Action][]string{
			ActionSend:            {"enter"},
			ActionMultiline:       {"f2"},
			ActionSteer:           {"ctrl+enter"},
			ActionJump:            {"ctrl+t"},
			ActionSidebar:         {"f6"},
			ActionPlan:            {"f7"},
			ActionLiveOutput:      {"f9"},
			ActionNewline:         {"shift+enter", "alt+enter"},
			ActionCancelRun:       {"ctrl+c"},
			ActionQuit:            {"ctrl+q", "ctrl+d"},
			ActionCommandPalette:  {"ctrl+p"},
			ActionShortcuts:       {"ctrl+x"},
			ActionSessions:        {"ctrl+r"},
			ActionDashboard:       {"ctrl+\\"},
			ActionTimeline:        {"ctrl+g"},
			ActionSearch:          {"ctrl+f"},
			ActionManageQueue:     {"ctrl+;"},
			ActionChooseModel:     {"shift+tab"},
			ActionApprovalMode:    {"alt+p"},
			ActionToggleDetails:   {"ctrl+o"},
			ActionHistoryPrevious: {"alt+up"},
			ActionHistoryNext:     {"alt+down"},
			ActionPromptHistory:   {"alt+r"},
			ActionAttachFile:      {"alt+o"},
			ActionAttachments:     {"alt+x"},
			ActionStashPrompt:     {"ctrl+s", "alt+s"},
			ActionNewSession:      {"ctrl+n"},
			ActionNextMatch:       {"f3"},
			ActionPreviousMatch:   {"shift+f3"},
			ActionScrollPageUp:    {"pageup"},
			ActionScrollPageDown:  {"pagedown"},
			ActionScrollTop:       {"ctrl+home"},
			ActionScrollBottom:    {"ctrl+end"},
			ActionExternalEditor:  {"ctrl+e"},
			ActionVoice:           {"f8", "ctrl+space"},
		},
	}
}

// Problem is a value that one setting cannot have, or several together.
type Problem struct {
	Settings []string
	Reason   string
}

func (p Problem) Error() string { return strings.Join(p.Settings, " and ") + " " + p.Reason }

func Unusable(setting, reason string) Problem {
	return Problem{Settings: []string{setting}, Reason: reason}
}

func (c Config) Validate() error {
	var problems []error
	problems = append(problems, c.Runtime.Validate(), c.validateModel())
	problems = append(problems, validateApproval(c.Approval)...)
	problems = append(problems, validateUI(c.UI)...)
	problems = append(problems, validatePluginDirectories(c.Plugins.Directories)...)
	problems = append(problems, validateKeys(c.Keys)...)
	return errors.Join(problems...)
}

func (c Config) validateModel() error {
	_, err := c.RunOptions()
	switch {
	case err == nil:
		return nil
	case errors.Is(err, flamemodel.ErrIncomplete) && c.Model == "":
		return Unusable("provider", "needs a model too")
	case errors.Is(err, flamemodel.ErrIncomplete):
		return Unusable("model", "needs a provider too")
	case errors.Is(err, flamemodel.ErrProviderIdentity):
		return Unusable("provider", "must be a name without spaces")
	default:
		return Unusable("model", "must be a name without spaces")
	}
}

func validateApproval(approval Approval) []error {
	if !slices.Contains([]RememberPreference{RememberNone, RememberSession, RememberWorkspace, RememberGlobal}, approval.Remember) {
		return []error{Unusable("approval.remember", fmt.Sprintf("must be none, session, workspace or global, not %q", approval.Remember))}
	}
	return nil
}

func validateUI(ui UI) []error {
	var problems []error
	if ui.TranscriptRetain < 4 || ui.TranscriptRetain > 500 {
		problems = append(problems, Unusable("ui.transcript-retain", fmt.Sprintf("must be between 4 and 500, not %d", ui.TranscriptRetain)))
	}
	return problems
}

func validatePluginDirectories(directories []string) []error {
	var problems []error
	seen := make(map[string]struct{}, len(directories))
	for _, directory := range directories {
		if strings.TrimSpace(directory) == "" {
			problems = append(problems, Unusable("plugins.directories", "contains an empty path"))
			continue
		}
		if _, duplicate := seen[directory]; duplicate {
			problems = append(problems, Unusable("plugins.directories", fmt.Sprintf("repeats %q", directory)))
		}
		seen[directory] = struct{}{}
	}
	return problems
}

func validateKeys(keys map[Action][]string) []error {
	known := Default().Keys
	var problems []error
	for _, action := range slices.Sorted(maps.Keys(known)) {
		if _, ok := keys[action]; !ok {
			problems = append(problems, Unusable("keys."+string(action), "is missing"))
		}
	}
	for _, action := range slices.Sorted(maps.Keys(keys)) {
		bindings := keys[action]
		if _, ok := known[action]; !ok {
			problems = append(problems, Unusable("keys."+string(action), "is not an action"))
		}
		if len(bindings) == 0 {
			problems = append(problems, Unusable("keys."+string(action), "has no keys"))
		}
		for _, binding := range bindings {
			if strings.TrimSpace(binding) == "" {
				problems = append(problems, Unusable("keys."+string(action), "contains an empty key"))
			}
		}
	}
	return problems
}

func (c Config) RunOptions() (authoring.RunOptions, error) {
	options := authoring.RunOptions{Provider: c.Provider, Model: c.Model}
	return options, options.Validate()
}

func (c Config) Clone() Config {
	out := c
	out.Plugins.Directories = slices.Clone(c.Plugins.Directories)
	out.Keys = make(map[Action][]string, len(c.Keys))
	for action, bindings := range c.Keys {
		out.Keys[action] = slices.Clone(bindings)
	}
	return out
}
