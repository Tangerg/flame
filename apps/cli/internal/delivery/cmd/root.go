package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/apps/cli/internal/application/workbench"
	"github.com/Tangerg/flame/sdk/go/filesystem"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const developmentVersion = "dev"

var version = developmentVersion

func Version() string {
	switch {
	case version == "" || version == developmentVersion:
		return developmentVersion
	case strings.HasPrefix(version, "v"):
		return version
	default:
		return "v" + version
	}
}

const (
	configIndependentAnnotation = "flame/config-independent"
	annotationSet               = "true"
)

type Dependencies struct {
	OpenRuntime   func(context.Context, settings.Runtime) (Runtime, error)
	StartTerminal func(context.Context, TerminalRequest) error
	OpenWorkbench func(target settings.Runtime, namespace string) (*workbench.Store, error)
}

type TerminalRequest struct {
	Dashboard      bool
	SessionID      string
	Workspace      string
	LocalDirectory string
	InitialPrompt  string
	Settings       settings.Config
}

type runtimeProvider struct {
	open          func(context.Context, settings.Runtime) (Runtime, error)
	openWorkbench func(settings.Runtime, string) (*workbench.Store, error)
	configuration *viper.Viper
	prepare       func(*cobra.Command) error
}

func (r runtimeProvider) Open(cmd *cobra.Command) (Runtime, error) {
	if err := r.prepare(cmd); err != nil {
		return nil, err
	}
	configured, err := readSettings(r.configuration)
	if err != nil {
		return nil, err
	}
	return r.open(cmd.Context(), configured.Runtime)
}

const (
	dashboardCommand = "dashboard"
	groupWork        = "work"
	groupManage      = "manage"
	groupSetup       = "setup"
)

func NewRoot(dependencies Dependencies, agentTransport acp.Transport) (*cobra.Command, error) {
	if dependencies.OpenRuntime == nil || dependencies.StartTerminal == nil || dependencies.OpenWorkbench == nil {
		return nil, errors.New("cli: runtime, terminal and workbench factories are required")
	}
	if agentTransport == nil {
		return nil, errors.New("cli: ACP transport is required")
	}
	v := viper.New()
	loaded := false
	prepare := func(command *cobra.Command) error {
		if loaded {
			return nil
		}
		if err := loadConfig(v, command); err != nil {
			return err
		}
		loaded = true
		return nil
	}
	provider := runtimeProvider{
		configuration: v, prepare: prepare,
		open: dependencies.OpenRuntime, openWorkbench: dependencies.OpenWorkbench,
	}
	root := newRootCommand(v, dependencies.StartTerminal, prepare)
	configureRoot(v, root)
	root.PersistentFlags().StringP(cwdFlag, "C", "", "Local directory for CLI configuration and attachments")
	dashboard := &cobra.Command{
		Use: dashboardCommand, Short: "Open the Agent Dashboard", GroupID: groupWork, Args: cobra.NoArgs, RunE: root.RunE,
	}
	for _, command := range []*cobra.Command{root, dashboard} {
		command.Flags().StringP(sessionFlag, "s", "", "Open an existing session instead of a new one")
		command.Flags().String(workspaceFlag, "", "Workspace path on the selected Runtime (defaults to its workspace)")
		command.MarkFlagsMutuallyExclusive(sessionFlag, workspaceFlag)
	}
	root.AddCommand(dashboard)
	root.AddGroup(
		&cobra.Group{ID: groupWork, Title: "Work:"},
		&cobra.Group{ID: groupManage, Title: "Manage:"},
		&cobra.Group{ID: groupSetup, Title: "Setup:"},
	)
	addRootCommands(root, provider, v, agentTransport)
	return root, nil
}

func newRootCommand(
	v *viper.Viper,
	startTerminal func(context.Context, TerminalRequest) error,
	prepare func(*cobra.Command) error,
) *cobra.Command {
	return &cobra.Command{
		Use:   "flame [prompt...]",
		Short: "Terminal front end for the flame agent runtime",
		Long: "flame drives an agent runtime from the terminal: an interactive session by\n" +
			"default, and one-shot runs for scripts and pipelines. Editors use flame acp.",
		Example: "  # Interactive\n" +
			"  flame\n\n" +
			"  # One-shot run, output written for a person\n" +
			"  flame run \"why is TestCacheExpiry flaky?\"\n\n" +
			"  # One-shot run, output written for a program\n" +
			"  flame run --json \"why is TestCacheExpiry flaky?\" > result.json\n\n" +
			"  # Stream every run event as newline-delimited JSON\n" +
			"  flame run --output-format streaming-json \"trace the flaky test\" > run.ndjson\n\n" +
			"  # Feed a file in as context\n" +
			"  cat cache_test.go | flame run \"explain what this test is really waiting for\"\n\n" +
			"  # List sessions\n" +
			"  flame sessions ls",
		Version:       Version(),
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.ArbitraryArgs,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if configIndependent(cmd) {
				return nil
			}
			return prepare(cmd)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			config, err := readSettings(v)
			if err != nil {
				return err
			}
			return runInteractive(cmd, args, startTerminal, config)
		},
	}
}

func configIndependent(cmd *cobra.Command) bool {
	return cmd.Annotations[configIndependentAnnotation] == annotationSet || cmd.Name() == cobra.ShellCompRequestCmd
}

func addRootCommands(root *cobra.Command, provider runtimeProvider, v *viper.Viper, agentTransport acp.Transport) {
	run := newRunCommand(provider, v)
	run.GroupID = groupWork
	agent := newACPCommand(provider, agentTransport)
	agent.GroupID = groupWork
	sessions := newSessionsCommand(provider)
	sessions.GroupID = groupManage
	runs := newRunsCommand(provider)
	runs.GroupID = groupManage
	approvals := newApprovalsCommand(provider)
	approvals.GroupID = groupManage
	runtimeCommand := newRuntimeCommand(provider)
	runtimeCommand.GroupID = groupManage
	config := newConfigCommand(v)
	config.GroupID = groupSetup
	completion := newCompletionCommand(root)
	completion.GroupID = groupSetup
	plugins := newPluginsCommand(provider)
	plugins.GroupID = groupManage
	commands := newCommandsCommand(provider)
	commands.GroupID = groupManage
	root.AddCommand(run, agent, sessions, runs, approvals, plugins, commands, runtimeCommand, config, completion)
}

func runInteractive(
	cmd *cobra.Command,
	args []string,
	startTerminal func(context.Context, TerminalRequest) error,
	config settings.Config,
) error {
	workspacePath, err := cmd.Flags().GetString(workspaceFlag)
	if err != nil {
		return err
	}
	localDirectory, err := resolveLocalDirectory(cmd)
	if err != nil {
		return err
	}
	sessionID, _ := cmd.Flags().GetString(sessionFlag)

	err = startTerminal(cmd.Context(), TerminalRequest{
		Dashboard:      cmd.Name() == dashboardCommand,
		SessionID:      sessionID,
		Workspace:      workspacePath,
		LocalDirectory: localDirectory,
		InitialPrompt:  strings.Join(args, " "),
		Settings:       config.Clone(),
	})
	var unavailable interface {
		error
		TerminalUnavailable()
	}
	if errors.As(err, &unavailable) {
		return errors.New("no terminal to draw on; use `flame run` for a one-shot run")
	}
	return err
}

func resolveLocalDirectory(cmd *cobra.Command) (string, error) {
	cwd, _ := cmd.Flags().GetString(cwdFlag)
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve working directory: %w", err)
		}
	}
	return canonicalWorkspacePath(cwd)
}

func (r runtimeProvider) workbench(namespace string) (*workbench.Store, error) {
	configured, err := readSettings(r.configuration)
	if err != nil {
		return nil, err
	}
	authoring, err := r.openWorkbench(configured.Runtime, namespace)
	if err != nil {
		return nil, fmt.Errorf("open CLI workbench: %w", err)
	}
	if authoring == nil {
		return nil, errors.New("workbench factory returned no authoring store")
	}
	return authoring, nil
}

func canonicalWorkspacePath(path string) (string, error) {
	root := ""
	if !filepath.IsAbs(path) {
		var err error
		root, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("resolve workspace: %w", err)
		}
	}
	return filesystem.ResolvePath(root, path)
}
