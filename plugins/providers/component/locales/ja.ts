export const ja: Record<string, string> = {
  "providers.unavailable": "プロバイダーを利用できません",
  "providers.connection.remove": "保存済みの接続を削除",
  "providers.connection.remove.title": "保存済みの接続を削除しますか？",
  "providers.connection.remove.body":
    "Flame は {{provider}} の保存済みベース URL と API キーを削除します。",
  "providers.connection.removed": "保存済みの接続を削除しました。",
  "providers.apiKey.replace": "API キーを置き換え…",
  "providers.apiKey.clear": "保存済みキーを削除",
  "providers.apiKey.clear.title": "保存済みキーを削除しますか？",
  "providers.apiKey.clear.body":
    "{{provider}} の保存済み API キーが失われます。再接続するには貼り付け直す必要があります。",
  "providers.apiKey.aria": "{{provider}} の API キー",
  "providers.baseUrl.mount":
    "ゲートウェイのマウント先を入力してください。SDK は {{suffix}} を追加します。",
  "providers.baseUrl.apiBase":
    "ゲートウェイのバージョンパスを含む完全な API ベース URL を指定してください。",
  "providers.baseUrl.appends":
    "SDK は {{suffix}} を追加します。実際の API パスは {{path}} です。",
  "providers.baseUrl.suffix":
    "エンドポイントのパスは {{suffix}} で終わる必要があります。",
  "providers.baseUrl.invalid":
    "認証情報、クエリ、フラグメントを含まない HTTP(S) URL を入力してください。",
  "providers.baseUrl.aria": "{{provider}} のベース URL",
  "providers.key": "API キー設定済み",
  "providers.testOutcome.unknown": "接続テストの結果は不明です。",
  "providers.save": "保存",
  "providers.saving": "保存中…",
  "providers.test": "テスト",
  "providers.testing": "テスト中…",
  "providers.connectionOk": "接続は正常です",
  "providers.models.error": "モデルを読み込めませんでした。",
  "providers.filter": "プロバイダーを検索…",
  "providers.filter.clear": "プロバイダー検索をクリア",
  "providers.filter.empty": "「{{query}}」に一致するプロバイダーはありません。",
  "providers.configured": "設定済みのプロバイダー",
  "providers.available": "追加できるプロバイダー",
  "providers.empty": "プロバイダーがありません",
  "providers.empty.sub":
    "Runtime はサポートされている LLM プロバイダーを報告していません。",
  "providers.managed": "管理対象",
  "providers.unlink": "管理キーのリンクを解除",
  "providers.unlink.title": "管理キーのリンクを解除しますか？",
  "providers.unlink.body":
    "{{provider}} の参照を削除します。管理キーは保持されます。",
  "providers.fromEnv": "環境変数から",
  "providers.utility.title": "補助モデル",
  "providers.utility.desc": "要約、タイトル、事実抽出に使うモデルです。",
  "providers.utility.main": "Runtime の既定モデルを使用",
  "providers.embedding.title": "埋め込みモデル",
  "providers.embedding.desc": "エージェントメモリのランキングを改善します。",
  "providers.embedding.off": "オフ",
  "providers.embedding.none":
    "OpenAI など、埋め込みに対応したプロバイダーを追加してください。",
  "providers.testOutcome.notConfigured":
    "先にプロバイダーの設定を完了してください。",
  "providers.testOutcome.failed":
    "プロバイダーに接続できないか、テストリクエストが拒否されました。",
  "providers.apiKey.label": "API キー",
  "providers.baseUrl.label": "ベース URL",
  "providers.baseUrl.labelRequired": "ベース URL · 必須",
  "providers.baseUrl.required":
    "このプロバイダーを保存するにはベース URL が必要です。",
  "providers.saveAndTest": "保存してテスト",
  "providers.saved": "保存しました",
  "providers.role.loadError":
    "この設定を読み込めないため、現在の値は不明です。",
  "providers.role.stale":
    "最後に取得した値を表示しています（更新に失敗しました）。",
  "providers.notConfigured": "未設定",
  "providers.role.unlisted": "現在のモデルはカタログに掲載されていません。",
  "providers.setup.done":
    "プロバイダーの準備ができました。設定を閉じると戻れます。下書きはそのままです。",
  "providers.roles.heading": "モデルの役割",
  "rpcError.invalid_credentials":
    "プロバイダーが API キーを拒否しました — プロバイダー設定で確認してください。",
  "rpcError.timeout":
    "モデルプロバイダーへのリクエストがタイムアウトしました — 接続を確認して再試行してください。",
  title: "モデルプロバイダー",
  cancel: "キャンセル",
  reading: "読み込み中…",
  refresh: "更新",
  retry: "再試行",
  "command.uncertain":
    "元のコマンドの結果は未確認です。別のコマンドを実行したりカタログを切り替えたりする前に照合してください。",
  "command.reconcile": "元のコマンドを照合",
  "command.confirmed": "元の結果を確認済み",
  "read.retained": "最後に受け入れた読み取りを保持しています。",
  close: "閉じる",
  "providers.embedding.noPreset":
    "設定済みのプロバイダーには、プリセットの埋め込みモデルがありません。",
};
