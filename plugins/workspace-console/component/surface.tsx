import {
  type CSSProperties,
  type RefObject,
  useEffectEvent,
  useLayoutEffect,
  useRef,
} from "react";
import {
  Button,
  ToggleButton,
  Icon,
  Tooltip,
  type IconGlyph,
  handoffFocus,
  isImeKey,
} from "@flame/ui";
import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  color,
  fontSize,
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
  otherBrowser: "Open in another browser",
  dismissError: "Dismiss error",
  pageDelayed: "The page is taking longer than expected.",
  nativeDetail: "Find text on the page",
  chromeDetail: "Inspect elements and share text",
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
  screen: "Visible output",
  command: "Last command",
  status: "Exit",
  raw: "Share live output",
  detach: "Detach",
  reconnect: "Reconnect",
  detached: "Reconnect within one minute to keep this process.",
  cancel: "Cancel",
  empty: "No matches",
  decreaseText: "Decrease text size",
  increaseText: "Increase text size",
  previewSelection: "Preview selection",
  previewOutput: "Preview visible output",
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
  enterAddress: "Website or local address",
  invalidAddress: "Enter an HTTP or HTTPS address.",
  pageFailed: "Couldn’t open the page",
  pageChanged: "The page changed. Try again.",
  browserActionFailed: "Couldn’t complete this action. Try again.",
  chromeUnavailable: "Couldn’t start Chrome. Check that it’s installed.",
  retry: "Try again",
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
  otherBrowser: "用其他浏览器打开",
  dismissError: "关闭错误提示",
  pageDelayed: "网页响应较慢",
  nativeDetail: "在页面内查找文字",
  chromeDetail: "选取元素或共享网页正文",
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
  screen: "可见输出",
  command: "上一条命令",
  status: "退出码",
  raw: "共享实时输出",
  detach: "暂时断开",
  reconnect: "重新连接",
  detached: "一分钟内可重新连接到原进程。",
  cancel: "取消",
  empty: "无匹配项",
  decreaseText: "减小字号",
  increaseText: "增大字号",
  previewSelection: "预览选区",
  previewOutput: "预览可见输出",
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
  enterAddress: "输入网址或本地地址",
  invalidAddress: "请输入 HTTP 或 HTTPS 地址。",
  pageFailed: "无法打开网页",
  pageChanged: "网页已更新，请重试。",
  browserActionFailed: "操作未完成，请重试。",
  chromeUnavailable: "无法启动 Chrome，请检查是否已安装。",
  retry: "重试",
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
  otherBrowser: "用其他瀏覽器開啟",
  dismissError: "關閉錯誤提示",
  pageDelayed: "網頁回應較慢",
  nativeDetail: "在頁面內尋找文字",
  chromeDetail: "選取元素或分享網頁內文",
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
  screen: "可見輸出",
  command: "上一個指令",
  status: "結束碼",
  raw: "分享即時輸出",
  detach: "暫時中斷",
  reconnect: "重新連線",
  detached: "一分鐘內可重新連線至原程序。",
  cancel: "取消",
  empty: "無相符項目",
  decreaseText: "縮小字級",
  increaseText: "放大字級",
  previewSelection: "預覽選取範圍",
  previewOutput: "預覽可見輸出",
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
  enterAddress: "輸入網址或本機位址",
  invalidAddress: "請輸入 HTTP 或 HTTPS 位址。",
  pageFailed: "無法開啟網頁",
  pageChanged: "網頁已更新，請再試一次。",
  browserActionFailed: "操作未完成，請再試一次。",
  chromeUnavailable: "無法啟動 Chrome，請檢查是否已安裝。",
  retry: "重試",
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
    flex: 1,
    minWidth: 0,
    display: "flex",
    alignItems: "center",
    gap: space.s1,
  },
  addressField: { flex: 1, minWidth: 0 },
  browserLaunch: {
    width: "min(100%, 27rem)",
    display: "flex",
    position: "relative",
    alignItems: "center",
    gap: space.s2,
    marginBlockEnd: space.s16,
  },
  launchError: {
    position: "absolute",
    top: "100%",
    paddingBlockStart: space.s2,
  },
  browserMark: {
    position: "absolute",
    insetInlineStart: space.s3,
    pointerEvents: "none",
    color: color.muted,
  },
  launchField: {
    flex: 1,
    minWidth: 0,
    display: "flex",
    position: "relative",
    alignItems: "center",
  },
  browserTools: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "center",
    gap: space.s1,
    minHeight: space.s8,
  },
  browserChoice: {
    display: "grid",
    gap: space.s0_5,
    paddingBlock: space.s1,
  },
  browserError: {
    color: color.dangerSoftForeground,
    fontSize: fontSize.uiSm,
    margin: 0,
    overflowWrap: "anywhere",
  },
  secondary: { color: color.foregroundFaint, fontSize: fontSize.uiSm },
  findStatus: {
    whiteSpace: "nowrap",
    paddingInlineEnd: space.s2,
    color: color.foregroundFaint,
    fontSize: fontSize.uiSm,
  },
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

// The browser removes its launch control. The terminal keeps it for disconnecting.
// Finish the handoff only if the user hasn't moved to another control.
export function useLaunchFocus(
  ready: boolean,
  input: () => HTMLElement | null | undefined,
  launch?: RefObject<HTMLElement | null>,
) {
  const focusInput = useEffectEvent(() => {
    const target = input();
    if (!target) return;
    const doc = target.ownerDocument;
    if (doc.activeElement === doc.body) handoffFocus(doc.body, target);
    else if (launch?.current) handoffFocus(launch.current, target);
  });
  useLayoutEffect(() => {
    if (ready) focusInput();
  }, [ready]);
}

function imageFile(source: string) {
  const bytes = Uint8Array.from(
    atob(source.slice(source.indexOf(",") + 1)),
    (ch) => ch.charCodeAt(0),
  );
  return new File([bytes], "viewport.jpg", { type: "image/jpeg" });
}

export function Snapshot({
  value,
  trigger,
  dismiss,
  returnFocus,
  onFeedback,
  context,
  locale,
}: PluginComponentProps & {
  value: { label: string; text: string; image?: string };
  trigger: RefObject<HTMLElement | null>;
  dismiss: () => void;
  returnFocus: () => HTMLElement | null | undefined;
  onFeedback: (value: string) => void;
}) {
  const t = useTranslator(catalogs, locale);
  const content = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    if (content.current) content.current.scrollTop = 0;
    if (trigger.current) handoffFocus(trigger.current, content.current);
  }, [trigger, value]);

  function close(source: HTMLElement) {
    handoffFocus(source, returnFocus());
    dismiss();
  }
  return (
    <div
      style={{
        maxHeight: "45%",
        minHeight: 0,
        display: "flex",
        flexDirection: "column",
        gap: space.s2,
      }}
      onKeyDown={(event) => {
        if (event.key !== "Escape" || isImeKey(event.nativeEvent)) return;
        event.preventDefault();
        event.stopPropagation();
        close(event.currentTarget);
      }}
    >
      <bdi
        style={{
          ...styles.directoryName,
          flexShrink: 0,
          fontWeight: weight.medium,
        }}
        title={value.label}
      >
        {value.label}
      </bdi>
      <div
        ref={content}
        role="region"
        aria-label={value.label}
        tabIndex={0}
        style={{ minHeight: 0, overflow: "auto" }}
      >
        {value.image && (
          <img
            src={value.image}
            alt={value.label}
            style={{
              display: "block",
              maxHeight: "170px",
              maxWidth: "100%",
              marginInline: "auto",
            }}
          />
        )}
        {value.text && (
          <pre
            style={{
              margin: 0,
              fontSize: fontSize.uiSm,
              whiteSpace: "pre-wrap",
              overflowWrap: "anywhere",
              userSelect: "text",
            }}
          >
            {value.text}
          </pre>
        )}
      </div>
      <div
        style={{
          ...styles.toolbar,
          flexShrink: 0,
          justifyContent: "flex-end",
          gap: space.s1,
        }}
      >
        {context.composer && (
          <Button
            size="sm"
            variant="primary"
            onClick={(event) => {
              const accept = value.image
                ? context.composer?.addImage?.(imageFile(value.image))
                : context.composer?.addReference(value);
              onFeedback(accept ? "" : t("composerUnavailable"));
              if (accept) close(event.currentTarget);
            }}
          >
            {t("attach")}
          </Button>
        )}
        <Button
          size="sm"
          variant="ghost"
          onClick={(event) => close(event.currentTarget)}
        >
          {t("cancel")}
        </Button>
      </div>
    </div>
  );
}

export function ConsoleToggle({
  glyph,
  label,
  pressed,
  onPressedChange,
  disabled,
}: {
  glyph: IconGlyph;
  label: string;
  pressed: boolean;
  onPressedChange(pressed: boolean): void;
  disabled?: boolean;
}) {
  return (
    <Tooltip>
      <ToggleButton
        isIconOnly
        aria-label={label}
        size="sm"
        variant="ghost"
        pressed={pressed}
        disabled={disabled}
        onPressedChange={onPressedChange}
      >
        <Icon glyph={glyph} />
      </ToggleButton>
      <Tooltip.Content>{label}</Tooltip.Content>
    </Tooltip>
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
