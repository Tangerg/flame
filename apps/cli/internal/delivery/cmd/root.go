package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tangerg/acp"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/application/settings"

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
}

type TerminalRequest struct {
	Dashboard      bool
	SessionID      string
	Workspace      string
	LocalDirectory string
	// LocalDirectoryNamed reports that the user chose it.
	LocalDirectoryNamed bool

	InitialPrompt string
	Settings      settings.Config
}

type runtimeProvider struct {
	open func(context.Context, settings.Runtime) (Runtime, error)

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

func (r runtimeProvider) workspace(cmd *cobra.Command) (string, error) {
	configured, err := readSettings(r.configuration)
	if err != nil {
		return "", err
	}
	return hostWorkspace(cmd, configured.Runtime)
}

const (
	dashboardCommand = "dashboard"
	groupWork        = "work"
	groupManage      = "manage"
	groupSetup       = "setup"
)

func NewRoot(dependencies Dependencies, agentTransport acp.Transport) (*cobra.Command, error) {
	if dependencies.OpenRuntime == nil || dependencies.StartTerminal == nil {
		return nil, errors.New("cli: runtime and terminal factories are required")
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
		open: dependencies.OpenRuntime,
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
	for _, command := range root.Commands() {
		if command.HasSubCommands() {
			refuseUnknownSubcommands(command)
		}
		for _, child := range append(command.Commands(), command) {
			if child.Args != nil && strings.Contains(child.Use, " ") {
				child.Args = orUsage(child.Args)
			}
		}
	}
}

// orUsage answers missing or surplus arguments with the form of the command.
func orUsage(check cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		if check(cmd, args) != nil {
			return errors.New("usage: " + cmd.UseLine())
		}
		return nil
	}
}

// Cobra answers an unknown subcommand with the help and success, which a
// script would take for a result.
func refuseUnknownSubcommands(group *cobra.Command) {
	group.Args = cobra.NoArgs
	group.DisableFlagsInUseLine = true
	group.Annotations = map[string]string{configIndependentAnnotation: annotationSet}
	group.RunE = func(cmd *cobra.Command, _ []string) error { return cmd.Help() }
}

// about names the object of a refusal. The Runtime only gives the reason.
func about(kind, id string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s %s: %w", kind, id, err)
}

func runInteractive(
	cmd *cobra.Command,
	args []string,
	startTerminal func(context.Context, TerminalRequest) error,
	config settings.Config,
) error {
	workspacePath, err := hostWorkspace(cmd, config.Runtime)
	if err != nil {
		return err
	}
	localDirectory, err := resolveLocalDirectory(cmd)
	if err != nil {
		return err
	}
	sessionID, _ := cmd.Flags().GetString(sessionFlag)
	named, _ := cmd.Flags().GetString(cwdFlag)

	err = startTerminal(cmd.Context(), TerminalRequest{
		Dashboard:           cmd.Name() == dashboardCommand,
		SessionID:           sessionID,
		Workspace:           workspacePath,
		LocalDirectory:      localDirectory,
		LocalDirectoryNamed: named != "",
		InitialPrompt:       strings.Join(args, " "),
		Settings:            config.Clone(),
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

// hostWorkspace reads --workspace the way the shell does. Only a Runtime on this
// machine has the folders of the shell.
func hostWorkspace(cmd *cobra.Command, runtime settings.Runtime) (string, error) {
	path, err := cmd.Flags().GetString(workspaceFlag)
	if err != nil || path == "" || filepath.IsAbs(path) || !runtime.OnThisMachine() {
		return path, err
	}
	local, err := resolveLocalDirectory(cmd)
	return filepath.Join(local, path), err
}

func resolveLocalDirectory(cmd *cobra.Command) (string, error) {
	cwd, _ := cmd.Flags().GetString(cwdFlag)
	if cwd == "" {
		var err error
		cwd, err = os.Getwd()
		if err != nil {
			return "", fmt.Errorf("could not tell the current folder: %w", err)
		}
	}
	directory, err := canonicalWorkspacePath(cwd)
	if err == nil {
		directory, err = (filesystem.DirectoryResolver{}).ResolveExistingDir(directory)
	}
	if err != nil {
		return "", fmt.Errorf("could not use the folder %s: %w", cwd, localfile.Unusable(err))
	}
	return directory, nil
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
