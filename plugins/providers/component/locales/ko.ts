export const ko: Record<string, string> = {
  "providers.unavailable": "제공업체를 사용할 수 없음",
  "providers.connection.remove": "저장된 연결 삭제",
  "providers.connection.remove.title": "저장된 연결을 삭제할까요?",
  "providers.connection.remove.body":
    "Flame이 {{provider}}의 저장된 기본 URL과 API 키를 삭제합니다.",
  "providers.connection.removed": "저장된 연결을 삭제했습니다.",
  "providers.apiKey.replace": "API 키 교체…",
  "providers.apiKey.clear": "저장된 키 제거",
  "providers.apiKey.clear.title": "저장된 키를 제거할까요?",
  "providers.apiKey.clear.body":
    "{{provider}}의 저장된 API 키가 사라집니다. 다시 연결하려면 키를 다시 붙여넣어야 합니다.",
  "providers.apiKey.aria": "{{provider}} API 키",
  "providers.baseUrl.mount":
    "게이트웨이 마운트 주소를 입력하세요. SDK가 {{suffix}}을(를) 추가합니다.",
  "providers.baseUrl.apiBase":
    "게이트웨이의 버전 경로를 포함한 전체 API 기본 주소를 입력하세요.",
  "providers.baseUrl.appends":
    "SDK가 {{suffix}}을(를) 추가합니다. 최종 API 경로는 {{path}}입니다.",
  "providers.baseUrl.suffix":
    "엔드포인트 경로는 {{suffix}}(으)로 끝나야 합니다.",
  "providers.baseUrl.invalid":
    "인증 정보, 쿼리 또는 프래그먼트가 없는 HTTP(S) URL을 입력하세요.",
  "providers.baseUrl.aria": "{{provider}} 기본 URL",
  "providers.key": "API 키 설정됨",
  "providers.testOutcome.unknown": "연결 테스트 결과를 확인할 수 없습니다.",
  "providers.save": "저장",
  "providers.saving": "저장 중…",
  "providers.test": "테스트",
  "providers.testing": "테스트 중…",
  "providers.connectionOk": "연결 정상",
  "providers.models.error": "모델을 불러올 수 없습니다.",
  "providers.filter": "공급자 검색…",
  "providers.filter.clear": "공급자 검색 지우기",
  "providers.filter.empty": "“{{query}}”에 일치하는 공급자가 없습니다.",
  "providers.configured": "구성된 제공자",
  "providers.available": "추가할 수 있는 제공자",
  "providers.empty": "제공자 없음",
  "providers.empty.sub": "Runtime이 지원되는 LLM 제공자를 보고하지 않습니다.",
  "providers.managed": "관리형",
  "providers.unlink": "관리형 키 연결 해제",
  "providers.unlink.title": "관리형 키 연결을 해제할까요?",
  "providers.unlink.body":
    "{{provider}}의 키 참조를 제거합니다. 관리형 키는 그대로 유지됩니다.",
  "providers.fromEnv": "환경 변수에서",
  "providers.utility.title": "보조 모델",
  "providers.utility.desc": "요약, 제목, 사실 추출용 모델입니다.",
  "providers.utility.main": "Runtime 기본 모델 사용",
  "providers.embedding.title": "임베딩 모델",
  "providers.embedding.desc": "에이전트 메모리 순위를 개선합니다.",
  "providers.embedding.off": "끔",
  "providers.embedding.none":
    "OpenAI처럼 임베딩을 지원하는 제공자를 추가하세요.",
  "providers.testOutcome.notConfigured": "먼저 제공자 구성을 완료하세요.",
  "providers.testOutcome.failed":
    "제공자에 연결할 수 없거나 테스트 요청이 거부됐습니다.",
  "providers.apiKey.label": "API 키",
  "providers.baseUrl.label": "기본 URL",
  "providers.baseUrl.labelRequired": "기본 URL · 필수",
  "providers.baseUrl.required": "이 제공자를 저장하려면 기본 URL이 필요합니다.",
  "providers.saveAndTest": "저장 후 테스트",
  "providers.saved": "저장됨",
  "providers.role.loadError":
    "이 설정을 불러올 수 없어 현재 값을 알 수 없습니다.",
  "providers.role.stale":
    "마지막으로 확인된 값을 표시 중입니다 — 새로 고침에 실패했습니다.",
  "providers.notConfigured": "미설정",
  "providers.role.unlisted": "현재 모델은 카탈로그에 등록되어 있지 않습니다.",
  "providers.setup.done":
    "제공자가 준비되었습니다. 설정을 닫고 돌아가면 초안이 그대로 있습니다.",
  "providers.roles.heading": "모델 역할",
  "rpcError.invalid_credentials":
    "제공자가 API 키를 거부했습니다 — 제공자 설정에서 확인하세요.",
  "rpcError.timeout":
    "모델 제공자 요청이 시간 초과되었습니다 — 연결을 확인하고 다시 시도하세요.",
  title: "모델 제공자",
  cancel: "취소",
  reading: "불러오는 중…",
  refresh: "새로 고침",
  retry: "다시 시도",
  "command.uncertain":
    "원래 명령의 결과가 확인되지 않았습니다. 다른 명령을 실행하거나 카탈로그를 전환하기 전에 조정하세요.",
  "command.reconcile": "원래 명령 대조",
  "command.confirmed": "원래 결과 확인됨",
  "read.retained": "마지막으로 수락된 읽기를 유지합니다.",
  close: "닫기",
  "providers.embedding.noPreset":
    "구성된 제공자에 사전 설정된 임베딩 모델이 없습니다.",
};
