import { type CSSProperties } from "react";
import { Button, ToggleButton } from "@flame/ui";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  color,
  layout,
  radius,
  space,
  surface,
  weight,
} from "@flame/ui/tokens.stylex";
const en = {
  notify: "Notify on next command finish",
  waiting: "Cancel reminder",
  noNotify: "System notification unavailable",
  jump: "Jump to last failure",
  clipped: "Earlier output left the scrollback buffer.",
  links: "Local URLs",
  noLinks: "No local URLs in terminal output",
  finished: "Command finished",
  stopTab: "Close this tab and stop its connected process",

  openWebKit: "Open WebKit",
  nativeDetail: "Native input and selection in a private view",
  chromeDetail: "Element picker, page errors and live text sharing",
  stopLoading: "Stop loading",

  external: "Open externally",
  openChrome: "Open Chrome",

  inspect: "Pick element",
  diagnostics: "Page errors",
  screenshot: "Screenshot",
  body: "Share live page text",
  noContent: "Nothing to capture",
  previewKeys: "Press Shift+Escape to return to the address field.",

  newTerminal: "New terminal",
  rename: "Rename",
  remove: "Close tab",
  split: "Split",
  single: "Single pane",
  find: "Find",
  previous: "Previous",
  next: "Next",
  attach: "Add to message",
  selection: "Selection",
  screen: "Viewport",
  command: "Last command",
  status: "Exit",
  raw: "Share live output",
  detach: "Detach",
  reconnect: "Reconnect",
  detached: "Reconnect within one minute to keep this process.",
  cancel: "Cancel",
  added: "Added to message",
  empty: "No matches",
  zoom: "Text size",
  closeFind: "Close find",

  terminal: "Terminal",
  browser: "Browser",
  choose: "Open a session with a workspace to use this view.",
  openTerminal: "Open terminal",
  opening: "Connecting…",
  close: "Stop",
  share: "Share with AI",
  unshare: "Stop sharing",
  shared: "Shared with AI",
  unavailable: "Could not connect to the local workspace console.",
  stalled:
    "The connection stopped reading input. Open a new session in this pane.",
  composerUnavailable: "The session composer is unavailable.",
  address: "Page address",
  go: "Go",
  back: "Back",
  forward: "Forward",
  reload: "Reload",
  enterAddress: "Enter a website or a local development address.",
  preview: "Current browser viewport",
} as const;
const zh: Record<keyof typeof en, string> = {
  notify: "下一条命令结束时提醒",
  waiting: "取消提醒",
  noNotify: "系统通知不可用",
  jump: "定位最近的失败",
  clipped: "更早的输出已超出回滚缓冲区。",
  links: "本地地址",
  noLinks: "终端输出中没有本地地址",
  finished: "命令已结束",
  stopTab: "关闭此标签并结束已连接的进程",

  openWebKit: "打开 WebKit",
  nativeDetail: "原生输入与选区，使用独立临时会话",
  chromeDetail: "元素拾取、页面错误和实时正文共享",
  stopLoading: "停止加载",

  external: "在系统浏览器中打开",
  openChrome: "打开 Chrome",

  inspect: "选取元素",
  diagnostics: "页面错误",
  screenshot: "截图",
  body: "共享整页实时正文",
  noContent: "没有可提取的内容",
  previewKeys: "按 Shift+Esc 返回地址栏。",

  newTerminal: "新建终端",
  rename: "重命名",
  remove: "关闭标签",
  split: "分屏",
  single: "取消分屏",
  find: "查找",
  previous: "上一个",
  next: "下一个",
  attach: "添加到消息",
  selection: "选区",
  screen: "当前画面",
  command: "上一条命令",
  status: "退出码",
  raw: "共享实时输出",
  detach: "暂时断开",
  reconnect: "重新连接",
  detached: "一分钟内可重新连接到原进程。",
  cancel: "取消",
  added: "已添加到消息",
  empty: "无匹配项",
  zoom: "字号",
  closeFind: "关闭查找",

  terminal: "终端",
  browser: "浏览器",
  choose: "打开有工作区的会话后使用此视图。",
  openTerminal: "打开终端",
  opening: "正在连接…",
  close: "停止",
  share: "与 AI 共享",
  unshare: "停止共享",
  shared: "已与 AI 共享",
  unavailable: "无法连接本机的工作区控制台。",
  stalled: "连接已停止接收输入。请重新打开此面板的会话。",
  composerUnavailable: "当前会话的输入框不可用。",
  address: "网页地址",
  go: "打开",
  back: "后退",
  forward: "前进",
  reload: "刷新",
  enterAddress: "输入网站或本地开发地址。",
  preview: "当前浏览器画面",
};
const zhTW: Record<keyof typeof en, string> = {
  notify: "下一個指令結束時提醒",
  waiting: "取消提醒",
  noNotify: "系統通知無法使用",
  jump: "前往最近的失敗",
  clipped: "更早的輸出已超出回捲緩衝區。",
  links: "本機網址",
  noLinks: "終端輸出中沒有本機網址",
  finished: "指令已結束",
  stopTab: "關閉此分頁並結束已連接的程序",

  openWebKit: "開啟 WebKit",
  nativeDetail: "原生輸入與選取，使用獨立暫存工作階段",
  chromeDetail: "元素選取、頁面錯誤與即時內文分享",
  stopLoading: "停止載入",

  external: "在系統瀏覽器中開啟",
  openChrome: "開啟 Chrome",

  inspect: "選取元素",
  diagnostics: "頁面錯誤",
  screenshot: "截圖",
  body: "分享即時網頁全文",
  noContent: "沒有可擷取的內容",
  previewKeys: "按 Shift+Esc 返回網址列。",

  newTerminal: "新增終端機",
  rename: "重新命名",
  remove: "關閉分頁",
  split: "分割",
  single: "單一窗格",
  find: "尋找",
  previous: "上一個",
  next: "下一個",
  attach: "加入訊息",
  selection: "選取範圍",
  screen: "目前畫面",
  command: "上一個指令",
  status: "結束碼",
  raw: "分享即時輸出",
  detach: "暫時中斷",
  reconnect: "重新連線",
  detached: "一分鐘內可重新連線至原程序。",
  cancel: "取消",
  added: "已加入訊息",
  empty: "無相符項目",
  zoom: "字級",
  closeFind: "關閉尋找",

  terminal: "終端機",
  browser: "瀏覽器",
  choose: "開啟有工作區的對話後使用此檢視。",
  openTerminal: "開啟終端機",
  opening: "正在連線…",
  close: "停止",
  share: "與 AI 分享",
  unshare: "停止分享",
  shared: "已與 AI 分享",
  unavailable: "無法連線至本機的工作區主控台。",
  stalled: "連線已停止接收輸入。請重新開啟此面板的連線。",
  composerUnavailable: "目前對話的輸入框無法使用。",
  address: "網頁位址",
  go: "開啟",
  back: "上一頁",
  forward: "下一頁",
  reload: "重新整理",
  enterAddress: "輸入網站或本機開發位址。",
  preview: "目前的瀏覽器畫面",
};
export const catalogs = { en, zh, "zh-TW": zhTW };

export const styles = {
  pane: {
    height: "100%",
    minHeight: 0,
    display: "flex",
    flexDirection: "column",
    gap: layout.contentGap,
    padding: layout.compactGutter,
  },
  toolbar: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
  directory: {
    display: "flex",
    alignItems: "center",
    gap: space.s1_5,
    flex: "1 1 10ch",
    minWidth: 0,
    fontWeight: weight.medium,
  },
  directoryName: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  terminal: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
    color: color.foreground,
  },
  address: {
    flex: "1 1 18ch",
    minWidth: 0,
    display: "flex",
    alignItems: "center",
    gap: space.s2,
  },
  addressField: { flex: "1 1 auto", minWidth: 0 },
  screen: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    display: "grid",
    placeItems: "center",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
  },
  image: {
    display: "block",
    width: "100%",
    height: "100%",
    minHeight: 0,
    objectFit: "contain",
    userSelect: "none",
  },
  error: { overflowWrap: "anywhere", margin: 0 },
} satisfies Record<string, CSSProperties>;

function imageFile(source: string) {
  const bytes = Uint8Array.from(
    atob(source.slice(source.indexOf(",") + 1)),
    (ch) => ch.charCodeAt(0),
  );
  return new File([bytes], "viewport.jpg", { type: "image/jpeg" });
}

export function Snapshot({
  value,
  dismiss,
  added,
  context,
  locale,
}: PluginComponentProps & {
  value: { label: string; text: string; image?: string };
  dismiss: () => void;
  added: (value: string) => void;
}) {
  const t = useTranslator(catalogs, locale);
  return (
    <div style={{ maxHeight: "45%", overflow: "auto" }}>
      <bdi>{value.label}</bdi>
      {value.image && (
        <img
          src={value.image}
          alt={value.label}
          style={{ display: "block", maxHeight: "170px", maxWidth: "100%" }}
        />
      )}
      <pre
        style={{
          whiteSpace: "pre-wrap",
          overflowWrap: "anywhere",
          userSelect: "text",
        }}
      >
        {value.text}
      </pre>
      <div style={styles.toolbar}>
        {context.composer && (
          <Button
            size="sm"
            variant="primary"
            onClick={() => {
              const accept = value.image
                ? context.composer?.addImage?.(imageFile(value.image))
                : context.composer?.addReference(value);
              if (accept) {
                added(t("added"));
                dismiss();
              } else added(t("composerUnavailable"));
            }}
          >
            {t("attach")}
          </Button>
        )}
        <Button size="sm" variant="ghost" onClick={dismiss}>
          {t("cancel")}
        </Button>
      </div>
    </div>
  );
}

export function ShareButton({
  label,
  reference,
  toggle,
  t,
  supported,
}: {
  label?: string;
  reference: string | undefined;
  toggle: () => void;
  t: ReturnType<typeof useTranslator>;
  supported: boolean;
}) {
  if (!supported) return null;
  return (
    <ToggleButton
      size="sm"
      variant="ghost"
      pressed={!!reference}
      onPressedChange={toggle}
      aria-label={reference ? t("unshare") : (label ?? t("share"))}
    >
      {reference ? t("shared") : (label ?? t("share"))}
    </ToggleButton>
  );
}

// Keep escaped UTF-8 input below the local socket packet limit.
export function sendText(data: string, send: (chunk: string) => boolean) {
  for (let i = 0; i < data.length;) {
    let end = Math.min(i + 8192, data.length);
    if (end < data.length && /[\uD800-\uDBFF]/u.test(data[end - 1]!)) end--;
    if (!send(data.slice(i, end))) return;
    i = end;
  }
}
