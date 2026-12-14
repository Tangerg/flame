package cmd

import (
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/Tangerg/flame/apps/cli/internal/application/integration/mcp"
	"github.com/Tangerg/flame/apps/cli/internal/delivery/format"
	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/protocol"

	"github.com/spf13/cobra"
)

func newApprovalsCommand(provider runtimeProvider) *cobra.Command {
	command := &cobra.Command{Use: "approvals", Short: "Inspect and change approval modes and remembered rules", Args: cobra.NoArgs}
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
			request := protocol.ForgetApprovalRuleRequest{ID: strings.TrimSpace(args[0])}
			if cmd.Flags().Changed("expect") {
				decision := protocol.ApprovalRuleDecision(expected)
				request.ExpectedDecision = &decision
			}
			if err := runtime.ForgetApprovalRule(cmd.Context(), request); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), args[0])
			return err
		},
	}
	remove.Flags().BoolVarP(&yes, yesFlag, "y", false, "Confirm forgetting the rule")
	remove.Flags().StringVarP(&deleteSession, sessionFlag, "s", "", "Session used to complete visible rule IDs")
	remove.Flags().StringVar(&expected, "expect", "", "Forget only if the decision is still allow or deny")
	remove.ValidArgsFunction = completeApprovalRuleIDs(provider, &deleteSession)
	command.AddCommand(remove)
	return command
}

func newApprovalModeCommand(provider runtimeProvider) *cobra.Command {
	var sessionID string
	var asJSON, yes bool
	command := &cobra.Command{
		Use: "mode [safe|balanced|auto|yolo|plan|default]", Short: "Inspect approval policy, set the Runtime default or enter and leave session Plan mode",
		Long: "Use plan or default with --session to enter or leave read-only Plan mode. Other modes affect all clients. Auto-review sends eligible tool arguments to the utility model and asks you about uncertain calls.",
		Args: cobra.MaximumNArgs(1), SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			session := cmd.Flags().Changed(sessionFlag)
			planChange := len(args) > 0 && (args[0] == string(protocol.SessionApprovalModePlan) || args[0] == "default")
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
				if planChange {
					request := protocol.SetPlanModeRequest{SessionID: sessionID, Enabled: args[0] == string(protocol.SessionApprovalModePlan)}
					if err := runtime.SetPlanMode(cmd.Context(), request); err != nil {
						return err
					}
				}
				result, err := runtime.GetSessionApprovalMode(cmd.Context(), sessionID)
				if err != nil {
					return err
				}
				if asJSON {
					return writeJSONLine(out, result)
				}
				_, err = fmt.Fprintln(out, result.Mode)
				return err
			}
			var result protocol.ApprovalModeResult
			if len(args) == 0 {
				result, err = runtime.GetApprovalMode(cmd.Context())
			} else {
				result, err = runtime.SetApprovalMode(cmd.Context(), protocol.ApprovalMode(args[0]))
			}
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSONLine(out, result)
			}
			if _, err := fmt.Fprintln(out, "Runtime default:", result.Mode); err != nil {
				return err
			}
			writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			if _, err := fmt.Fprintln(writer, "MODE\tWRITE\tEXEC\tNETWORK"); err != nil {
				return err
			}
			for _, policy := range result.Modes {
				if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", policy.Mode, policy.Write, policy.Exec, policy.Network); err != nil {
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
		rules, err := runtime.ListApprovalRules(cmd.Context(), *sessionID)
		if err != nil {
			return nil, cobra.ShellCompDirectiveError
		}
		items := make([]string, 0, len(rules))
		needle := strings.ToLower(toComplete)
		for _, rule := range rules {
			label := rule.ModelName + ":" + conversation.ApprovalSubject(rule.Subject)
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
	rules, err := runtime.ListApprovalRules(cmd.Context(), sessionID)
	if err != nil {
		return err
	}
	if asJSON {
		if rules == nil {
			rules = []protocol.ApprovalRule{}
		}
		return writeJSONLine(cmd.OutOrStdout(), protocol.ListApprovalRulesResult{Rules: rules})
	}
	writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
	for _, rule := range rules {
		source, err := mcp.ToolLabel(rule.Tool)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(writer, "%s\t%s\t%s\t%s\t%s\t%s\t%s\tstale=%t\n", rule.ID, rule.Scope, rule.Decision, rule.ModelName, source, conversation.ApprovalSubject(rule.Subject), displaySubject(rule.Dir), rule.Stale); err != nil {
			return err
		}
	}
	return writer.Flush()
}

func displaySubject(value string) string {
	if value == "" {
		return "*"
	}
	return value
}
