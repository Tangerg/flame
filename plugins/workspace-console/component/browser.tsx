import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  type Capture,
  styles,
  ConsoleToggle,
  ShareButton,
  Snapshot,
  sendText,
  useLaunchFocus,
} from "./surface";
import { catalogs } from "./catalogs";
import {
  ArrowLeft,
  ArrowRight,
  Bug,
  Camera,
  Globe,
  Search,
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
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  FindBar,
  Form,
  FormField,
  Notice,
  handoffFocus,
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
  if (!context.sessionId || !context.workspace)
    return <EmptyState icon={Globe} title={t("choose")} />;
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
    !url.username &&
    !url.password
    ? url
    : null;
}

function pageAddress(value: string) {
  if (value.includes("://")) return webAddress(value);
  const local = /^(?:localhost|127\.0\.0\.1|\[::1\])(?::\d+)?(?:[/?#]|$)/i.test(
    value,
  );
  return webAddress((local ? "http://" : "https://") + value);
}

function BrowserPane({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const [draft, setDraft] = useState<string | null>(null);
  const [invalid, setInvalid] = useState(false);
  const [stopping, setStopping] = useState(false);
  const stopButton = useRef<HTMLButtonElement>(null);
  const [frame, setFrame] = useState<Frame>();
  const [picking, pick] = useState(false);
  const snapshotTrigger = useRef<HTMLElement>(null);
  const [snapshot, setSnapshot] = useState<Capture>();
  const [feedback, setFeedback] = useState("");
  const keyboard = useRef<HTMLTextAreaElement>(null);
  const attachKeyboard = useCallback((field: HTMLTextAreaElement | null) => {
    if (!field) return;
    keyboard.current = field;
    return () => {
      keyboard.current = null;
      const page = field.ownerDocument;
      if (page.activeElement !== field) return;
      queueMicrotask(() => {
        if (page.activeElement === page.body)
          handoffFocus(page.body, keyboard.current);
      });
    };
  }, []);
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

  const [searching, setSearching] = useState(false);
  const findInput = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [noMatch, setNoMatch] = useState(false);
  useLayoutEffect(() => {
    if (!searching) return;
    findInput.current?.focus();
    findInput.current?.select();
  }, [searching]);
  function focusAddress() {
    address.current?.focus();
    address.current?.select();
  }
  const native = useWebKit(context, t, (state) => {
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

  const { state, send, open, close, dismissError } = useConsoleChannel(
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
    t,
  );
  const chromeReady = state?.phase === "ready";
  const ready = chromeReady || !!preview;
  useLaunchFocus(ready, () => (visible ? address.current : null));
  const connecting = state?.phase === "connecting" || native.opening;
  const page = preview ? native.page : frame;
  const hasPage = !!page?.url && page.url !== "about:blank";
  const external = page?.url && webAddress(page.url) ? page.url : undefined;
  const engine = preview ? "WebKit" : "Chrome";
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
  useEffect(() => {
    if (!ready) {
      setStopping(false);
      setSearching(false);
    }
  }, [ready]);
  function stop() {
    setStopping(false);
    setInvalid(false);
    pending.current = null;
    if (preview) native.close();
    else close();
    setDraft(null);
    setFrame(undefined);
    setSnapshot(undefined);
    setFeedback("");
    setQuery("");
    setNoMatch(false);
  }
  // Start watching the initial page before a navigation can replace its renderer.
  useLayoutEffect(() => {
    const element = viewport.current;
    if (!chromeReady || !element || !visible) return;
    let size = viewportSize(element);
    if (size) send({ type: "resize", ...size });
    const resize = new ResizeObserver(() => {
      const next = viewportSize(element);
      if (
        next &&
        (next.width !== size?.width || next.height !== size?.height)
      ) {
        size = next;
        send({ type: "resize", ...next });
      }
    });
    resize.observe(element);
    send({ type: "watch", enabled: true });
    return () => {
      resize.disconnect();
      send({ type: "watch", enabled: false });
    };
  }, [chromeReady, visible, send]);

  useEffect(
    () =>
      context.views?.subscribeTarget((value) => {
        const url = webAddress(value);
        if (!url) return;
        setInvalid(false);
        pending.current = url.href;
        setDraft(url.href);
        context.views?.replaceTarget?.(null);
        if (visible && navigate(url.href)) {
          pending.current = null;
          setDraft(null);
        }
      }),
    [context.views, navigate, visible],
  );
  useEffect(() => {
    if (visible && ready && pending.current && navigate(pending.current)) {
      pending.current = null;
      setDraft(null);
    }
  }, [visible, ready, navigate]);
  useEffect(() => {
    setNoMatch(false);
    setFeedback("");
  }, [native.page?.url, frame?.document]);
  useEffect(() => {
    drag.current = undefined;
    lastClick.current = undefined;
    pick(false);
  }, [frame?.document, frame?.width, frame?.height]);
  const url = draft ?? (ready && hasPage ? page.url : "");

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

  const field = (
    <FormField
      label={ready ? undefined : t("address")}
      error={invalid ? t("invalidAddress") : undefined}
    >
      <Input
        ref={address}
        fullWidth
        aria-label={ready ? t("address") : undefined}
        placeholder={ready ? t("address") : "localhost:3000"}
        inputMode="url"
        autoCapitalize="none"
        autoCorrect="off"
        autoComplete="off"
        spellCheck={false}
        readOnly={connecting}
        onKeyDown={(event) => {
          if (connecting || isImeKey(event.nativeEvent)) return;
          if (event.key === "Escape" && draft !== null) {
            event.preventDefault();
            event.stopPropagation();
            setDraft(null);
            setInvalid(false);
          }
        }}
        value={url}
        onChange={(event) => {
          setInvalid(false);
          setDraft(event.target.value);
        }}
      />
    </FormField>
  );

  function submit(preferred: "WebKit" | "Chrome") {
    if (connecting) return;
    const value = url.trim();
    const target = value ? pageAddress(value) : null;
    if (value && !target) {
      setInvalid(true);
      return;
    }
    if (ready) {
      if (target && navigate(target.href)) setDraft(null);
      return;
    }
    const element = viewport.current;
    if (!element) return;
    const size = viewportSize(element);
    if (!size) return;
    pending.current = target?.href ?? null;
    setFeedback("");
    setFrame(undefined);
    if (preferred === "WebKit") void native.open(element);
    else {
      native.close();
      open(size);
    }
  }

  const launch = (
    <Form
      style={{ width: "min(100%, 24rem)", marginBlock: "auto", gap: space.s3 }}
      onSubmit={(event) => {
        event.preventDefault();
        const submitter = (event.nativeEvent as SubmitEvent).submitter;
        submit(
          native.available && submitter?.getAttribute("value") !== "Chrome"
            ? "WebKit"
            : "Chrome",
        );
      }}
    >
      {field}
      {native.available && (
        <div style={{ ...styles.toolbar, flexWrap: "nowrap" }}>
          <Button
            type="submit"
            value="WebKit"
            variant="primary"
            isPending={native.opening}
            disabled={connecting}
          >
            {native.opening ? t("opening") : t("openWebKit")}
          </Button>
          <span style={styles.secondary}>{t("nativeDetail")}</span>
        </div>
      )}
      <div style={{ ...styles.toolbar, flexWrap: "nowrap" }}>
        <Button
          type="submit"
          value="Chrome"
          variant={native.available ? "tertiary" : "primary"}
          isPending={state?.phase === "connecting"}
          disabled={connecting}
        >
          {state?.phase === "connecting" ? t("opening") : t("openChrome")}
        </Button>
        {native.available && (
          <span style={styles.secondary}>{t("chromeDetail")}</span>
        )}
      </div>
    </Form>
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
            onClick={() =>
              preview && native.page?.loading
                ? run(preview.perform("stop"))
                : history("reload")
            }
          >
            <Icon glyph={native.page?.loading ? X : RotateRight} />
          </Tooltip.Button>
          <Form
            style={styles.address}
            onSubmit={(event) => {
              event.preventDefault();
              submit(engine);
            }}
          >
            <div style={styles.addressField}>{field}</div>
            <Tooltip.Button
              type="submit"
              isIconOnly
              size="sm"
              variant="ghost"
              aria-label={t("go")}
              disabled={!url.trim()}
            >
              <Icon glyph={ArrowRight} />
            </Tooltip.Button>
          </Form>
          <Tooltip.Button
            ref={stopButton}
            size="sm"
            variant="ghost"
            isIconOnly
            aria-label={t("close") + " " + engine}
            onClick={() => setStopping(true)}
          >
            <Icon glyph={SquareStop} />
          </Tooltip.Button>
        </div>
      )}
      <DialogPresence>
        {stopping && ready && (
          <ConfirmDialog
            open
            destructive
            title={t("close") + " " + engine}
            description={t("stopBrowser")}
            confirmLabel={t("close")}
            cancelLabel={t("common.cancel")}
            onCancel={() => setStopping(false)}
            onConfirm={stop}
            finalFocus={() => stopButton.current ?? address.current}
          />
        )}
      </DialogPresence>
      {native.error && <Notice status="danger">{native.error}</Notice>}
      {!preview && state?.error && (
        <Notice
          status="danger"
          action={
            ready
              ? { label: t("common.close"), onClick: dismissError }
              : undefined
          }
        >
          {state.error}
        </Notice>
      )}
      {ready && (
        <div style={{ ...styles.toolbar, gap: space.s1 }}>
          <bdi style={{ ...styles.secondary, marginInlineEnd: "auto" }}>
            {engine}
          </bdi>
          {preview && (
            <Tooltip.Button
              size="sm"
              variant="ghost"
              isIconOnly
              disabled={!hasPage}
              aria-expanded={searching}
              aria-label={t("find")}
              onClick={() => setSearching(!searching)}
            >
              <Icon glyph={Search} />
            </Tooltip.Button>
          )}
          {chromeReady && (
            <>
              <ConsoleToggle
                glyph={Crosshair}
                label={t("inspect")}
                disabled={!hasPage}
                pressed={picking}
                onPressedChange={pick}
              />
              <Tooltip.Button
                size="sm"
                variant="ghost"
                isIconOnly
                aria-label={t("diagnostics")}
                disabled={!hasPage}
                onClick={(event) => {
                  snapshotTrigger.current = event.currentTarget;
                  if (frame)
                    send({ type: "diagnostics", document: frame.document });
                }}
              >
                <Icon glyph={Bug} />
              </Tooltip.Button>
            </>
          )}
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            disabled={!hasPage}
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
              disabled={!hasPage}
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
          <Tooltip.Button
            size="sm"
            variant="ghost"
            isIconOnly
            nativeButton={false}
            render={
              <a target="_blank" href={external} rel="noreferrer noopener" />
            }
            disabled={!external}
            aria-label={t("external")}
          >
            <Icon glyph={ExternalLink} />
          </Tooltip.Button>
          {chromeReady && context.composer && (
            <ShareButton
              key={frame?.document}
              disabled={!hasPage}
              label={t("body")}
              description={t("bodyDetail")}
              shared={!!state.reference}
              onShare={(enabled) =>
                frame &&
                send({
                  type: "share",
                  enabled,
                  document: frame.document,
                })
              }
              t={t}
            />
          )}
        </div>
      )}
      {preview && searching && (
        <div style={{ display: "flex", justifyContent: "flex-end" }}>
          <FindBar
            inputRef={findInput}
            labels={{ find: t("find"), next: t("next"), close: t("closeFind") }}
            query={query}
            onQueryChange={(value) => {
              setQuery(value);
              setNoMatch(false);
            }}
            status={noMatch ? t("common.noMatches") : ""}
            onMove={() => {
              if (query) run(preview.perform("find", query));
            }}
            onClose={() => {
              setSearching(false);
              focusAddress();
            }}
          />
        </div>
      )}
      {feedback && (
        <Notice
          action={{ label: t("common.close"), onClick: () => setFeedback("") }}
        >
          {feedback}
        </Notice>
      )}
      <Snapshot
        value={snapshot}
        trigger={snapshotTrigger}
        returnFocus={() => address.current}
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
      <div
        ref={viewport}
        style={{
          ...(ready ? styles.screen : styles.start),
          display: visible ? (ready ? "grid" : "flex") : "none",
          position: "relative",
          cursor: picking ? "crosshair" : "auto",
          touchAction: ready ? "none" : undefined,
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
            isImeKey(event.nativeEvent) ||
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
        {!ready && launch}
        {chromeReady && (
          <textarea
            key={frame?.document}
            ref={attachKeyboard}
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
        {chromeReady && hasPage && frame ? (
          <img
            src={"data:image/jpeg;base64," + frame.data}
            alt={frame.title || t("preview")}
            draggable={false}
            style={styles.image}
          />
        ) : chromeReady ? (
          <EmptyState icon={Globe} title={t("enterAddress")} />
        ) : null}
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
