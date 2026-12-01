package terminal

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	"github.com/Tangerg/flame/apps/cli/internal/application/agent/session"
	"github.com/Tangerg/flame/apps/cli/internal/application/changefeed"
	"github.com/Tangerg/flame/apps/cli/internal/application/extensions"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	flameauthoring "github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/packages/go-sdk/protocol"
	"github.com/Tangerg/oolong/ui/core/program"
	"github.com/Tangerg/oolong/ui/core/scene"
	"github.com/Tangerg/oolong/ui/kit"
)

// Every Runtime service is required; the negotiated RuntimeProfile alone
// decides which of them the Runtime supports.
type Config struct {
	Runtime          Runtime
	RuntimeProfile   RuntimeProfile
	Workspaces       Workspaces
	Changes          changefeed.Source
	Transfers        session.TransferService
	Usage            Usage
	ModelConfig      ModelConfiguration
	Goals            Goals
	Skills           Skills
	MCP              MCPManagement
	Plugins          Plugins
	DiagnosticTools  DiagnosticTools
	AuthoringContext AuthoringContext
	Hooks            Hooks
	Feedback         Feedback
	ClientVersion    string
	SessionID        string
	Workspace        string
	InitialPrompt    string
	PluginSources    []extensions.Source
	Settings         settings.Config
	OpenWorkbench    func() (*workbench.Store, error)
	LocalDirectory   string
}

func (c Config) validate() error {
	for _, required := range []struct {
		name  string
		value any
	}{
		{"Runtime", c.Runtime}, {"RuntimeProfile", c.RuntimeProfile}, {"Workspaces", c.Workspaces},
		{"Changes", c.Changes}, {"Transfers", c.Transfers}, {"Usage", c.Usage}, {"ModelConfig", c.ModelConfig},
		{"Goals", c.Goals}, {"Skills", c.Skills}, {"MCP", c.MCP}, {"Plugins", c.Plugins},
		{"DiagnosticTools", c.DiagnosticTools}, {"AuthoringContext", c.AuthoringContext},
		{"Hooks", c.Hooks}, {"Feedback", c.Feedback},
	} {
		if required.value == nil {
			return fmt.Errorf("terminal: %s is required", required.name)
		}
	}
	if c.OpenWorkbench == nil {
		return errors.New("terminal: OpenWorkbench is required")
	}
	return nil
}

func runScreen(ctx context.Context, cfg Config, host program.Host) (runErr error) {
	if err := cfg.validate(); err != nil {
		return err
	}
	prepared, err := prepareSession(ctx, cfg)
	if err != nil {
		return err
	}
	defer func() { runErr = errors.Join(runErr, prepared.workbench.Close()) }()

	if prepared.runtimeProfile.Supports(protocol.FeaturePlugins) {
		prepared.pluginViews, err = readPluginViewCatalog(ctx, cfg.Plugins)
		if err != nil {
			prepared.pluginViews.problems = []error{err}
		}
	}

	extensionHost := extensions.NewHost()
	defer func() { runErr = errors.Join(runErr, extensionHost.Close()) }()
	discovered, err := extensions.Discover(ctx, cfg.PluginSources...)
	if err != nil {
		return err
	}
	results, err := extensionHost.Activate(discovered.Plugins)
	if err != nil {
		return err
	}

	images, _ := host.(program.ImageHost)
	var active *app
	prompts := prepared.workbench.Queue()
	screen, err := program.NewScreen(program.ScreenConfig{
		Build: func(loop *program.Runtime) (scene.Element, error) {
			started, err := startApp(ctx, loop, images, cfg, prepared, extensionHost, discovered, results, prompts)
			if err != nil {
				return scene.Element{}, err
			}
			active = started
			return active.Element(), nil
		},
		Config: program.Config{Host: host},
	})
	if err != nil {
		return err
	}
	err = screen.Run(ctx)
	if active != nil {
		err = errors.Join(err, active.Close(ctx))
	}
	return err
}

func startApp(
	ctx context.Context,
	loop *program.Runtime,
	images program.ImageHost,
	cfg Config,
	prepared preparedSession,
	extensionHost *extensions.Host,
	discovered extensions.Discovery,
	results []extensions.LifecycleResult,
	prompts *workbench.Queue,
) (*app, error) {
	selected := prepared.opened.snapshot.Session
	activated, err := prepared.workbench.ActivateSession(workbench.SessionActivation{
		SessionID: selected.ID, WorkspacePath: selected.Workspace.Path,
		InitialDraft: flameauthoring.Message{Text: cfg.InitialPrompt},
	})
	if err != nil {
		return nil, fmt.Errorf("activate session authoring state: %w", err)
	}
	active, err := newApp(loop, appConfig{images: images,
		context: ctx, runtime: cfg.Runtime, runtimeProfile: prepared.runtimeProfile, replayPolicy: prepared.replayPolicy,
		workspaces: cfg.Workspaces, changes: cfg.Changes, transfers: cfg.Transfers,
		usage: cfg.Usage, modelConfig: cfg.ModelConfig, goals: cfg.Goals, skills: cfg.Skills,
		mcp: cfg.MCP, plugins: cfg.Plugins, pluginViews: prepared.pluginViews,
		diagnosticTools: cfg.DiagnosticTools, authoringContext: cfg.AuthoringContext,
		hooks: cfg.Hooks, feedback: cfg.Feedback,
		snapshot: prepared.opened.snapshot, clientVersion: cfg.ClientVersion,
		pluginHost: extensionHost, pluginIssues: discovered.Issues,
		attachments: prepared.attachments,
		settings:    prepared.settings,
		options:     prepared.options, keyBindings: prepared.keyBindings, queue: prompts,
		workbench: prepared.workbench, initialDraft: activated.Draft, editor: prepared.editor,
		recoveredSteer: prepared.opened.steer,
		localDirectory: cfg.LocalDirectory,
	})
	if err != nil {
		return nil, err
	}
	var rollbackNotice string
	if activated.Rollback != nil {
		rollbackNotice = rollbackRecoveryNotice(*activated.Rollback)
	}
	active.announceStartup(append(prepared.opened.recoveryNotices(),
		rollbackNotice,
		unloadedPluginsNotice(results, discovered.Issues),
		pendingInstalledCommandsNotice(prepared.workbench),
	)...)
	for _, problem := range prepared.pluginViews.problems {
		active.message(problem.Error())
	}
	active.reportWorkbenchIssue(workbenchSteerOutbox, prepared.opened.steerIssue)
	if err := loop.Dispatcher().Post(func() { active.shell.FocusPrompt() }); err != nil {
		return nil, err
	}
	return active, nil
}

func pendingInstalledCommandsNotice(store *workbench.Store) string {
	commands := store.PendingInstalledCommands()
	if len(commands) == 0 {
		return ""
	}
	intents := make([]string, 0, len(commands))
	for _, command := range commands {
		intents = append(intents, command.Intent)
	}
	return "unconfirmed plugin commands · " + strings.Join(intents, ", ")
}

type preparedSession struct {
	opened         openedSession
	runtimeProfile RuntimeProfile
	replayPolicy   mutation.ReplayPolicy
	attachments    *attachment.Resolver
	keyBindings    keyBindings
	settings       settings.Config
	pluginViews    pluginViewCatalog

	options   flameauthoring.RunOptions
	workbench *workbench.Store
	editor    *draftEditor
}

func prepareSession(ctx context.Context, cfg Config) (preparedSession, error) {
	configured, bindings, err := validatedSessionConfig(cfg)
	if err != nil {
		return preparedSession{}, err
	}
	replayPolicy, err := mutation.NewReplayPolicy(cfg.RuntimeProfile.IdempotencyLimits(), time.Now)
	if err != nil {
		return preparedSession{}, fmt.Errorf("session command replay policy: %w", err)
	}
	authoring, err := cfg.OpenWorkbench()
	if err != nil {
		return preparedSession{}, fmt.Errorf("open CLI workbench: %w", err)
	}
	if authoring == nil {
		return preparedSession{}, errors.New("session: workbench factory returned no authoring store")
	}
	prepared, err := openPreparedSession(ctx, cfg, configured, bindings, authoring, replayPolicy)
	if err != nil {
		return preparedSession{}, errors.Join(err, authoring.Close())
	}
	return prepared, nil
}

func validatedSessionConfig(cfg Config) (settings.Config, keyBindings, error) {
	if cfg.LocalDirectory != "" && !filepath.IsAbs(cfg.LocalDirectory) {
		return settings.Config{}, keyBindings{}, errors.New("session local directory is not absolute")
	}
	configured := cfg.Settings.Clone()
	if err := configured.Validate(); err != nil {
		return settings.Config{}, keyBindings{}, fmt.Errorf("session settings: %w", err)
	}
	bindings, err := configuredKeyBindings(configured)
	if err != nil {
		return settings.Config{}, keyBindings{}, err
	}
	return configured, bindings, nil
}

func openPreparedSession(
	ctx context.Context,
	cfg Config,
	configured settings.Config,
	bindings keyBindings,
	authoring *workbench.Store,
	replayPolicy mutation.ReplayPolicy,
) (preparedSession, error) {
	options, err := configured.RunOptions()
	if err != nil {
		return preparedSession{}, fmt.Errorf("session run options: %w", err)
	}
	opened, err := openTerminalSession(ctx, cfg.Runtime, authoring, replayPolicy, cfg.SessionID, cfg.Workspace)
	if err != nil {
		return preparedSession{}, err
	}
	attachments, err := attachment.New(authoringDirectory(cfg.LocalDirectory, opened.snapshot.Session.Workspace.Path))
	if err != nil {
		return preparedSession{}, fmt.Errorf("session attachments: %w", err)
	}
	editor, err := configuredDraftEditor()
	if err != nil {
		return preparedSession{}, err
	}
	return preparedSession{
		opened: opened, runtimeProfile: cfg.RuntimeProfile, replayPolicy: replayPolicy, attachments: attachments, keyBindings: bindings,
		settings: configured, options: options,
		workbench: authoring, editor: editor,
	}, nil
}

func authoringDirectory(localDirectory, workspace string) string {
	if localDirectory != "" {
		return localDirectory
	}
	return workspace
}

func (a *app) announceStartup(notices ...string) {
	notices = slices.DeleteFunc(notices, func(notice string) bool { return notice == "" })
	switch len(notices) {
	case 0:
	case 1:
		a.message(notices[0])
	default:
		a.transcript.Append(&kit.Entry{Theme: a.transcript.theme, Label: "startup", Body: kit.NewParagraph(strings.Join(notices, "\n"), a.transcript.theme.Text)})
	}
}
