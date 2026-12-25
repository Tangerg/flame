export const zhTW: Record<string, string> = {
  "event.PreToolUse": "工具執行前",
  "event.PreToolUse.matched": "「{{tool}}」執行前",
  "event.PostToolUse": "工具執行後",
  "event.PostToolUse.matched": "「{{tool}}」執行後",
  "event.UserPromptSubmit": "傳送訊息時",
  "event.SessionStart": "工作階段開始時",
  "event.PreCompact": "壓縮上下文前",
  "event.Stop": "執行結束時",
  "event.Notification": "等待你處理時",
  inject: "加入上下文",
  required: "失敗時攔截",
  "scope.global": "所有資料夾",
  "scope.repository": "此儲存庫",
  trust: "信任此儲存庫的掛鉤",
  "trust.sub":
    "它們會在你的電腦上執行命令，請先看一遍。檔案一有變更，信任就會失效。",
  "trust.changed": "這些掛鉤剛剛有變更，請重新看一遍再決定。",
  empty: "還沒有掛鉤",
  "empty.sub":
    "掛鉤會在固定的時機執行你自己的命令，或把一段文字加入上下文。寫在 ~/.flame/hooks.json 裡對所有資料夾生效，寫在儲存庫的 .flame/hooks.json 裡只對該儲存庫生效，例如：",
  example: "掛鉤檔案範例",
  "read.failed": "無法讀取掛鉤。",
};
