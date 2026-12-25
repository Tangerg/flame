package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tangerg/flame/apps/cli/internal/adapter/filesystem/attachment"
	runworkflow "github.com/Tangerg/flame/apps/cli/internal/application/agent/run"
	"github.com/Tangerg/flame/apps/cli/internal/application/mutation"
	"github.com/Tangerg/flame/apps/cli/internal/domain/authoring"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

func newRunCommand(provider runtimeProvider, v *viper.Viper) *cobra.Command {
	flags := new(runFlags)
	cmd := &cobra.Command{
		Use:   "run [prompt...]",
		Short: "Run one prompt to completion and exit",
		Long: "run drives a single prompt without an interactive surface: it starts a run,\n" +
			"follows it to a terminal state, writes the selected output format, and exits.\n\n" +
			"Anything piped in is appended to the prompt. --file attaches a local file as\n" +
			"typed context and can be repeated; attachment-only turns are valid.\n\n" +
			"An unattended run denies approval requests by default and continues with that\n" +
			"answer. --approve-all answers yes instead. Questions leave the run parked and\n" +
			"name the session to continue interactively.",
		Args:         cobra.ArbitraryArgs,
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			return flags.execute(cmd, args, provider, v)
		},
	}
	flags.register(cmd)
	completeFlag(cmd, fileFlag, completeRunFile)
	completeFlag(cmd, outputFormatFlag, completeOutputFormat)
	return cmd
}

type runFlags struct {
	output        string
	asJSON        bool
	approveAll    bool
	sessionID     string
	files         []string
	maxModelCalls int64
}

func (r *runFlags) register(cmd *cobra.Command) {
	cmd.Flags().StringVar(&r.output, outputFormatFlag, "text", "Output format: text, json, or streaming-json")
	cmd.Flags().BoolVar(&r.asJSON, jsonFlag, false, "Shorthand for --output-format json")
	cmd.Flags().BoolVar(&r.approveAll, "approve-all", false, "Approve every request the run makes")
	cmd.Flags().StringVarP(&r.sessionID, sessionFlag, "s", "", "Run inside an existing session instead of a new one")
	cmd.Flags().StringArrayVarP(&r.files, fileFlag, "f", nil, "Attach a local file (repeatable)")
	cmd.Flags().Int64Var(&r.maxModelCalls, "max-model-calls", 0, "Limit model calls across this run and its descendants")
	cmd.Flags().String(workspaceFlag, "", "Workspace path on the selected Runtime (defaults to its workspace)")
	cmd.MarkFlagsMutuallyExclusive(sessionFlag, workspaceFlag)
}

func (r *runFlags) execute(cmd *cobra.Command, args []string, provider runtimeProvider, v *viper.Viper) error {
	format, err := r.selectedOutputFormat(cmd)
	if err != nil {
		return err
	}
	config, err := readSettings(v)
	if err != nil {
		return err
	}
	runOptions, err := config.RunOptions()
	if err != nil {
		return err
	}
	if cmd.Flags().Changed("max-model-calls") && r.maxModelCalls <= 0 {
		return errors.New("--max-model-calls must be positive")
	}
	runOptions.MaxModelCalls = r.maxModelCalls
	workspace, err := hostWorkspace(cmd, config.Runtime)
	if err != nil {
		return err
	}
	draft, err := r.readStart(cmd, args, workspace)
	if err != nil {
		return err
	}

	runtime, err := provider.Open(cmd)
	if err != nil {
		return err
	}
	draft.Options = runOptions
	attachments, err := runtime.CaptureAttachments(cmd.Context(), draft.Message)
	if err != nil {
		return fmt.Errorf("prepare run input: %w", err)
	}
	input, err := draft.Message.InputWithAttachments(attachments)
	if err != nil {
		return fmt.Errorf("prepare run input: %w", err)
	}
	replayPolicy, err := mutation.NewReplayPolicy(runtime.Discovery().ServerCapabilities, time.Now)
	if err != nil {
		return fmt.Errorf("runtime command replay policy: %w", err)
	}
	err = runworkflow.Execute(cmd.Context(), runworkflow.Invocation{
		Runtime:  runtime,
		Renderer: newRunRenderer(cmd, format),
		Start:    draft.RunStartParameters, Input: input,
		AnswerInterrupts: runworkflow.UnattendedAnswers(r.approveAll),
		ReplayPolicy:     replayPolicy,
	})
	switch {
	case errors.Is(err, conversation.ErrSessionHeld):
		return fmt.Errorf("%w with: flame sessions acknowledge %s", err, r.sessionID)
	case errors.Is(err, protocol.ErrModelUnavailable):
		return fmt.Errorf("%w: open flame and use /providers, or choose another model with --provider and --model", err)
	case r.sessionID != "" && errors.Is(err, conversation.ErrNotFound):
		return about("session", r.sessionID, err)
	default:
		return err
	}
}

func (r *runFlags) readStart(cmd *cobra.Command, args []string, workspace string) (authoring.RunDraft, error) {
	text, err := readPrompt(cmd, args)
	if err != nil {
		return authoring.RunDraft{}, err
	}
	local, err := resolveLocalDirectory(cmd)
	if err != nil {
		return authoring.RunDraft{}, err
	}
	attachments, err := resolveAttachments(cmd.Context(), local, r.files)
	if err != nil {
		return authoring.RunDraft{}, err
	}
	message := authoring.Message{Text: text, Attachments: attachments}
	if !message.HasInput() {
		return authoring.RunDraft{}, errors.New("no prompt: pass text as an argument, pipe it in, or attach a file with --file")
	}
	if err := message.ValidateForSend(); err != nil {
		return authoring.RunDraft{}, err
	}
	start := authoring.RunStartParameters{SessionID: r.sessionID}
	if r.sessionID == "" {
		start.Opening = &authoring.SessionOpening{DraftID: mutation.NewCommandID(), Workspace: workspace}
	}
	return authoring.RunDraft{RunStartParameters: start, Message: message}, nil
}

type outputFormat string

const (
	outputText          outputFormat = "text"
	outputJSON          outputFormat = "json"
	outputStreamingJSON outputFormat = "streaming-json"
)

func (r *runFlags) selectedOutputFormat(cmd *cobra.Command) (outputFormat, error) {
	selected := outputFormat(r.output)
	if r.asJSON {
		if cmd.Flags().Changed(outputFormatFlag) && selected != outputJSON {
			return "", errors.New("--json conflicts with a non-JSON --output-format")
		}
		selected = outputJSON
	}
	switch selected {
	case outputText, outputJSON, outputStreamingJSON:
		return selected, nil
	default:
		return "", fmt.Errorf("unsupported output format %q (want text, json, or streaming-json)", selected)
	}
}

func completeOutputFormat(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	candidates := []string{
		string(outputText) + "\tstream plain text for people",
		string(outputJSON) + "\twrite one final result object",
		string(outputStreamingJSON) + "\tstream one event object per line",
	}
	return filterCompletionPrefix(candidates, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func newRunRenderer(cmd *cobra.Command, format outputFormat) runworkflow.Renderer {
	switch format {
	case outputJSON:
		return newResultJSONRenderer(cmd.OutOrStdout())
	case outputStreamingJSON:
		return newNDJSONRenderer(cmd.OutOrStdout())
	default:
		return newTextRenderer(cmd.OutOrStdout())
	}
}

func completeRunFile(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	workspacePath, err := resolveLocalDirectory(cmd)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	resolver, err := attachment.New(workspacePath)
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	names, err := resolver.Names(cmd.Context())
	if err != nil {
		return nil, cobra.ShellCompDirectiveError
	}
	return filterCompletionPrefix(names.Paths, toComplete), cobra.ShellCompDirectiveNoFileComp
}

func resolveAttachments(ctx context.Context, workspace string, paths []string) ([]authoring.PlacedAttachment, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	resolver, err := attachment.New(workspace)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(paths))
	out := make([]authoring.PlacedAttachment, 0, len(paths))
	for _, path := range paths {
		item, err := resolver.Resolve(ctx, path)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[item.Path]; duplicate {
			continue
		}
		if len(out) >= authoring.MaxMessageAttachments {
			return nil, fmt.Errorf("at most %d unique attachments are allowed", authoring.MaxMessageAttachments)
		}
		seen[item.Path] = struct{}{}
		out = append(out, authoring.PlacedAttachment{Attachment: item, SpaceAfter: true})
	}
	return out, nil
}

func readPrompt(cmd *cobra.Command, args []string) (string, error) {
	parts := make([]string, 0, 2)
	if given := strings.Join(args, " "); given != "" {
		parts = append(parts, given)
	}
	piped, err := readPipedPrompt(cmd.Context(), cmd.InOrStdin(), cmd.ErrOrStderr())
	if err != nil {
		return "", err
	}
	if piped != "" {
		parts = append(parts, piped)
	}
	authoredPrompt := strings.Join(parts, "\n\n")
	if !utf8.ValidString(authoredPrompt) {
		return "", errors.New("prompt is not valid UTF-8")
	}
	return authoredPrompt, nil
}

// Whoever starts flame from a program can leave its input open without meaning
// to. Silence would look like a run that does nothing.
const patienceWithInput = 2 * time.Second

func readPipedPrompt(ctx context.Context, in io.Reader, notices io.Writer) (_ string, err error) {
	source, piped, err := pipedPromptSource(ctx, in)
	if err != nil || !piped {
		return "", err
	}
	waiting := time.AfterFunc(patienceWithInput, func() {
		_, _ = fmt.Fprintln(notices, "waiting for the end of the piped input, pass </dev/null if there is none")
	})
	defer waiting.Stop()
	defer func() {
		err = errors.Join(err, source.close())
		if cause := context.Cause(ctx); cause != nil && !errors.Is(err, cause) {
			err = errors.Join(cause, err)
		}
	}()
	b, err := io.ReadAll(io.LimitReader(source.reader, authoring.MaxMessageTextBytes+1))
	if cause := context.Cause(ctx); cause != nil {
		return "", errors.Join(cause, err)
	}
	if err != nil {
		return "", fmt.Errorf("read stdin: %w", err)
	}
	if len(b) > authoring.MaxMessageTextBytes {
		return "", fmt.Errorf("piped prompt exceeds the %d-byte limit", authoring.MaxMessageTextBytes)
	}
	return string(b), nil
}
