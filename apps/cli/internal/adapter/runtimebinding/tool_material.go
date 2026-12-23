package runtimebinding

import (
	"bytes"
	"encoding/json/jsontext"
	json "encoding/json/v2"
	"fmt"
	"strings"

	"github.com/Tangerg/flame/apps/cli/internal/domain/conversation"
	"github.com/Tangerg/flame/sdk/go/builtin"
	"github.com/Tangerg/flame/sdk/go/planworkflow"
	"github.com/Tangerg/scope/tools/fs"
)

// argumentSummary is what a builtin's arguments contribute to its transcript row.
type argumentSummary struct {
	command, path, query, text string
}

func summarizeToolArguments(call *conversation.ToolCall, target string) {
	if call.ArgumentsText != "" {
		return
	}
	summary, ok := builtinArgumentSummary(call.Builtin(), call.ArgumentsJSON, target)
	if !ok {
		return
	}
	call.Command, call.Path, call.Query = summary.command, summary.path, summary.query
	if summary.text != "" {
		call.Summary = truncateRunes(summary.text, toolSummaryRuneLimit)
	}
}

func builtinArgumentSummary(name builtin.Name, encoded []byte, target string) (argumentSummary, bool) {
	switch name {
	case builtin.Shell:
		return summarized(encoded, func(input builtin.ShellArguments) argumentSummary {
			return argumentSummary{command: target, text: input.Description}
		})
	case builtin.Read, builtin.Edit:
		return argumentSummary{path: target, text: target}, true
	case builtin.Grep:
		return summarized(encoded, func(input fs.GrepRequest) argumentSummary {
			return argumentSummary{query: input.Pattern, path: input.Path, text: input.Pattern}
		})
	case builtin.Glob:
		return summarized(encoded, func(input fs.GlobRequest) argumentSummary {
			return argumentSummary{query: input.Pattern, path: input.Path, text: input.Pattern}
		})
	case builtin.SearchTools:
		return summarized(encoded, func(input builtin.SearchToolsArguments) argumentSummary {
			query := input.Query
			if len(input.Names) > 0 {
				query = strings.Join(input.Names, ", ")
			}
			return argumentSummary{query: query, text: query}
		})
	case builtin.RunScript:
		return summarized(encoded, func(input builtin.ScriptArguments) argumentSummary {
			return argumentSummary{text: input.Summary}
		})
	case builtin.DelegateTask:
		return summarized(encoded, func(input delegatedTask) argumentSummary {
			return namedAction("Delegate", input.Summary)
		})
	case builtin.SetPlan:
		return summarized(encoded, func(input planworkflow.Proposal) argumentSummary {
			return argumentSummary{text: planProgress(input.Steps)}
		})
	case builtin.CreateGoal:
		return summarized(encoded, func(input goalArguments) argumentSummary {
			return namedAction("Create goal", input.Objective)
		})
	case builtin.ReportGoalOutcome:
		return summarized(encoded, func(input goalArguments) argumentSummary {
			return namedAction("Report goal", input.Outcome)
		})
	case builtin.LoadSkill:
		return summarized(encoded, func(input skillArguments) argumentSummary {
			return namedAction("Load skill", input.Name)
		})
	case builtin.ProposeSkill:
		return summarized(encoded, func(input skillArguments) argumentSummary {
			return namedAction("Propose skill", input.Name)
		})
	case builtin.ReadSkillResource:
		return summarized(encoded, func(input skillArguments) argumentSummary {
			summary := namedAction("Read skill "+input.Name, input.Path)
			summary.path = input.Path
			return summary
		})
	default:
		return argumentSummary{}, false
	}
}

// namedAction leaves the row to the tool's own title when nothing names the object.
func namedAction(action, object string) argumentSummary {
	if object = strings.TrimSpace(object); object == "" {
		return argumentSummary{}
	}
	return argumentSummary{text: action + " " + object}
}

// Runtime and Scope own these tool contracts. The types below name only what a
// person reads.
type delegatedTask struct {
	Summary string `json:"summary"`
}

type goalArguments struct {
	Objective string `json:"objective"`
	Outcome   string `json:"outcome"`
}

type goalReply struct {
	Goal *struct {
		Objective string `json:"objective"`
		Status    string `json:"status"`
		Reason    string `json:"reason"`
	} `json:"goal"`
	Message string `json:"message"`
}

func (r goalReply) text() string {
	if r.Goal == nil || r.Message != "" {
		return r.Message
	}
	state := r.Goal.Status
	if r.Goal.Reason != "" {
		state += " · " + r.Goal.Reason
	}
	return r.Goal.Objective + "\n" + state
}

type skillArguments struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type skillDirectory struct {
	Skills []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	} `json:"skills"`
}

func (d skillDirectory) text() string {
	entries := make([]string, len(d.Skills))
	for i, skill := range d.Skills {
		entries[i] = skill.Name + "\n" + skill.Description
	}
	return strings.Join(entries, "\n\n")
}

type skillPage struct {
	Content string `json:"content"`
}

type delegatedReply struct {
	ModelResponse struct {
		Message struct {
			Parts []struct {
				Kind string `json:"kind"`
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"message"`
	} `json:"model_response"`
}

func (r delegatedReply) text() string {
	var reply []string
	for _, part := range r.ModelResponse.Message.Parts {
		if part.Kind == "text" && part.Text != "" {
			reply = append(reply, part.Text)
		}
	}
	return strings.Join(reply, "\n\n")
}

func planProgress(steps []planworkflow.Step) string {
	if len(steps) == 0 {
		return "Clear the plan"
	}
	var completed int
	var current string
	for _, step := range steps {
		switch step.Status {
		case planworkflow.PlanStatusCompleted:
			completed++
		case planworkflow.PlanStatusInProgress:
			current = " · " + step.Description
		case planworkflow.PlanStatusPending:
		}
	}
	return fmt.Sprintf("Plan %d/%d", completed, len(steps)) + current
}

func summarized[T any](encoded []byte, summarize func(T) argumentSummary) (argumentSummary, bool) {
	input, ok := decodeBuiltin[T](encoded)
	if !ok {
		return argumentSummary{}, false
	}
	return summarize(input), true
}

func projectToolResult(call *conversation.ToolCall) error {
	switch call.Builtin() {
	case builtin.Read:
		if result, ok := decodeBuiltin[fs.ReadResponse](call.ResultJSON); ok && result.Content != "" {
			call.Output, call.FirstLine = result.Content, result.StartLine
			return nil
		}
	case builtin.Shell, builtin.ReadShellOutput:
		result, ok := decodeBuiltin[builtin.CommandResult](call.ResultJSON)
		if !ok {
			break
		}
		call.Output, call.ExitCode = result.Output, result.ExitCode
		call.OutputPage = result.Page
		return nil
	case builtin.ApplyPatch:
		result, ok := decodeBuiltin[builtin.PatchResult](call.ResultJSON)
		if !ok {
			break
		}
		paths := make([]string, len(result.Changes))
		for i, change := range result.Changes {
			paths[i] = change.Path
		}
		if len(paths) != 0 {
			call.Path, call.Output = paths[0], strings.Join(paths, "\n")
			return nil
		}
	case builtin.SearchTools:
		if result, ok := decodeBuiltin[builtin.SearchToolsResult](call.ResultJSON); ok && result.Message != "" {
			call.Output = result.Message
			return nil
		}
	case builtin.DelegateTask:
		if reply, ok := decodeBuiltin[delegatedReply](call.ResultJSON); ok && reply.text() != "" {
			call.Output = reply.text()
			return nil
		}
	case builtin.GetGoal, builtin.CreateGoal:
		if reply, ok := decodeBuiltin[goalReply](call.ResultJSON); ok && reply.text() != "" {
			call.Output = reply.text()
			return nil
		}
	case builtin.ListSkills:
		if directory, ok := decodeBuiltin[skillDirectory](call.ResultJSON); ok && len(directory.Skills) > 0 {
			call.Output = directory.text()
			return nil
		}
	case builtin.LoadSkill, builtin.ReadSkillResource:
		if page, ok := decodeBuiltin[skillPage](call.ResultJSON); ok && page.Content != "" {
			call.Output = page.Content
			return nil
		}
	case builtin.RunScript:
		result, ok := decodeBuiltin[builtin.ScriptResult](call.ResultJSON)
		if !ok {
			break
		}
		call.Output = scriptOutput(result)
		return nil
	}
	// Unrecognized results retain their original JSON for inspection.
	output, err := formattedJSON(call.ResultJSON)
	if err != nil {
		return err
	}
	call.Output = output
	return nil
}

func scriptOutput(result builtin.ScriptResult) string {
	lines := []string{result.Output}
	if result.Status != builtin.ScriptCompleted {
		lines = append(lines, string(result.Status))
	}
	if result.Error != "" {
		lines = append(lines, result.Error)
	}
	for _, call := range result.Calls {
		line := call.Tool + " · " + string(call.Status)
		if call.Error != "" {
			line += ": " + call.Error
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func decodeBuiltin[T any](encoded []byte) (T, bool) {
	var result T
	return result, json.Unmarshal(encoded, &result) == nil
}

func formattedJSON(encoded []byte) (string, error) {
	formatted := jsontext.Value(bytes.Clone(encoded))
	if err := formatted.Indent(jsontext.WithIndent("  ")); err != nil {
		return "", err
	}
	return strings.TrimSpace(string(formatted)), nil
}
