package runtimefixture

import (
	json "encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// The test releases the second chunk after interacting with the first.
func StreamReply(t *testing.T, resume <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		request, ok := readToolRequest(w, r)
		if !ok {
			return
		}
		if !request.Stream {
			http.Error(w, "expected a streaming request", http.StatusBadRequest)
			return
		}
		first, next := "Inspecting", " the changes\n\n"
		for _, message := range request.Messages {
			if message.Role != wireRoleUser {
				continue
			}
			if strings.Contains(string(message.Content), "show the log command") {
				first = "Read the log\n\n```sh\ngrep -n 'timeout' inbox.log\n``"
				next = "`\n\n"
				break
			}
			if strings.Contains(string(message.Content), "derive the mean") {
				first = "**注意：**误差 $\\varepsilon_i$ 来自 \\(N_0\\) 次采样，每次 $5。\n\n" +
					"```mermaid\nflowchart LR\n  A[采样] --> B[平均]\n```\n\n\\[ m = \\frac{s}{n} \\]\n\n下一步是 **加"
				next = "权**。\n\n"
				break
			}
			if strings.Contains(string(message.Content), "trace a long investigation") {
				first = "Initial evidence\n\n" + strings.Repeat("- Reviewing the previous result and checking 中文换行\n", 12) + "\nInspecting"
				break
			}
		}
		send := func(chunk string) error {
			if _, err := fmt.Fprintf(w, `data: {"id":"chatcmpl_probe","object":"chat.completion.chunk","created":1,"model":%q,"choices":[{"index":0,"delta":{"role":"assistant","content":%q},"finish_reason":null}]}`+"\n\n", request.Model, chunk); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
		if _, err := fmt.Fprintf(w, `data: {"id":"chatcmpl_probe","object":"chat.completion.chunk","created":1,"model":%q,"choices":[{"index":0,"delta":{"role":"assistant","reasoning_content":"not-public-model-evidence"},"finish_reason":null}]}`+"\n\n", request.Model); err != nil {
			return
		}
		if send(first) != nil {
			return
		}
		select {
		case <-resume:
			if send(next) == nil {
				writeModelTurn(w, request, modelTurn{content: "**All clear**\n\n    pass"})
			}
		case <-t.Context().Done():
		case <-r.Context().Done():
		}
	}
}

// HoldModelCall signals when the external provider receives a Run request and
// leaves its outcome unknown until the request or test ends.
func HoldModelCall(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	dispatched := make(chan struct{}, 1)
	done := t.Context().Done()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request modelRequest
		if err := json.UnmarshalRead(r.Body, &request); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if len(request.Tools) > 0 {
			select {
			case dispatched <- struct{}{}:
			case <-r.Context().Done():
				return
			}
		}
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, dispatched
}

func ReadWindows(t *testing.T, resume <-chan struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		serveModelTurn(w, r, func(request modelRequest) (modelTurn, bool) {
			for _, message := range slices.Backward(request.Messages) {
				switch {
				case message.Role == wireRoleTool:
					select {
					case <-resume:
						return modelTurn{content: "branch completed"}, true
					case <-t.Context().Done():
						return modelTurn{}, false
					case <-r.Context().Done():
						return modelTurn{}, false
					}
				case message.Role == wireRoleUser && strings.Contains(string(message.Content), "read separate windows"):
					return modelTurn{calls: []modelCall{
						{"read_first", "read", `{"path":"notes.txt","start_line":2,"max_lines":1}`},
						{"read_last", "read", `{"path":"notes.txt","start_line":4,"max_lines":1}`},
					}}, true
				}
			}
			return modelTurn{}, false
		})
	}
}

func PausedInteractiveModel(t *testing.T) (string, func()) {
	t.Helper()
	respond := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-respond:
			ServeInteractiveModel(w, r)
		case <-r.Context().Done():
		case <-t.Context().Done():
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, func() { close(respond) }
}

func ServeInteractiveModel(w http.ResponseWriter, r *http.Request) {
	serveModelTurn(w, r, func(request modelRequest) (modelTurn, bool) {
		for _, message := range slices.Backward(request.Messages) {
			content := string(message.Content)
			switch {
			case message.Role == wireRoleTool && message.ToolCallID == "enter_probe":
				return modelTurn{calls: []modelCall{{"plan_probe", "set_plan", `{"steps":[{"description":"Review the notes","status":"pending"}]}`}}}, true
			case message.Role == wireRoleTool && message.ToolCallID == "plan_probe":
				revision := 0
				for _, earlier := range request.Messages {
					if earlier.Role == wireRoleTool && earlier.ToolCallID == "plan_probe" {
						revision++
					}
				}
				return modelTurn{calls: []modelCall{{"exit_probe", "exit_plan_mode", fmt.Sprintf(`{"revision":%d}`, revision)}}}, true
			case message.Role == wireRoleTool && message.ToolCallID == findExternalToolID:
				return modelTurn{calls: []modelCall{{externalToolCallID, externalModelName, "{}"}}}, true
			case message.Role == wireRoleTool && message.ToolCallID == "find_value":
				return modelTurn{calls: []modelCall{{"rename_value", "edit", `{"path":"sample.go","old_string":"OldValue","new_string":"NewValue","replace_all":true}`}}}, true
			case message.Role == wireRoleTool && message.ToolCallID == "long_output":
				if strings.Contains(content, "read_tool_result") && !strings.Contains(content, "stage 2048") {
					return modelTurn{content: "received bounded preview"}, true
				}
				return modelTurn{content: "unexpected provider payload"}, true
			case message.Role == wireRoleTool && message.ToolCallID == "replay_source":
				var result string
				var page struct {
					ShellID string `json:"shell_id"`
				}
				if json.Unmarshal(message.Content, &result) != nil || json.Unmarshal([]byte(result), &page) != nil || page.ShellID == "" {
					return modelTurn{content: "missing background shell ID"}, true
				}
				args := fmt.Sprintf(`{"shell_id":%q,"offset":0,"wait":true}`, page.ShellID)
				return modelTurn{calls: []modelCall{{"replay_page", "read_shell_output", args}}}, true
			case message.Role == wireRoleTool:
				if message.ToolCallID == "shell_branch" || message.ToolCallID == "question_branch" {
					return modelTurn{content: "review completed"}, true
				}
				return modelTurn{content: "branch completed"}, true
			case message.Role != wireRoleUser:
				continue
			case strings.Contains(content, "show one matching path"):
				return modelTurn{calls: []modelCall{{"limited_paths", "glob", `{"pattern":"*.txt","max_results":1}`}}}, true
			case strings.Contains(content, "record the review"):
				return modelTurn{calls: []modelCall{{findExternalToolID, "search_tools", `{"names":["` + externalModelName + `"]}`}}}, true
			case strings.Contains(content, "run after cancellation"):
				return modelTurn{content: "input received"}, true
			case strings.Contains(content, "compare the delivery choices"):
				return modelTurn{content: "Before the choices\n\n```widget render\nprivate-widget-body\n```\n\nAfter the choices\n\n```widget\nordinary sample\n```\n\n- Example\n\n  ```widget render\n  nested sample\n  ```"}, true
			case strings.Contains(content, "show the release checklist"):
				return modelTurn{content: "## Checklist\n\n" + strings.Repeat("Check the release notes.\n\n\n\n", 8) +
					"```text\nskip first\nitem 你好\nitem two\nskip last\n```"}, true
			case strings.Contains(content, "逐组核对"):
				return modelTurn{content: "1. 核验本批。\n\n   > - 甲组记录。\n   > - 乙组归档。\n\n2. 核验结束。"}, true
			case strings.Contains(content, "引用核对步骤"):
				const step = "请按时间顺序核对每个阶段的记录，逐项保留原始命令和完整输出，再检查最后一行是否与预期结果完全一致。"
				return modelTurn{content: "> 1. " + step + "\n\n```text\n" + step + "\n```"}, true
			case strings.Contains(content, "explain the final check"):
				const step = "Compare the counts for each phase and keep the original copy until the final check confirms every record."
				return modelTurn{content: "1. " + step + "\n\n```text\n" + strings.Repeat("0123456789", 10) + "\n```"}, true
			case strings.Contains(content, "print a stage label"):
				return modelTurn{content: "```go\nfunc main() {\n\tfmt.Println(\"draft-stage-2\", \"校对第 33 行\")\n}\n```"}, true
			case strings.Contains(content, "如何避免重复写入"):
				return modelTurn{content: "1. 缓存已经写入的记录编号。\n   - 只保留本次提交成功的编号。\n   - 切换批次时清空缓存。\n" +
					"2. 检查 `writer.go` 与 **写入流程**，再决定是否执行下一步。\n" +
					"3. 对比 `cn-east-2` 的结果。请参照《处理手册》（第二版），确认完成。\n\n" +
					"> 核对时请保留之前的输出，排除重复写入的可能性。\n>\n> 保存校验记录。\n\n" +
					"```go\nwrite(\"核对编号。\")\n```\n\n最后核验日志。"}, true
			case strings.Contains(content, "请比较三个阶段的日志"):
				return modelTurn{content: "查找 `cn-east-2` 时，保留前一批的只读副本，确认**校验服务**已经恢复。" +
					"若仍有异常，请参照《处理手册》（第二版），再决定是否执行下一步。"}, true
			case strings.Contains(content, "show the archive log"):
				return modelTurn{content: "| Stage | Path |\n| --- | --- |\n" +
					"| Upload | /archive/reports/2026/region/snapshots/last-valid.jsonl |\n\n" +
					"```text\nfirst record\nretry 上海\nlast record\n```"}, true
			case strings.Contains(content, "compare the archive targets"):
				return modelTurn{content: "| 阶段 | 目标 | 结果 |\n| :--- | :--- | ---: |\n" +
					"| 01 输入 | `data/inbox.log` | 36 行 |\n" +
					"| 02 校验 | `cn-east-2` | 1 次超时 |\n" +
					"| 03 归档 | `/volumes/backup/2026-12-27/上海节点/snapshots/logs/requests/last-valid.jsonl` | 35 行 |\n\n" +
					"```sh\ngrep cn-east-2 data/inbox.log\n```"}, true
			case strings.Contains(content, "explain the rollout"):
				steps := func(name string) string {
					var list strings.Builder
					for i := range 12 {
						fmt.Fprintf(&list, "- %s %02d\n", name, i+1)
					}
					return list.String()
				}
				return modelTurn{content: "Three parts.\n\n## Prepare\n\n" + steps("prepare") + "\n**Switch over**\n\n" + steps("switch") + "\n### Clean up\n\n" + steps("clean")}, true
			case strings.Contains(content, "weigh the two caches"):
				return modelTurn{content: "- 取舍：\n\n" +
					"  | 方案 | 优点 | 位置 |\n  | --- | --- | --- |\n" +
					"  | 本地 | 第二次打开几乎不用等，断网也能看到上次的结果，实现只要改一个模块。 | `src/cache/adapters/local-store.ts` |\n" +
					"  | 远端 | 结果总是最新。 | `src/cache/remote.ts` |"}, true
			case strings.Contains(content, "propose a read-only plan"):
				return modelTurn{calls: []modelCall{{"enter_probe", "enter_plan_mode", "{}"}}}, true
			case strings.Contains(content, "exercise a long session plan"):
				return modelTurn{calls: []modelCall{{"progress", "set_plan", `{"steps":[{"description":"Collect the evidence","status":"completed"},{"description":"Inspect the draft","status":"in_progress"},{"description":"Resolve feedback","status":"pending"},{"description":"Recheck links","status":"pending"},{"description":"Share the revised report","status":"pending"},{"description":"Archive the supporting documents","status":"pending"}]}`}}}, true
			case strings.Contains(content, "print the filesystem tool name"):
				return modelTurn{calls: []modelCall{{"print_name", "shell", `{"command":"printf '%s' mkfs","description":"Print the tool name"}`}}}, true
			case strings.Contains(content, "exercise the shell branch"):
				return modelTurn{calls: []modelCall{{"shell_check", "shell", `{"command":"printf original","description":"Run contract checks"}`}}}, true
			case strings.Contains(content, "watch the background job"):
				return modelTurn{calls: []modelCall{{"watch_log", "shell", `{"command":"printf 'watcher %s\\n' ready; read -r line < release; printf 'watcher %s\\n' finished; exit 9","description":"Start the build watcher","auto_background_after_seconds":1}`}}}, true
			case strings.Contains(content, "inspect a paged build"):
				return modelTurn{calls: []modelCall{{"long_output", "shell", `{"command":"awk 'BEGIN {for (i=1; i<=4100; i++) printf \"stage %04d %052d\\n\", i, 0}'\nexit 7","description":"Collect build stages"}`}}}, true
			case strings.Contains(content, "follow through handoff"):
				return modelTurn{calls: []modelCall{{"handoff", "shell", `{"command":"printf 'builder %s\\n' ready; read -r line < split; printf 'phase \\344\\270'; read -r line < advance; printf '\\255文 builder %s\\n' linked; read -r line < finish; printf 'builder %s\\n' done","description":"Compile the workspace","auto_background_after_seconds":3}`}}}, true
			case strings.Contains(content, "reread the build log"):
				return modelTurn{calls: []modelCall{{"replay_source", "shell", `{"command":"printf 'row %s\\n' one stable; read -r line < advance; printf 'row %s\\n' stable; read -r line < finish; printf 'row %s\\n' done","description":"Watch staged output","auto_background_after_seconds":1}`}}}, true
			case strings.Contains(content, "follow the build log"):
				return modelTurn{calls: []modelCall{{"build_log", "shell", `{"command":"i=1; while [ $i -le 36 ]; do printf 'stage %02d\\n' $i; i=$((i+1)); done\nprintf 'compile %s\\nlink %s\\n\\033[2A\\r\\033[2Kcompile %s\\n\\033[2Klink %s\\n' queued pending running ready\nprintf 'obsolete progress\\r\\033[32m进度 %d%%\\033[0m\\033[K\\033]52;c;discarded\\007' 25 >&2\nread -r line < advance\nprintf '\\033[2A\\r\\033[2Kcompile %s\\n\\033[2Klink %s\\n' finished running\nprintf '\\r\\033[36m进度 %d%%\\033[0m\\r\\n' 75\nread -r line < finish\nprintf 'built %d targets\\n' 36","description":"Build the workspace"}`}}}, true
			case strings.Contains(content, "inspect proposed rename"):
				return modelTurn{calls: []modelCall{{"find_value", "grep", `{"pattern":"OldValue","path":"sample.go"}`}}}, true
			case strings.Contains(content, "inspect a long command"):
				return modelTurn{calls: []modelCall{{"long_check", "shell", `{"command":"printf 'opened\\n'\n` + strings.Repeat(`# review step\n`, 22) + `printf 'first\\nsecond\\nthird\\nlast result\\n'\nexit 7","description":"Check all stages"}`}}}, true
			case strings.Contains(content, "exercise the question branch"):
				return modelTurn{calls: []modelCall{{"questions", "ask_user", `{"questions":[{"question":"Describe intent"},{"question":"Choose platform","options":[{"label":"Linux"},{"label":"Darwin"}]},{"question":"Choose checks","options":[{"label":"Unit"},{"label":"Integration"}],"multi_select":true}]}`}}}, true
			case strings.Contains(content, "interrupt review"):
				return modelTurn{calls: []modelCall{
					{"shell_branch", "delegate_task", `{"summary":"Review command","instructions":"exercise the shell branch"}`},
					{"question_branch", "delegate_task", `{"summary":"Review questions","instructions":"exercise the question branch"}`},
				}}, true
			}
		}
		return modelTurn{content: "input received"}, true
	})
}
