package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/localfile"
	"github.com/Tangerg/flame/apps/cli/internal/adapter/keybinding"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"

	"github.com/Tangerg/flame/apps/cli/internal/application/settings"
	"github.com/Tangerg/flame/sdk/go/filesystem"
)

const maximumCLIConfigBytes int64 = 256 << 10

const (
	runtimeEndpointKey   = "runtime.endpoint"
	pluginDirectoriesKey = "plugins.directories"
)

func configureRoot(v *viper.Viper, root *cobra.Command) {
	defaults := settings.Default()
	flags := root.PersistentFlags()
	flags.String(configFlag, "", "YAML configuration file (default: <workspace>/.flame.yaml or the user config directory)")
	preference(v, flags, flags.String, runtimeEndpointKey, "runtime-url", defaults.Runtime.Endpoint, "Runtime base URL")
	preference(v, flags, flags.String, "provider", providerFlag, defaults.Provider, "Optional provider override for new runs (must be paired with --model)")
	preference(v, flags, flags.String, "model", modelFlag, defaults.Model, "Optional model override for new runs (must be paired with --provider)")
	preference(v, flags, flags.Bool, "ui.mouse", "mouse", defaults.UI.Mouse, "Enable mouse input in the terminal UI")
	preference(v, flags, flags.Bool, "ui.notifications", "notifications", defaults.UI.Notifications, "Enable terminal completion notifications")
	preference(v, flags, flags.Bool, "ui.tool-details", "tool-details", defaults.UI.ToolDetails, "Expand tool output and diffs by default")
	preference(v, flags, flags.Bool, "ui.vim-mode", "vim-mode", defaults.UI.VimMode, "Use Vim navigation in the terminal transcript")
	preference(v, flags, flags.Int, "ui.transcript-retain", "transcript-retain", defaults.UI.TranscriptRetain, "Finished blocks retained in the live terminal viewport")
	preference(v, flags, flags.StringSlice, pluginDirectoriesKey, "plugin-dir", defaults.Plugins.Directories, "Trusted directory containing local command packages (repeatable)")
	declare(v, "approval.remember", defaults.Approval.Remember)
	for _, action := range slices.Sorted(maps.Keys(defaults.Keys)) {
		declare(v, "keys."+string(action), defaults.Keys[action])
	}
}

func declare(v *viper.Viper, setting string, value any) {
	v.SetDefault(setting, value)
	v.MustBindEnv(setting, environmentVariable(setting))
}

func environmentVariable(setting string) string {
	return "FLAME_CLI_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(setting))
}

// settingAnnotation holds the setting that a flag overrides.
const settingAnnotation = "flame/setting"

// Binding the root's own persistent flag keeps a subcommand's same-named local flag (sessions update
// --model is a provider/model patch) from feeding CLI settings.
func preference[T any](v *viper.Viper, flags *pflag.FlagSet, define func(name string, value T, usage string) *T, setting, flag string, value T, usage string) {
	define(flag, value, usage)
	declare(v, setting, value)
	if err := errors.Join(v.BindPFlag(setting, flags.Lookup(flag)), flags.SetAnnotation(flag, settingAnnotation, []string{setting})); err != nil {
		panic(err)
	}
}

type configAuthority uint8

const (
	workspaceConfigAuthority configAuthority = iota
	explicitConfigAuthority
	userConfigAuthority
)

type selectedConfigSource struct {
	path      string
	authority configAuthority
}

func loadConfig(v *viper.Viper, cmd *cobra.Command) error {
	path, err := cmd.Flags().GetString(configFlag)
	if err != nil {
		return err
	}
	source, err := selectConfigSource(cmd, path)
	if err != nil {
		return err
	}
	known := v.AllKeys()
	if source != nil {
		content, err := readConfigFile(source.path)
		if err != nil {
			return fmt.Errorf("could not read the configuration %s: %w", source.path, localfile.Unusable(err))
		}
		v.SetConfigType("yaml")
		v.SetConfigFile(source.path)
		if err := v.ReadConfig(bytes.NewReader(content)); err != nil {
			return fmt.Errorf("could not read the configuration %s: %w", source.path, misformatted(err))
		}
		// Workspace preferences cannot select executables, reroute a bearer or turn typing into microphone access.
		// Validate the already-read bytes, not a second read of a mutable file.
		if source.authority == workspaceConfigAuthority {
			for _, setting := range []string{pluginDirectoriesKey, runtimeEndpointKey, "keys." + string(settings.ActionVoice)} {
				if v.InConfig(setting) {
					return fmt.Errorf("%s: %w", source.path, settings.Unusable(setting, "cannot be set by a project, use your own configuration or --config"))
				}
			}
		}
	}
	var unknown []error
	for _, setting := range slices.Sorted(slices.Values(v.AllKeys())) {
		group := func(known string) bool { return strings.HasPrefix(known, setting+".") }
		switch _, defaults := v.Get(setting).(map[string]any); {
		case slices.Contains(known, setting):
		case !slices.ContainsFunc(known, group):
			unknown = append(unknown, settings.Unusable(setting, "is not a setting"))
		case !defaults: // They show through a group that is there but empty.
			unknown = append(unknown, settings.Unusable(setting, "must be a group of settings"))
		}
	}
	err = errors.Join(unknown...)
	if err == nil {
		_, err = readSettings(v)
	}
	return reworded(err, func(problem error) error { return located(v, cmd.Flags(), problem) })
}

// misformatted leaves out the names of the parsers.
func misformatted(err error) error {
	if parsing, ok := errors.AsType[viper.ConfigParseError](err); ok {
		return errors.New(strings.TrimPrefix(parsing.Unwrap().Error(), "yaml: "))
	}
	return err
}

// reworded applies to every one of the joined errors.
func reworded(err error, reword func(error) error) error {
	type joined interface {
		error
		Unwrap() []error
	}
	several, ok := errors.AsType[joined](err)
	if !ok {
		return reword(err)
	}
	var problems []error
	for _, problem := range several.Unwrap() {
		problems = append(problems, reworded(problem, reword))
	}
	return errors.Join(problems...)
}

// located names a setting by the flag or the environment variable that set it,
// or together with the file.
func located(v *viper.Viper, flags *pflag.FlagSet, err error) error {
	problem, ok := errors.AsType[settings.Problem](err)
	if !ok {
		return err
	}
	overriding := make(map[string]string)
	flags.Visit(func(flag *pflag.Flag) {
		for _, setting := range flag.Annotations[settingAnnotation] {
			overriding[setting] = "--" + flag.Name
		}
	})
	inFile := false
	named := settings.Problem{Reason: problem.Reason}
	for _, setting := range problem.Settings {
		variable := environmentVariable(setting)
		switch {
		case overriding[setting] != "":
			setting = overriding[setting]
		case os.Getenv(variable) != "":
			setting = variable
		default:
			inFile = inFile || v.InConfig(setting)
		}
		named.Settings = append(named.Settings, setting)
	}
	if inFile {
		return fmt.Errorf("%s: %w", v.ConfigFileUsed(), named)
	}
	return named
}

// mistyped says what the value of a setting has to be.
func mistyped(err error) error {
	setting, ok := errors.AsType[*mapstructure.DecodeError](err)
	if !ok {
		return err
	}
	var expected reflect.Value
	if parsing, ok := errors.AsType[*mapstructure.ParseError](setting); ok {
		expected = parsing.Expected
	} else if converting, ok := errors.AsType[*mapstructure.UnconvertibleTypeError](setting); ok {
		expected = converting.Expected
	}
	kinds := map[reflect.Kind]string{reflect.Bool: "true or false", reflect.Int: "a whole number", reflect.String: "text", reflect.Slice: "a list"}
	if kind := kinds[expected.Kind()]; kind != "" {
		return settings.Unusable(setting.Name(), "must be "+kind)
	}
	return settings.Unusable(setting.Name(), setting.Unwrap().Error())
}

func selectConfigSource(cmd *cobra.Command, explicitPath string) (*selectedConfigSource, error) {
	if explicitPath != "" {
		if !strings.EqualFold(filepath.Ext(explicitPath), ".yaml") {
			return nil, errors.New("--config must name a .yaml file")
		}
		return &selectedConfigSource{path: explicitPath, authority: explicitConfigAuthority}, nil
	}
	workspace, err := resolveLocalDirectory(cmd)
	if err != nil {
		return nil, err
	}
	workspaceConfig := filepath.Join(workspace, ".flame.yaml")
	_, err = os.Stat(workspaceConfig)
	switch {
	case err == nil:
		return &selectedConfigSource{path: workspaceConfig, authority: workspaceConfigAuthority}, nil
	case !errors.Is(err, os.ErrNotExist):
		return nil, fmt.Errorf("inspect workspace configuration: %w", err)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("resolve user config directory: %w", err)
	}
	userConfig := filepath.Join(configDir, "flame", "config.yaml")
	_, err = os.Stat(userConfig)
	switch {
	case err == nil:
		return &selectedConfigSource{path: userConfig, authority: userConfigAuthority}, nil
	case errors.Is(err, os.ErrNotExist):
		return nil, nil
	default:
		return nil, fmt.Errorf("inspect user configuration: %w", err)
	}
}

func readConfigFile(path string) ([]byte, error) {
	file, opened, err := filesystem.OpenFile(path, maximumCLIConfigBytes)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(file, maximumCLIConfigBytes+1))
	verifyErr := filesystem.VerifyPathVersion(file, opened, path)
	closeErr := file.Close()
	if readErr != nil {
		return nil, readErr
	}
	if verifyErr != nil {
		return nil, verifyErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	if int64(len(content)) > maximumCLIConfigBytes {
		return nil, filesystem.FileSizeLimitError{
			Size: int64(len(content)), Limit: maximumCLIConfigBytes,
		}
	}
	return content, nil
}

func readSettings(v *viper.Viper) (settings.Config, error) {
	var config settings.Config
	if err := v.UnmarshalExact(&config); err != nil {
		return settings.Config{}, reworded(err, mistyped)
	}
	if len(config.Plugins.Directories) == 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return settings.Config{}, fmt.Errorf("resolve home directory for plugins: %w", err)
		}
		config.Plugins.Directories = []string{settings.DefaultPluginDirectory(home)}
	}
	if err := config.Validate(); err != nil {
		return settings.Config{}, err
	}
	if _, err := keybinding.Parse(config.Keys); err != nil {
		return settings.Config{}, err
	}
	return config.Clone(), nil
}

func newConfigCommand(v *viper.Viper) *cobra.Command {
	config := &cobra.Command{Use: "config", Short: "Inspect the effective configuration"}
	config.AddCommand(&cobra.Command{
		Use:          "show",
		Short:        "Print the merged, validated configuration as JSON",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			config, err := readSettings(v)
			if err != nil {
				return err
			}
			return writeIndentedJSON(cmd.OutOrStdout(), config)
		},
	})
	config.AddCommand(&cobra.Command{
		Use:          "path",
		Short:        "Print the configuration file that was loaded",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			used := v.ConfigFileUsed()
			if used == "" {
				used = "(defaults, environment, and flags only)"
			}
			_, err := fmt.Fprintln(cmd.OutOrStdout(), used)
			return err
		},
	})
	return config
}
