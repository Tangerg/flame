import type { ButtonProps, Tone } from "@flame/ui";
import type { LabVariant } from "./story";

export const foundationViews = {
  styles: { id: "styles", title: { en: "Styles", "zh-CN": "样式对照" } },
  sizes: { id: "sizes", title: { en: "Sizes", "zh-CN": "尺寸对照" } },
  states: { id: "states", title: { en: "States", "zh-CN": "状态对照" } },
  editable: { id: "editable", title: { en: "Editable", "zh-CN": "可编辑" } },
  disabled: { id: "disabled", title: { en: "Disabled", "zh-CN": "禁用" } },
  pending: { id: "pending", title: { en: "Pending", "zh-CN": "处理中" } },
  invalid: { id: "invalid", title: { en: "Invalid", "zh-CN": "验证错误" } },
  searched: { id: "searched", title: { en: "Searched", "zh-CN": "可搜索" } },
  autosize: { id: "autosize", title: { en: "Autosize", "zh-CN": "自动高度" } },
  continuous: { id: "continuous", title: { en: "Continuous", "zh-CN": "连续值" } },
  stepped: { id: "stepped", title: { en: "Stepped", "zh-CN": "步进值" } },
  compact: { id: "compact", title: { en: "Compact", "zh-CN": "紧凑" } },
  comfortable: { id: "comfortable", title: { en: "Comfortable", "zh-CN": "舒展" } },
  top: { id: "top", title: { en: "Top", "zh-CN": "上方" } },
  right: { id: "right", title: { en: "Right", "zh-CN": "右侧" } },
  bottom: { id: "bottom", title: { en: "Bottom", "zh-CN": "下方" } },
  left: { id: "left", title: { en: "Left", "zh-CN": "左侧" } },
  sm: { id: "sm", title: { en: "Small", "zh-CN": "小号" } },
  md: { id: "md", title: { en: "Medium", "zh-CN": "中号" } },
  lg: { id: "lg", title: { en: "Large", "zh-CN": "大号" } },
  confirmation: { id: "confirmation", title: { en: "Confirmation", "zh-CN": "操作确认" } },
  plain: { id: "plain", title: { en: "Plain", "zh-CN": "普通" } },
  row: { id: "row", title: { en: "Row", "zh-CN": "列表行" } },
  retained: { id: "retained", title: { en: "Retain draft", "zh-CN": "保留草稿" } },
  standalone: { id: "standalone", title: { en: "Standalone", "zh-CN": "独立面板" } },
  page: { id: "page", title: { en: "Hosted page", "zh-CN": "托管页面" } },
  list: { id: "list", title: { en: "List", "zh-CN": "列表" } },
  ranked: { id: "ranked", title: { en: "Shares and details", "zh-CN": "占比与详情" } },
  scrolling: { id: "scrolling", title: { en: "Scrolling", "zh-CN": "滚动" } },
  cards: { id: "cards", title: { en: "Cards", "zh-CN": "卡片" } },
  short: { id: "short", title: { en: "Short source", "zh-CN": "短源码" } },
  long: { id: "long", title: { en: "Long source", "zh-CN": "长源码" } },
  document: { id: "document", title: { en: "Page to read", "zh-CN": "整页阅读" } },
  record: { id: "record", title: { en: "In a record", "zh-CN": "记录正文" } },
  note: { id: "note", title: { en: "Note", "zh-CN": "备注" } },
  tip: { id: "tip", title: { en: "Tip", "zh-CN": "提示" } },
  important: { id: "important", title: { en: "Important", "zh-CN": "重要" } },
  warning: { id: "warning", title: { en: "Warning", "zh-CN": "警告" } },
  caution: { id: "caution", title: { en: "Caution", "zh-CN": "注意" } },
  thumbnail: { id: "thumbnail", title: { en: "Thumbnail and lightbox", "zh-CN": "缩略图与灯箱" } },
  viewport: { id: "viewport", title: { en: "Image viewport", "zh-CN": "图片视口" } },
  retry: { id: "retry", title: { en: "Retry", "zh-CN": "失败重试" } },
  gallery: { id: "gallery", title: { en: "Gallery", "zh-CN": "多图浏览" } },
  folding: { id: "folding", title: { en: "Long message", "zh-CN": "长消息" } },
  held: { id: "held", title: { en: "Waiting for an answer", "zh-CN": "等待回答" } },
  summary: { id: "summary", title: { en: "Summary", "zh-CN": "摘要" } },
  running: { id: "running", title: { en: "In progress", "zh-CN": "进行中" } },
  multiple: { id: "multiple", title: { en: "Multiple selection", "zh-CN": "多选" } },
  numbered: { id: "numbered", title: { en: "Number keys", "zh-CN": "数字键选择" } },
  paged: { id: "paged", title: { en: "Multiple questions", "zh-CN": "多道问题" } },
  minutes: { id: "minutes", title: { en: "Minutes", "zh-CN": "显示到分" } },
  seconds: { id: "seconds", title: { en: "Seconds", "zh-CN": "显示到秒" } },
  direct: { id: "direct", title: { en: "Open from a link", "zh-CN": "从链接打开" } },
  grouped: { id: "grouped", title: { en: "Grouped results", "zh-CN": "分组结果" } },
  inspect: { id: "inspect", title: { en: "Reveal when clipped", "zh-CN": "聚焦查看完整路径" } },
  unicode: { id: "unicode", title: { en: "Multilingual path", "zh-CN": "多语言路径" } },
  wrapped: { id: "wrapped", title: { en: "Wrapped", "zh-CN": "自动折行" } },
  literal: { id: "literal", title: { en: "Monospace", "zh-CN": "等宽路径" } },
  duplicates: { id: "duplicates", title: { en: "Same filename", "zh-CN": "同名文件" } },
  kinds: { id: "kinds", title: { en: "Files and folders", "zh-CN": "文件与目录" } },
  line: { id: "line", title: { en: "Line numbers", "zh-CN": "按行定位" } },
  split: { id: "split", title: { en: "Side by side", "zh-CN": "并排对比" } },
  oneFile: { id: "one-file", title: { en: "One file", "zh-CN": "单个文件" } },
  info: { id: "info", title: { en: "Information", "zh-CN": "提示" } },
  success: { id: "success", title: { en: "Success", "zh-CN": "成功" } },
  stale: { id: "stale", title: { en: "Refresh failed", "zh-CN": "刷新失败" } },
  loading: { id: "loading", title: { en: "Loading", "zh-CN": "首次加载" } },
  empty: { id: "empty", title: { en: "Empty", "zh-CN": "空结果" } },
  ready: { id: "ready", title: { en: "Loaded", "zh-CN": "已加载" } },
  filtered: { id: "filtered", title: { en: "Filtered", "zh-CN": "已筛选" } },
  noMatches: { id: "no-matches", title: { en: "No matches", "zh-CN": "无匹配项" } },
  mixed: { id: "mixed", title: { en: "Mixed attachments", "zh-CN": "混合附件" } },
  sent: { id: "sent", title: { en: "Sent", "zh-CN": "已发送" } },
  tile: { id: "tile", title: { en: "Square thumbnail", "zh-CN": "方形缩略图" } },
  inline: { id: "inline", title: { en: "Inline", "zh-CN": "行内" } },
  excerpt: { id: "excerpt", title: { en: "Excerpt", "zh-CN": "摘录" } },
  snippet: { id: "snippet", title: { en: "Code snippet", "zh-CN": "代码片段" } },
  largeCount: { id: "large-count", title: { en: "Many pages", "zh-CN": "多页" } },
  menu: { id: "menu", title: { en: "Menu", "zh-CN": "菜单" } },
  single: { id: "single", title: { en: "Single image", "zh-CN": "单图操作" } },
} as const satisfies Record<string, LabVariant>;

export const foundationButtonVariants = [
  "primary",
  "tertiary",
  "outline",
  "ghost",
  "danger",
  "danger-soft",
] as const satisfies readonly NonNullable<ButtonProps["variant"]>[];

export const foundationControlSizes = ["sm", "md", "lg"] as const satisfies readonly NonNullable<
  ButtonProps["size"]
>[];

export const foundationTones = [
  "default",
  "accent",
  "success",
  "warning",
  "danger",
] as const satisfies readonly Tone[];

export function foundationPlacement(value: string): "top" | "right" | "bottom" | "left" {
  const { top, right, bottom, left } = foundationViews;
  if (value === top.id || value === right.id || value === bottom.id || value === left.id)
    return value;
  throw new Error(`unknown foundation placement: ${value}`);
}
