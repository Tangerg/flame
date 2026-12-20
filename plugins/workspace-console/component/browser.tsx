import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import { useCallback, useEffect, useRef, useState } from "react";
import {
  catalogs,
  styles,
  ConsoleToggle,
  ShareButton,
  Snapshot,
  sendText,
  useLaunchFocus,
} from "./surface";
import {
  ArrowLeft,
  ArrowRight,
  Bug,
  Camera,
  ChevronDown,
  Crosshair,
  ExternalLink,
  RotateRight,
  SquareStop,
  TextSelect,
  X,
} from "@flame/icons/react";
import {
  Button,
  Icon,
  Input,
  SearchField,
  isImeKey,
  Tooltip,
  useContentVisible,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { type Frame, useConsoleChannel } from "./channel";
import { useWebKit } from "./webkit";

export function BrowserView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) return <p>{t("choose")}</p>;
  return (
    <BrowserPane
      key={JSON.stringify([
        context.sessionId,
        context.workspace.ref.path,
        context.binding?.installationId,
      ])}
      {...props}
    />
  );
}

function webAddress(value: string) {
  const url = URL.parse(value);
  return url &&
    ["http:", "https:"].includes(url.protocol) &&
    !url.username &&
    !url.password
    ? url
    : null;
}

function BrowserPane({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [frame, setFrame] = useState<Frame>();
  const [picking, pick] = useState(false);
  const snapshotTrigger = useRef<HTMLElement>(null);
  const [snapshot, setSnapshot] = useState<{
    label: string;
    text: string;
    image?: string;
  }>();
  const [feedback, setFeedback] = useState("");
  const keyboard = useRef<HTMLTextAreaElement>(null);
  const pending = useRef<string | null>(null);
  const lastClick = useRef<
    | { x: number; y: number; time: number; button: number; count: number }
    | undefined
  >(undefined);
  const drag = useRef<
    | {
        x: number;
        y: number;
        document: number;
        width: number;
        height: number;
        button: number;
      }
    | undefined
  >(undefined);

  const [query, setQuery] = useState("");
  const [noMatch, setNoMatch] = useState(false);
  function focusAddress() {
    address.current?.focus();
    address.current?.select();
  }
  const native = useWebKit(context, t("unavailable"), (state) => {
    if (state.focusAddress) focusAddress();
    if (state.found !== undefined) setNoMatch(!state.found);
    if (state.selection !== undefined) {
      const source = webAddress(state.url);
      setFeedback(state.selection ? "" : t("noContent"));
      setSnapshot(
        state.selection
          ? {
              label: t("selection"),
              text: [
                source && source.origin + source.pathname,
                state.title,
                state.selection,
              ]
                .filter(Boolean)
                .join("\n"),
            }
          : undefined,
      );
    }
    if (state.screenshot) {
      setFeedback("");
      setSnapshot({
        label: t("screenshot"),
        text: state.title,
        image: "data:image/jpeg;base64," + state.screenshot,
      });
    }
  });
  const { preview, run } = native;

  const labels = {
    unavailable: t("unavailable"),
    stalled: t("stalled"),
    share: t("browser"),
    composerUnavailable: t("composerUnavailable"),
  };
  const { state, send, open, close } = useConsoleChannel(
    context,
    "browser",
    (message) => {
      if (message.type === "frame") {
        setFrame(message);
      }
      if (message.type === "snapshot") {
        setFeedback(message.data ? "" : t("noContent"));
        setSnapshot(
          message.data
            ? {
                label: t(message.scope),
                text: [message.url, message.title, message.data]
                  .filter(Boolean)
                  .join("\n"),
              }
            : undefined,
        );
      }
    },
    labels,
  );
  const chromeReady = state?.phase === "ready";
  const ready = chromeReady || !!preview;
  useLaunchFocus(ready, () => address.current);
  const connecting = state?.phase === "connecting" || native.opening;
  const page = preview ? native.page : frame;
  const engine = preview ? "WebKit" : "Chrome";
  const [stoppedEngine, setStoppedEngine] = useState<typeof engine>();
  const navigate = useCallback(
    (url: string) => {
      if (preview) {
        run(preview.perform("navigate", url));
        return true;
      }
      return chromeReady && send({ type: "navigate", url });
    },
    [preview, run, chromeReady, send],
  );
  function history(action: "back" | "forward" | "reload") {
    if (preview) run(preview.perform(action));
    else send({ type: action });
  }
  function stop() {
    setStoppedEngine(engine);
    if (preview) native.close();
    else close();
    setDraft(null);
    setFrame(undefined);
    setSnapshot(undefined);
    setFeedback("");
    setQuery("");
    setNoMatch(false);
  }
  useEffect(
    () =>
      context.views?.subscribeTarget((value) => {
        const url = webAddress(value);
        if (!url) return;
        pending.current = url.href;
        setDraft(url.href);
        context.views?.replaceTarget?.(null);
        if (navigate(url.href)) {
          pending.current = null;
          setDraft(null);
        }
      }),
    [context.views, navigate],
  );
  useEffect(() => {
    if (ready && pending.current && navigate(pending.current)) {
      pending.current = null;
      setDraft(null);
    }
  }, [ready, navigate]);
  useEffect(() => {
    setNoMatch(false);
  }, [native.page?.url]);
  useEffect(() => {
    drag.current = undefined;
    lastClick.current = undefined;
    pick(false);
  }, [frame?.document, frame?.width, frame?.height]);
  const url = draft ?? (page?.url === "about:blank" ? "" : (page?.url ?? ""));

  useEffect(() => {
    const element = viewport.current;
    if (!chromeReady || !element || !visible) return;
    const resize = new ResizeObserver(() => {
      const size = viewportSize(element);
      if (size) send({ type: "resize", ...size });
    });
    resize.observe(element);
    send({ type: "watch", enabled: true });
    return () => {
      resize.disconnect();
      send({ type: "watch", enabled: false });
    };
  }, [chromeReady, visible, send]);

  const pointer = (
    event: { clientX: number; clientY: number },
    element: HTMLDivElement,
  ) => {
    if (!frame || !chromeReady) return null;
    const rect = element.getBoundingClientRect();
    const scale = Math.min(
      rect.width / frame.width,
      rect.height / frame.height,
    );
    if (scale <= 0) return null;
    const x =
      (event.clientX - rect.left - (rect.width - frame.width * scale) / 2) /
      scale;
    const y =
      (event.clientY - rect.top - (rect.height - frame.height * scale) / 2) /
      scale;
    return x >= 0 && y >= 0 && x < frame.width && y < frame.height
      ? { x, y, width: frame.width, height: frame.height }
      : null;
  };

  return (
    <section aria-label={t("browser")} style={styles.pane}>
      <div style={{ ...styles.toolbar, flexWrap: "nowrap", gap: space.s1 }}>
        {!ready ? (
          <div style={{ display: "grid", gap: "0.5rem" }}>
            {draft && <bdi style={{ overflowWrap: "anywhere" }}>{draft}</bdi>}
            {native.available && (
              <div style={styles.toolbar}>
                <Button
                  size="sm"
                  variant="primary"
                  autoFocus={visible && stoppedEngine === "WebKit"}
                  isPending={native.opening}
                  disabled={connecting}
                  onClick={() => {
                    setStoppedEngine(undefined);
                    setFrame(undefined);
                    if (viewport.current) void native.open(viewport.current);
                  }}
                >
                  {native.opening ? t("opening") : t("openWebKit")}
                </Button>
                <span>{t("nativeDetail")}</span>
              </div>
            )}
            <div style={styles.toolbar}>
              <Button
                size="sm"
                variant={native.available ? "ghost" : "primary"}
                autoFocus={visible && stoppedEngine === "Chrome"}
                isPending={state?.phase === "connecting"}
                disabled={connecting}
                onClick={() => {
                  const size =
                    viewport.current && viewportSize(viewport.current);
                  if (!size) return;
                  setStoppedEngine(undefined);
                  native.close();
                  setFrame(undefined);
                  setDraft(pending.current);
                  open(size);
                }}
              >
                {state?.phase === "connecting" ? t("opening") : t("openChrome")}
              </Button>
              <span>{t("chromeDetail")}</span>
            </div>
          </div>
        ) : (
          <>
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("back")}
              disabled={!page?.back}
              onClick={() => history("back")}
            >
              <Icon glyph={ArrowLeft} />
            </Tooltip.Button>
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("forward")}
              disabled={!page?.forward}
              onClick={() => history("forward")}
            >
              <Icon glyph={ArrowRight} />
            </Tooltip.Button>
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t(native.page?.loading ? "stopLoading" : "reload")}
              onClick={() =>
                preview && native.page?.loading
                  ? run(preview.perform("stop"))
                  : history("reload")
              }
            >
              <Icon glyph={native.page?.loading ? X : RotateRight} />
            </Tooltip.Button>
            <form
              style={styles.address}
              onSubmit={(event) => {
                event.preventDefault();
                const value = url.trim();
                if (!value) return;
                const prefix =
                  /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:\/|$)/i.test(
                    value,
                  )
                    ? "http://"
                    : "https://";
                if (navigate(value.includes("://") ? value : prefix + value))
                  setDraft(null);
              }}
            >
              <div style={styles.addressField}>
                <Input
                  ref={address}
                  fullWidth
                  aria-label={t("address")}
                  placeholder={t("address")}
                  inputMode="url"
                  autoCapitalize="none"
                  autoCorrect="off"
                  autoComplete="off"
                  spellCheck={false}
                  onKeyDown={(event) => {
                    if (isImeKey(event.nativeEvent)) return;
                    if (event.key === "Escape" && draft !== null) {
                      event.preventDefault();
                      event.stopPropagation();
                      setDraft(null);
                    }
                  }}
                  value={url}
                  onChange={(event) => setDraft(event.target.value)}
                />
              </div>
              <Button
                type="submit"
                size="sm"
                variant="ghost"
                style={{ flexShrink: 0, whiteSpace: "nowrap" }}
                disabled={!url.trim()}
              >
                {t("go")}
              </Button>
            </form>
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("close") + " " + engine}
              onClick={stop}
            >
              <Icon glyph={SquareStop} />
            </Tooltip.Button>
          </>
        )}
      </div>
      {native.error && (
        <p role="alert" style={styles.error}>
          {native.error}
        </p>
      )}
      {!preview && state?.error && (
        <p role="alert" style={styles.error}>
          {state.error}
        </p>
      )}
      {ready && (
        <div style={{ ...styles.toolbar, gap: space.s1 }}>
          <bdi style={{ ...styles.secondary, marginInlineEnd: space.s1 }}>
            {engine}
          </bdi>
          {preview && page?.url && (
            <form
              style={styles.address}
              onSubmit={(event) => {
                event.preventDefault();
                if (query) run(preview.perform("find", query));
              }}
            >
              <SearchField
                variant="secondary"
                style={styles.addressField}
                value={query}
                onValueChange={(value) => {
                  setQuery(value);
                  setNoMatch(false);
                }}
              >
                <SearchField.Group>
                  <SearchField.SearchIcon />
                  <SearchField.Input
                    aria-label={t("find")}
                    placeholder={t("find")}
                    autoCapitalize="none"
                    autoCorrect="off"
                    spellCheck={false}
                  />
                  <span role="status" style={styles.findStatus}>
                    {noMatch && query ? t("empty") : ""}
                  </span>
                </SearchField.Group>
              </SearchField>
              <Tooltip.Button
                type="submit"
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t("next")}
                shortcut="⏎"
                disabled={!query}
              >
                <Icon glyph={ChevronDown} />
              </Tooltip.Button>
            </form>
          )}
          {chromeReady && frame?.url && frame.url !== "about:blank" && (
            <>
              <ConsoleToggle
                glyph={Crosshair}
                label={t("inspect")}
                pressed={picking}
                onPressedChange={pick}
              />
              <Tooltip.Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t("diagnostics")}
                onClick={(event) => {
                  snapshotTrigger.current = event.currentTarget;
                  send({ type: "diagnostics", document: frame.document });
                }}
              >
                <Icon glyph={Bug} />
              </Tooltip.Button>
            </>
          )}
          {page?.url && page.url !== "about:blank" && (
            <>
              <Tooltip.Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t("previewSelection")}
                onClick={(event) => {
                  snapshotTrigger.current = event.currentTarget;
                  if (preview) run(preview.perform("selection"));
                  else if (frame)
                    send({ type: "selection", document: frame.document });
                }}
              >
                <Icon glyph={TextSelect} />
              </Tooltip.Button>
              {context.composer?.addImage && (
                <Tooltip.Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
                  aria-label={t("screenshot")}
                  onClick={(event) => {
                    snapshotTrigger.current = event.currentTarget;
                    if (preview) run(preview.perform("screenshot"));
                    else if (frame) {
                      setFeedback("");
                      setSnapshot({
                        label: t("screenshot"),
                        text: frame.title ?? "",
                        image: "data:image/jpeg;base64," + frame.data,
                      });
                    }
                  }}
                >
                  <Icon glyph={Camera} />
                </Tooltip.Button>
              )}
              {webAddress(page.url) && (
                <Tooltip.Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
                  nativeButton={false}
                  render={
                    <a
                      target="_blank"
                      href={page.url}
                      rel="noreferrer noopener"
                    />
                  }
                  aria-label={t("external")}
                >
                  <Icon glyph={ExternalLink} />
                </Tooltip.Button>
              )}
            </>
          )}
          {chromeReady && frame?.document && (
            <ShareButton
              label={t("body")}
              reference={state.reference}
              toggle={() =>
                send({
                  type: "share",
                  enabled: !state.reference,
                  document: frame.document,
                })
              }
              t={t}
              supported={!!context.composer}
            />
          )}
          {feedback && (
            <span role="status" style={styles.secondary}>
              {feedback}
            </span>
          )}
        </div>
      )}
      {snapshot && (
        <Snapshot
          value={snapshot}
          trigger={snapshotTrigger}
          returnFocus={() => address.current}
          dismiss={() => setSnapshot(undefined)}
          onFeedback={setFeedback}
          context={context}
          locale={locale}
        />
      )}
      <div
        ref={viewport}
        style={{
          ...styles.screen,
          display: visible ? "grid" : "none",
          position: "relative",
          cursor: picking ? "crosshair" : "auto",
          touchAction: "none",
          overscrollBehavior: "contain",
        }}
        role={chromeReady ? "application" : undefined}
        aria-label={ready ? t("preview") : undefined}
        onContextMenu={(event) => {
          if (chromeReady) event.preventDefault();
        }}
        onPointerDown={(event) => {
          const position = pointer(event, event.currentTarget);
          if (!position || ![0, 2].includes(event.button) || !frame) return;
          event.preventDefault();
          if (picking) {
            snapshotTrigger.current = null;
            send({ type: "inspect", ...position, document: frame.document });
            pick(false);
            return;
          }
          keyboard.current?.focus({ preventScroll: true });
          event.currentTarget.setPointerCapture(event.pointerId);
          const prev = lastClick.current;
          const count =
            prev &&
            prev.button === event.button &&
            event.timeStamp - prev.time < 450 &&
            Math.hypot(prev.x - position.x, prev.y - position.y) < 5
              ? Math.min(3, prev.count + 1)
              : 1;
          lastClick.current = {
            ...position,
            time: event.timeStamp,
            button: event.button,
            count,
          };
          drag.current = {
            ...position,
            document: frame.document,
            button: event.button,
          };
          send({
            type: "down",
            ...drag.current,
            modifiers: modifiers(event),
            buttons: event.button === 2 ? 2 : 1,
            count,
          });
        }}
        onPointerMove={(event) => {
          if (!frame || picking) return;
          const position = pointer(event, event.currentTarget);
          if (!position) return;
          if (drag.current) drag.current = { ...drag.current, ...position };
          send({
            type: "move",
            ...position,
            document: frame.document,
            modifiers: modifiers(event),
            buttons: drag.current ? (drag.current.button === 2 ? 2 : 1) : 0,
            count: 0,
          });
        }}
        onLostPointerCapture={(event) => {
          if (!drag.current) return;
          send({
            type: "up",
            ...drag.current,
            modifiers: modifiers(event),
            buttons: 0,
            count: lastClick.current?.count ?? 1,
          });
          drag.current = undefined;
        }}
        onWheel={(event) => {
          const position = pointer(event, event.currentTarget);
          if (!position || !frame) return;
          const scale =
            event.deltaMode === 1
              ? 16
              : event.deltaMode === 2
                ? (frame?.height ?? 1)
                : 1;
          send({
            type: "scroll",
            document: frame.document,
            ...position,
            dx: event.deltaX * scale,
            dy: event.deltaY * scale,
            modifiers: modifiers(event),
          });
        }}
        onKeyDown={(event) => {
          if (
            !chromeReady ||
            !frame ||
            event.nativeEvent.isComposing ||
            event.key === "Process" ||
            event.key === "Dead"
          )
            return;
          if (
            (event.shiftKey && event.key === "Escape") ||
            ((event.metaKey || event.ctrlKey) &&
              event.key.toLowerCase() === "l")
          ) {
            event.preventDefault();
            focusAddress();
            return;
          }
          if (
            event.metaKey ||
            event.ctrlKey ||
            ["Meta", "Control", "Alt", "Shift"].includes(event.key)
          )
            return;
          event.preventDefault();
          send({
            type: "key",
            document: frame.document,
            key: event.key,
            data: event.code,
            modifiers: modifiers(event),
          });
        }}
        onPaste={(event) => {
          if (!chromeReady || !frame) return;
          event.preventDefault();
          sendText(event.clipboardData.getData("text/plain"), (data) =>
            send({ type: "text", document: frame.document, data }),
          );
        }}
      >
        {chromeReady && (
          <textarea
            key={frame?.document}
            ref={keyboard}
            aria-label={t("previewKeys")}
            style={{
              position: "absolute",
              opacity: 0,
              width: 1,
              height: 1,
              padding: 0,
              border: 0,
              pointerEvents: "none",
            }}
            autoCapitalize="none"
            autoComplete="off"
            spellCheck={false}
            onCompositionEnd={(event) => {
              if (frame && event.data)
                send({
                  type: "text",
                  data: event.data,
                  document: frame.document,
                });
              event.currentTarget.value = "";
            }}
          />
        )}
        {chromeReady && frame?.url && frame.url !== "about:blank" ? (
          <img
            src={"data:image/jpeg;base64," + frame.data}
            alt={frame.title || t("preview")}
            draggable={false}
            style={styles.image}
          />
        ) : chromeReady ? (
          <p>{t("enterAddress")}</p>
        ) : null}
      </div>
    </section>
  );
}

function viewportSize(element: HTMLElement) {
  const { clientWidth: width, clientHeight: height } = element;
  return width > 0 && height > 0
    ? { width, height, scale: window.devicePixelRatio }
    : null;
}

function modifiers(event: {
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}) {
  return (
    Number(event.altKey) |
    (Number(event.ctrlKey) << 1) |
    (Number(event.metaKey) << 2) |
    (Number(event.shiftKey) << 3)
  );
}
