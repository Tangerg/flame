export const VISUAL_AGENT_SCENARIOS = [
  { id: "empty", title: { en: "Empty", "zh-CN": "空白" } },
  { id: "runtime-down", title: { en: "Runtime down", "zh-CN": "运行时离线" } },
  { id: "new-session", title: { en: "New session", "zh-CN": "新建会话" } },
  { id: "idle", title: { en: "Idle", "zh-CN": "空闲" } },
  { id: "running", title: { en: "Running", "zh-CN": "运行中" } },
  { id: "answer-opening", title: { en: "Answer opening", "zh-CN": "开始回答" } },
  { id: "steer", title: { en: "Steer", "zh-CN": "追加指令" } },
  { id: "waiting", title: { en: "Waiting", "zh-CN": "等待批准" } },
  { id: "question", title: { en: "Question", "zh-CN": "提问" } },
  { id: "terminal", title: { en: "Terminal", "zh-CN": "已结束" } },
  { id: "canceled", title: { en: "Canceled", "zh-CN": "已取消" } },
  { id: "error", title: { en: "Error", "zh-CN": "错误" } },
  { id: "provider-error", title: { en: "Provider error", "zh-CN": "模型服务错误" } },
  { id: "recovery", title: { en: "Recovery", "zh-CN": "恢复" } },
  { id: "cwd-missing", title: { en: "Folder gone", "zh-CN": "目录缺失" } },
  { id: "delegated", title: { en: "Delegated tree", "zh-CN": "委派树" } },
  { id: "long-content", title: { en: "Long content", "zh-CN": "长内容" } },
  { id: "long-conversation", title: { en: "Long conversation", "zh-CN": "长对话" } },
  { id: "history-paged", title: { en: "Earlier messages", "zh-CN": "较早的消息" } },
  { id: "prose-blocks", title: { en: "Reading blocks", "zh-CN": "正文阅读" } },
  { id: "code-reading", title: { en: "Code reading", "zh-CN": "代码阅读" } },
  { id: "code-history", title: { en: "Code history", "zh-CN": "代码历史" } },
  { id: "table-reading", title: { en: "Table reading", "zh-CN": "表格阅读" } },
  { id: "reference-notes", title: { en: "Reference notes", "zh-CN": "引用注释" } },
  { id: "math-content", title: { en: "Mathematics", "zh-CN": "数学公式" } },
  { id: "callouts", title: { en: "Callouts", "zh-CN": "提示框" } },
  { id: "narrative", title: { en: "Narrative", "zh-CN": "叙述" } },
  { id: "tool-shells", title: { en: "Tool shells", "zh-CN": "命令工具" } },
  { id: "tool-search", title: { en: "Tool search", "zh-CN": "搜索工具" } },
  { id: "tool-remote", title: { en: "Tool remote", "zh-CN": "远程工具" } },
  { id: "tool-agentic", title: { en: "Tool agentic", "zh-CN": "智能体工具" } },
  { id: "tool-tail", title: { en: "Tool tail", "zh-CN": "后续工具" } },
  { id: "tool-skill-pages", title: { en: "Skill pages", "zh-CN": "技能分页" } },
  { id: "genui-report", title: { en: "Generated report", "zh-CN": "生成的报告" } },
  { id: "question-multi", title: { en: "Question · multi", "zh-CN": "多项提问" } },
  { id: "waves", title: { en: "Waves", "zh-CN": "多轮工具调用" } },
] as const;

export type VisualAgentState = (typeof VISUAL_AGENT_SCENARIOS)[number]["id"];

export function isVisualAgentState(value: string | null): value is VisualAgentState {
  return VISUAL_AGENT_SCENARIOS.some(({ id }) => id === value);
}
