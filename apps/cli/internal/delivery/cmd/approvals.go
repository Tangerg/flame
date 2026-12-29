package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"
	"github.com/spf13/cobra"
)

func newApprovalsCommand(provider runtimeProvider) *cobra.Command {
	command := &cobra.Command{Use: "approvals", Short: "Inspect and change approval modes and remembered rules"}
	var (
		asJSON        bool
		listSession   string
		deleteSession string
	)
	list := &cobra.Command{
		Use: "ls", Aliases: []string{"list"}, Short: "List global rules, or rules visible from a session",
		Args: cobra.NoArgs, SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return listApprovalRules(cmd, provider, listSession, asJSON)
		},
	}
	list.Flags().StringVarP(&listSession, sessionFlag, "s", "", "Include rules visible from this session")
	list.Flags().BoolVar(&asJSON, jsonFlag, false, "Write approval rules as JSON")
	command.AddCommand(list, newApprovalModeCommand(provider))

	var yes bool
	var expected string
	remove := &cobra.Command{
		Use: "delete <rule-id>", Aliases: []string{"rm", "forget"}, Short: "Forget a remembered approval rule",
		Args: cobra.ExactArgs(1), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !yes {
				return errors.New("refusing to delete an approval rule without --yes")
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			if expected == "" {
				return errors.New("delete requires --version from approvals ls")
			}
			rule := protocol.RuleTarget{RuleID: strings.TrimSpace(args[0]), Version: expected}
			if err := runtime.RemoveRule(cmd.Context(), rule); err != nil {
				return about("approval rule", rule.RuleID, err)
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), args[0])
			return err
		},
	}
	remove.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm forgetting the rule")
	remove.Flags().StringVarP(&deleteSession, sessionFlag, "s", "", "Session used to complete visible rule IDs")
	remove.Flags().StringVar(&expected, "version", "", "Version of the reviewed approval rule")
	remove.ValidArgsFunction = completeApprovalRuleIDs(provider, &deleteSession)
	command.AddCommand(remove)
	return command
}

// Plan mode belongs to one session, so its two words stand beside the approval
// modes the protocol defines for the whole Runtime.
const (
	planMode    = "plan"
	defaultMode = "default"
)

func newApprovalModeCommand(provider runtimeProvider) *cobra.Command {
	var sessionID string
	var asJSON, yes bool
	command := &cobra.Command{
		Use: "mode [safe|balanced|auto|yolo|plan|default]", Short: "Inspect approval policy, set the Runtime default or enter and leave session Plan mode",
		Long: "Use plan or default with --session to enter or leave read-only Plan mode. Other modes affect all clients. Auto-review sends eligible tool arguments to the utility model and asks you about uncertain calls.",
		Args: cobra.MaximumNArgs(1), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			session := cmd.Flags().Changed(sessionFlag)
			planChange := len(args) > 0 && (args[0] == planMode || args[0] == defaultMode)
			if planChange && (!session || strings.TrimSpace(sessionID) == "") {
				return errors.New("plan and default require --session")
			}
			if session && len(args) > 0 && !planChange {
				return errors.New("approval mode changes apply to the whole Runtime, remove --session to change the default")
			}
			if len(args) > 0 && !yes {
				return errors.New("refusing to change approval mode without --yes")
			}
			runtime, err := provider.Open(cmd)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if session {
				result, err := runtime.GetSessionApprovalMode(cmd.Context(), sessionID)
				if err != nil {
					return about("session", sessionID, err)
				}
				if planChange {
					result, err = runtime.SetPlanMode(cmd.Context(), protocol.SetPlanModeRequest{SessionID: sessionID, Version: result.Version, Enabled: args[0] == planMode})
					if err != nil {
						return about("session", sessionID, err)
					}
				}
				if asJSON {
					return writeJSONLine(out, result)
				}
				mode := string(result.Base)
				if result.PlanOnly {
					mode = planMode
				}
				_, err = fmt.Fprintln(out, mode)
				return err
			}
			result, err := runtime.GetApprovalMode(cmd.Context())
			if err != nil {
				return err
			}
			if len(args) > 0 {
				result, err = runtime.SetApprovalMode(cmd.Context(), protocol.SetApprovalModeRequest{Version: result.Version, Mode: protocol.ApprovalMode(args[0])})
				if err != nil {
					return err
				}
			}
			if asJSON {
				return writeJSONLine(out, result)
			}
			if _, err := fmt.Fprintln(out, "Runtime default:", result.Mode); err != nil {
				return err
			}
			writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "OPERATION\tVERDICT"); err != nil {
				return err
			}
			for _, gate := range result.Gates {
				if _, err := fmt.Fprintf(writer, "%s\t%s\n", gate.Operation, gate.Verdict); err != nil {
					return err
				}
			}
			return writer.Flush()
		},
	}
	command.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm the approval mode change")
	command.Flags().StringVarP(&sessionID, sessionFlag, "s", "", "Inspect this session or set it to plan or default")
	command.Flags().BoolVar(&asJSON, jsonFlag, false, "Write the Runtime response as JSON")
	return command
}

func completeApprovalRuleIDs(provider runtimeProvider, sessionID *string) cobra.CompletionFunc {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		runtime, err := provider.Open(cmd)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		rules, err := runtime.ListRules(cmd.Context(), *sessionID)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		items := make([]string, 0, len(rules))
		needle := strings.ToLower(toComplete)
		for _, rule := range rules {
			label := rule.Tool.Name + ":" + conversation.ApprovalSubject(rule.Subject)
			if needle != "" && !strings.HasPrefix(rule.ID, toComplete) && !strings.Contains(strings.ToLower(label), needle) {
				continue
			}
			items = append(items, rule.ID+"\t"+string(rule.Scope)+format.Separator+label)
		}
		return items, cobra.ShellCompDirectiveNoFileComp
	}
}

func listApprovalRules(cmd *cobra.Command, provider runtimeProvider, sessionID string, asJSON bool) error {
	runtime, err := provider.Open(cmd)
	if err != nil {
		return err
	}
	rules, err := runtime.ListRules(cmd.Context(), sessionID)
	if err != nil {
		return err
	}
	if asJSON {
		return writeList(cmd, rules)
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	for _, rule := range rules {
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\tstale=%t\n", rule.ID, rule.Version, rule.Scope, rule.Decision, rule.Tool.Name, toolProvider(rule.Tool), conversation.ApprovalSubject(rule.Subject), displaySubject(rule.ScopeID), rule.Stale); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func toolProvider(tool protocol.ToolID) string {
	if provider := cmp.Or(tool.InstallationID, tool.Server); provider != "" {
		return string(tool.Origin) + "/" + provider
	}
	return string(tool.Origin)
}

func displaySubject(value string) string {
	if value == "" {
		return "*"
	}
	return value
}
