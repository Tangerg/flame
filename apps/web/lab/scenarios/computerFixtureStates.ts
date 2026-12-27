export const COMPUTER_FIXTURE_VARIANTS = [
  { id: "default", title: { en: "Not in use", "zh-CN": "未开始控制" } },
  { id: "unconfigured", title: { en: "No engine chosen", "zh-CN": "未指定引擎" } },
  { id: "form", title: { en: "Request with a form", "zh-CN": "带表单的请求" } },
  { id: "url", title: { en: "Request to open a page", "zh-CN": "打开网页的请求" } },
  { id: "stuck", title: { en: "Engine may still run", "zh-CN": "引擎可能仍在运行" } },
  { id: "lost", title: { en: "Connection lost", "zh-CN": "连接中断" } },
  { id: "receipt", title: { en: "Missing run receipt", "zh-CN": "运行回执未送达" } },
  { id: "answer", title: { en: "Missing answer receipt", "zh-CN": "答复回执未送达" } },
  { id: "history", title: { en: "Pages of operations", "zh-CN": "多页操作记录" } },
  { id: "images", title: { en: "Recorded images", "zh-CN": "记录的图片" } },
  { id: "unreadable", title: { en: "Unreadable image", "zh-CN": "无法读取的图片" } },
  { id: "resources", title: { en: "Captured resources", "zh-CN": "捕获的资源" } },
  { id: "unreadable-audio", title: { en: "Unreadable audio", "zh-CN": "无法读取的音频" } },
  { id: "links", title: { en: "Resource links", "zh-CN": "资源链接" } },
] as const;

export type ComputerFixtureState = (typeof COMPUTER_FIXTURE_VARIANTS)[number]["id"];
