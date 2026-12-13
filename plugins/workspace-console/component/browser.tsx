import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import { useEffect, useRef, useState } from "react";
import { catalogs, styles, ShareButton, Snapshot, sendText } from "./surface";
import { Button, Input, ToggleButton, useContentVisible } from "@flame/ui";
import { type Frame, useConsoleChannel } from "./channel";
export function BrowserView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) return <p>{t("choose")}</p>;
  return <BrowserPane key={context.workspace.ref.path} {...props} />;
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
  const [snapshot, setSnapshot] = useState<{
    label: string;
    text: string;
    image?: string;
  }>();
  const [feedback, setFeedback] = useState("");
  const keyboard = useRef<HTMLTextAreaElement>(null);
  const pending = useRef<string | null>(null);
  const lastClick = useRef<
    { x: number; y: number; time: number; count: number } | undefined
  >(undefined);
  const drag = useRef<{ x: number; y: number; document: number } | undefined>(
    undefined,
  );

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
  const ready = state?.phase === "ready";
  useEffect(
    () =>
      context.views?.subscribeTarget((value) => {
        const url = webAddress(value);
        if (!url) return;
        pending.current = url.href;
        setDraft(url.href);
        context.views?.replaceTarget?.(null);
        if (ready && send({ type: "navigate", url: url.href })) {
          pending.current = null;
          setDraft(null);
        }
      }),
    [context.views, ready, send],
  );
  useEffect(() => {
    if (
      ready &&
      pending.current &&
      send({ type: "navigate", url: pending.current })
    ) {
      pending.current = null;
      setDraft(null);
    }
  }, [ready, send]);
  useEffect(() => {
    drag.current = undefined;
    pick(false);
  }, [frame?.document]);
  const url = draft ?? (frame?.url === "about:blank" ? "" : (frame?.url ?? ""));

  useEffect(() => {
    const element = viewport.current;
    if (!ready || !element || !visible) return;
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
  }, [ready, visible, send]);

  const pointer = (
    event: { clientX: number; clientY: number },
    element: HTMLDivElement,
  ) => {
    if (!frame || !ready) return null;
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
      ? { x, y }
      : null;
  };

  return (
    <section aria-label={t("browser")} style={styles.pane}>
      <div style={styles.toolbar}>
        {!ready ? (
          <Button
            size="sm"
            variant="ghost"
            disabled={state?.phase === "connecting"}
            onClick={() => {
              const size = viewport.current && viewportSize(viewport.current);
              if (!size) return;
              setFrame(undefined);
              setDraft(pending.current);
              open(size);
            }}
          >
            {state?.phase === "connecting" ? t("opening") : t("openChrome")}
          </Button>
        ) : (
          <>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("back")}
              disabled={!frame?.back}
              onClick={() => send({ type: "back" })}
            >
              ←
            </Button>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("forward")}
              disabled={!frame?.forward}
              onClick={() => send({ type: "forward" })}
            >
              →
            </Button>
            <Button
              size="sm"
              variant="ghost"
              isIconOnly
              aria-label={t("reload")}
              onClick={() => send({ type: "reload" })}
            >
              ↻
            </Button>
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
                if (
                  send({
                    type: "navigate",
                    url: value.includes("://") ? value : prefix + value,
                  })
                )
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
                  autoComplete="off"
                  value={url}
                  onChange={(event) => setDraft(event.target.value)}
                />
              </div>
              <Button
                type="submit"
                size="sm"
                variant="ghost"
                disabled={!url.trim()}
              >
                {t("go")}
              </Button>
            </form>
            {frame?.document && (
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
            <Button size="sm" variant="ghost" onClick={close}>
              {t("close")}
            </Button>
          </>
        )}
      </div>
      {state?.error && (
        <p role="alert" style={styles.error}>
          {state.error}
        </p>
      )}
      {ready && frame?.url && frame.url !== "about:blank" && (
        <div style={styles.toolbar}>
          <ToggleButton
            size="sm"
            variant="ghost"
            pressed={picking}
            onPressedChange={pick}
          >
            {t("inspect")}
          </ToggleButton>
          {(["selection", "diagnostics"] as const).map((type) => (
            <Button
              key={type}
              size="sm"
              variant="ghost"
              onClick={() => send({ type, document: frame.document })}
            >
              {t(type)}
            </Button>
          ))}
          {context.composer?.addImage && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => {
                setFeedback("");
                setSnapshot({
                  label: t("screenshot"),
                  text: frame.title ?? "",
                  image: "data:image/jpeg;base64," + frame.data,
                });
              }}
            >
              {t("screenshot")}
            </Button>
          )}
          {webAddress(frame.url) && (
            <a target="_blank" href={frame.url} rel="noreferrer noopener">
              {t("external")}
            </a>
          )}
          {feedback && <span role="status">{feedback}</span>}
        </div>
      )}
      {snapshot && (
        <Snapshot
          value={snapshot}
          dismiss={() => setSnapshot(undefined)}
          added={setFeedback}
          context={context}
          locale={locale}
        />
      )}
      <div
        ref={viewport}
        style={{
          ...styles.screen,
          position: "relative",
          cursor: picking ? "crosshair" : "auto",
          touchAction: "none",
          overscrollBehavior: "contain",
        }}
        role={ready ? "application" : undefined}
        aria-label={ready ? t("preview") : undefined}
        onPointerDown={(event) => {
          const position = pointer(event, event.currentTarget);
          if (!position || event.button !== 0 || !frame) return;
          event.preventDefault();
          if (picking) {
            send({ type: "inspect", ...position, document: frame.document });
            pick(false);
            return;
          }
          keyboard.current?.focus({ preventScroll: true });
          event.currentTarget.setPointerCapture(event.pointerId);
          const prev = lastClick.current;
          const count =
            prev &&
            event.timeStamp - prev.time < 450 &&
            Math.hypot(prev.x - position.x, prev.y - position.y) < 5
              ? Math.min(3, prev.count + 1)
              : 1;
          lastClick.current = { ...position, time: event.timeStamp, count };
          drag.current = { ...position, document: frame.document };
          send({
            type: "down",
            ...drag.current,
            modifiers: modifiers(event),
            buttons: 1,
            count,
          });
        }}
        onPointerMove={(event) => {
          if (!frame || picking) return;
          const position = pointer(event, event.currentTarget);
          if (!position) return;
          if (drag.current)
            drag.current = { ...position, document: frame.document };
          send({
            type: "move",
            ...position,
            document: frame.document,
            modifiers: modifiers(event),
            buttons: drag.current ? 1 : 0,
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
            !ready ||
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
            address.current?.focus();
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
          if (!ready || !frame) return;
          event.preventDefault();
          sendText(event.clipboardData.getData("text/plain"), (data) =>
            send({ type: "text", document: frame.document, data }),
          );
        }}
      >
        {ready && (
          <textarea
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
        {frame?.url && frame.url !== "about:blank" ? (
          <img
            src={"data:image/jpeg;base64," + frame.data}
            alt={frame.title || t("preview")}
            draggable={false}
            style={styles.image}
          />
        ) : ready ? (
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
