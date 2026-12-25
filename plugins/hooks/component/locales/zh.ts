export const zh: Record<string, string> = {
  "event.PreToolUse": "工具运行前",
  "event.PreToolUse.matched": "“{{tool}}”运行前",
  "event.PostToolUse": "工具运行后",
  "event.PostToolUse.matched": "“{{tool}}”运行后",
  "event.UserPromptSubmit": "发送消息时",
  "event.SessionStart": "会话开始时",
  "event.PreCompact": "压缩上下文前",
  "event.Stop": "运行结束时",
  "event.Notification": "等待你处理时",
  inject: "加入上下文",
  required: "失败时拦截",
  "scope.global": "所有文件夹",
  "scope.repository": "此仓库",
  trust: "信任此仓库的钩子",
  "trust.sub":
    "它们会在你的电脑上运行命令，请先看一遍。文件一有改动，信任就会失效。",
  "trust.changed": "这些钩子刚刚有改动，请重新看一遍再决定。",
  empty: "还没有钩子",
  "empty.sub":
    "钩子会在固定的时机运行你自己的命令，或者把一段文字加入上下文。写在 ~/.flame/hooks.json 里对所有文件夹生效，写在仓库的 .flame/hooks.json 里只对该仓库生效，例如：",
  example: "钩子文件示例",
  "read.failed": "无法读取钩子。",
};
