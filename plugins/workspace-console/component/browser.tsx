import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import { useEffect, useId, useRef, useState } from "react";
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
  Globe,
  RotateRight,
  SquareStop,
  TextSelect,
  X,
} from "@flame/icons/react";
import {
  Button,
  Dropdown,
  EmptyState,
  Icon,
  Input,
  SearchField,
  SplitButton,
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
        context.workspace.hostPath,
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
    !url.hostname.includes("%") &&
    !url.username &&
    !url.password
    ? url
    : null;
}

function typedAddress(value: string) {
  if (/^[a-z][a-z0-9+.-]*:\/\//i.test(value)) return webAddress(value);
  const local = /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:[/?#]|$)/i.test(
    value,
  );
  return webAddress((local ? "http://" : "https://") + value);
}

type AddressEntry = {
  value: string;
  kind: "editing" | "invalid" | "queued" | "submitted";
};

function BrowserPane({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const errorId = useId();
  const [entry, setEntry] = useState<AddressEntry>();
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
  // The previous document may keep painting during navigation. A commit can
  // retire the submitted address, but must never overwrite a newer edit.
  function settleAddress(success: boolean) {
    setEntry((current) => {
      if (current?.kind !== "submitted") return current;
      return success ? undefined : { ...current, kind: "editing" };
    });
  }
  const native = useWebKit(context, t, (state) => {
    if (state.error !== undefined) settleAddress(!state.error);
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

  const { state, send, open, close, clearError } = useConsoleChannel(
    context,
    "browser",
    (message) => {
      if (message.type === "frame") {
        if (
          message.document !== frame?.document &&
          message.url &&
          message.url !== "about:blank"
        )
          settleAddress(true);
        setFrame(message);
      }
      if (
        message.type === "error" &&
        (message.code === "navigation_failed" ||
          message.code === "navigation_timeout" ||
          message.code === "input_denied")
      )
        settleAddress(false);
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
    t,
  );
  const chromeReady = state?.phase === "ready";
  const ready = chromeReady || !!preview;
  useLaunchFocus(ready, () => address.current);
  const connecting = state?.phase === "connecting" || native.opening;
  const page = preview ? native.page : frame;
  const engine = preview ? "WebKit" : "Chrome";
  const [stoppedEngine, setStoppedEngine] = useState<typeof engine>();
  const primary = native.available ? (stoppedEngine ?? "WebKit") : "Chrome";
  const secondary = primary === "Chrome" ? "WebKit" : "Chrome";
  const otherBrowser = t(secondary === "Chrome" ? "openChrome" : "openWebKit");
  function dismissError() {
    if (preview) native.clearError();
    else clearError();
  }
  function history(action: "back" | "forward" | "reload") {
    setEntry(undefined);
    if (preview) run(preview.perform(action));
    else send({ type: action });
  }
  function stop() {
    setStoppedEngine(engine);
    if (preview) native.close();
    else close();
    setEntry(undefined);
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
        setEntry({ value: url.href, kind: "queued" });
        context.views?.replaceTarget?.(null);
      }),
    [context.views],
  );
  useEffect(() => {
    setNoMatch(false);
  }, [native.page?.url]);
  useEffect(() => {
    drag.current = undefined;
    lastClick.current = undefined;
    pick(false);
  }, [frame?.document, frame?.width, frame?.height]);
  const url =
    entry?.value ?? (page?.url === "about:blank" ? "" : (page?.url ?? ""));
  const loading =
    ready && entry?.kind === "submitted" && !native.error && !state?.error;
  function submit(browser: "WebKit" | "Chrome") {
    if (connecting || loading) return;
    const value = url.trim();
    const destination = typedAddress(value);
    if (value && !destination) {
      setEntry({ value, kind: "invalid" });
      address.current?.focus();
      return;
    }
    if (destination) setEntry({ value: destination.href, kind: "queued" });
    if (ready || !viewport.current) return;
    setFrame(undefined);
    if (browser === "WebKit") {
      close();
      void native.open(viewport.current);
    } else {
      const size = viewportSize(viewport.current);
      if (!size) return;
      native.close();
      open(size);
    }
  }

  useEffect(() => {
    const element = viewport.current;
    if (!chromeReady || !element || !visible) return;
    let previous = viewportSize(element);
    if (previous) send({ type: "resize", ...previous });
    const resize = new ResizeObserver(() => {
      const size = viewportSize(element);
      if (
        !size ||
        (size.width === previous?.width && size.height === previous.height)
      )
        return;
      previous = size;
      send({ type: "resize", ...size });
    });
    resize.observe(element);
    send({ type: "watch", enabled: true });
    return () => {
      resize.disconnect();
      send({ type: "watch", enabled: false });
    };
  }, [chromeReady, visible, send]);

  useEffect(() => {
    if (!visible || !ready || entry?.kind !== "queued") return;
    if (preview) run(preview.perform("navigate", entry.value));
    else if (!send({ type: "navigate", url: entry.value })) return;
    setEntry({ ...entry, kind: "submitted" });
  }, [entry, preview, ready, run, send, visible]);

  const unreachable = chromeReady && frame?.unreachable;
  const hasPage = !!page?.url && page.url !== "about:blank" && !unreachable;
  const pointer = (
    event: { clientX: number; clientY: number },
    element: HTMLDivElement,
  ) => {
    if (!frame || !chromeReady || !hasPage) return null;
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

  const addressField = (
    <Input
      ref={address}
      fullWidth
      aria-label={t("address")}
      aria-invalid={entry?.kind === "invalid" || undefined}
      aria-describedby={entry?.kind === "invalid" ? errorId : undefined}
      style={!ready ? { paddingInlineStart: space.s9 } : undefined}
      placeholder={t("enterAddress")}
      inputMode="url"
      autoCapitalize="none"
      autoCorrect="off"
      autoComplete="off"
      spellCheck={false}
      readOnly={connecting}
      onKeyDown={(event) => {
        if (isImeKey(event.nativeEvent)) return;
        if (event.key === "Escape" && entry && entry.kind !== "submitted") {
          event.preventDefault();
          event.stopPropagation();
          dismissError();
          setEntry(undefined);
        }
      }}
      value={url}
      onChange={(event) =>
        setEntry({ value: event.target.value, kind: "editing" })
      }
    />
  );
  const problem =
    entry?.kind === "invalid"
      ? t("invalidAddress")
      : native.error || (!preview && !unreachable && state?.error);
  const error = problem && (
    <p role="alert" id={errorId} style={styles.browserError}>
      {problem}
    </p>
  );
  return (
    <section aria-label={t("browser")} style={styles.pane}>
      {ready && (
        <div style={{ ...styles.toolbar, flexWrap: "nowrap", gap: space.s1 }}>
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
            onClick={() => {
              if (preview && native.page?.loading) {
                settleAddress(false);
                run(preview.perform("stop"));
              } else history("reload");
            }}
          >
            <Icon glyph={native.page?.loading ? X : RotateRight} />
          </Tooltip.Button>
          <form
            style={styles.address}
            onSubmit={(event) => {
              event.preventDefault();
              submit(engine);
            }}
          >
            <div style={styles.addressField}>{addressField}</div>
            <Button
              type="submit"
              size="sm"
              variant="ghost"
              isPending={loading}
              disabled={!url.trim()}
              style={{ flexShrink: 0, whiteSpace: "nowrap" }}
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
        </div>
      )}
      {ready && (
        <div style={styles.browserTools}>
          <bdi style={{ ...styles.secondary, marginInlineEnd: space.s1 }}>
            {engine}
          </bdi>
          {error ? (
            <>
              {error}
              {entry?.kind !== "invalid" && (
                <Tooltip.Button
                  size="sm"
                  isIconOnly
                  variant="ghost"
                  aria-label={t("dismissError")}
                  onClick={() => {
                    dismissError();
                    address.current?.focus();
                  }}
                >
                  <Icon glyph={X} />
                </Tooltip.Button>
              )}
            </>
          ) : (
            hasPage && (
              <>
                {preview && page?.url && (
                  <form
                    style={styles.address}
                    onSubmit={(event) => {
                      event.preventDefault();
                      if (query) run(preview.perform("find", query));
                    }}
                  >
                    <SearchField
                      aria-label={t("find")}
                      variant="secondary"
                      value={query}
                      onValueChange={(value) => {
                        setQuery(value);
                        setNoMatch(false);
                      }}
                      style={styles.addressField}
                    >
                      <span role="status" style={styles.findStatus}>
                        {noMatch && query ? t("empty") : ""}
                      </span>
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
                {chromeReady && frame && (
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
                {page?.url && (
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
              </>
            )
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
          if (chromeReady && hasPage) event.preventDefault();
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
          if (!frame || picking || !hasPage) return;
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
            event.target !== keyboard.current ||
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
          if (event.target !== keyboard.current || !chromeReady || !frame)
            return;
          event.preventDefault();
          sendText(event.clipboardData.getData("text/plain"), (data) =>
            send({ type: "text", document: frame.document, data }),
          );
        }}
      >
        {!ready && (
          <form
            style={styles.browserLaunch}
            onSubmit={(event) => {
              event.preventDefault();
              submit(primary);
            }}
          >
            <div style={styles.launchField}>
              {addressField}
              <Icon glyph={Globe} size="sm" style={styles.browserMark} />
            </div>
            <SplitButton
              type="submit"
              variant="primary"
              autoFocus={visible && !!stoppedEngine}
              isPending={connecting}
              disabled={connecting}
              menuLabel={t("otherBrowser")}
              menu={
                native.available && (
                  <Dropdown.Item
                    textValue={otherBrowser}
                    onAfterClose={() => submit(secondary)}
                  >
                    <span style={styles.browserChoice}>
                      {otherBrowser}
                      <span style={styles.secondary}>
                        {t(
                          secondary === "Chrome"
                            ? "chromeDetail"
                            : "nativeDetail",
                        )}
                      </span>
                    </span>
                  </Dropdown.Item>
                )
              }
            >
              {t(primary === "Chrome" ? "openChrome" : "openWebKit")}
            </SplitButton>
            {error && <div style={styles.launchError}>{error}</div>}
          </form>
        )}
        {chromeReady && hasPage && (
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
        {unreachable && (
          <div role="alert">
            <EmptyState
              icon={Globe}
              title={t("pageFailed")}
              action={
                <Button
                  size="sm"
                  variant="tertiary"
                  isPending={loading}
                  disabled={!url.trim()}
                  onClick={() => submit(engine)}
                >
                  {t("retry")}
                </Button>
              }
            />
          </div>
        )}
        {chromeReady && hasPage && frame && (
          <img
            src={"data:image/jpeg;base64," + frame.data}
            alt={frame.title || t("preview")}
            draggable={false}
            style={styles.image}
          />
        )}
      </div>
    </section>
  );
}

function viewportSize(element: HTMLElement) {
  const { clientWidth: width, clientHeight: height } = element;
  return width > 0 && height > 0 ? { width, height } : null;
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
