export const ko: Record<string, string> = {
  "event.PreToolUse": "도구 실행 전",
  "event.PreToolUse.matched": "‘{{tool}}’ 실행 전",
  "event.PostToolUse": "도구 실행 후",
  "event.PostToolUse.matched": "‘{{tool}}’ 실행 후",
  "event.UserPromptSubmit": "메시지를 보낼 때",
  "event.SessionStart": "세션이 시작될 때",
  "event.PreCompact": "컨텍스트 압축 전",
  "event.Stop": "실행이 끝날 때",
  "event.Notification": "사용자를 기다릴 때",
  inject: "컨텍스트에 추가",
  required: "실패하면 차단",
  "scope.global": "모든 폴더",
  "scope.repository": "이 저장소",
  trust: "이 저장소의 훅 신뢰",
  "trust.sub":
    "내 컴퓨터에서 명령을 실행하므로 먼저 내용을 확인하세요. 파일이 변경되면 신뢰가 해제됩니다.",
  "trust.changed": "훅이 방금 변경되었습니다. 다시 확인한 뒤 결정하세요.",
  empty: "아직 훅이 없습니다",
  "empty.sub":
    "훅은 정해진 시점에 내 명령을 실행하거나 컨텍스트에 텍스트를 추가합니다. 모든 폴더에서 쓰려면 ~/.flame/hooks.json에, 한 저장소에서만 쓰려면 그 안의 .flame/hooks.json에 작성하세요. 예:",
  example: "훅 파일 예시",
  "read.failed": "훅을 읽을 수 없습니다.",
};
