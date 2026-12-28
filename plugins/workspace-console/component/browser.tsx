import { type PluginComponentProps, useTranslator } from "@flame/component-sdk";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import {
  type PageCapture,
  type ScreenCapture,
  Screenshot,
  Snapshot,
} from "./snapshot";
import {
  styles,
  ConsoleToggle,
  ShareButton,
  sendText,
  useLaunchFocus,
} from "./surface";
import { catalogs } from "./catalogs";
import {
  ArrowLeft,
  ArrowRight,
  Bug,
  Camera,
  ChevronDown,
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
  Dropdown,
  SplitButton,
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
  const [entry, setEntry] = useState<AddressEntry>();
  const [stopping, setStopping] = useState(false);
  const stopButton = useRef<HTMLButtonElement>(null);
  const [frame, setFrame] = useState<Frame>();
  const [picking, pick] = useState(false);
  const triggers = {
    selection: useRef<HTMLButtonElement>(null),
    inspect: useRef<HTMLButtonElement>(null),
    diagnostics: useRef<HTMLButtonElement>(null),
    screenshot: useRef<HTMLButtonElement>(null),
  };
  const [snapshot, setSnapshot] = useState<PageCapture | ScreenCapture>();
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
              kind: "selection",
              label: t("selection"),
              url: source ? source.origin + source.pathname : undefined,
              title: state.title,
              text: state.selection,
            }
          : undefined,
      );
    }
    if (state.screenshot) {
      setFeedback("");
      setSnapshot({
        kind: "screenshot",
        title: state.title,
        image: state.screenshot,
      });
    }
  });
  const { preview, run } = native;

  const {
    state,
    send,
    open,
    close,
    dismissError: dismissChromeError,
  } = useConsoleChannel(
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
                kind: message.scope,
                label: t(
                  message.scope === "inspect"
                    ? "element.picked"
                    : message.scope,
                ),
                url: message.url,
                title: message.title,
                text: message.data,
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
  const engine = preview ? "WebKit" : "Chrome";
  const [stoppedEngine, setStoppedEngine] = useState<typeof engine>();
  const primary = native.available ? (stoppedEngine ?? "WebKit") : "Chrome";
  const secondary = primary === "Chrome" ? "WebKit" : "Chrome";
  const otherBrowser = t(secondary === "Chrome" ? "openChrome" : "openWebKit");
  function dismissError() {
    if (native.error) native.clearError();
    else dismissChromeError();
  }
  function history(action: "back" | "forward" | "reload") {
    setEntry(undefined);
    if (preview) run(() => preview.perform(action));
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
        setEntry({ value: url.href, kind: "queued" });
        context.views?.replaceTarget?.(null);
      }),
    [context.views],
  );
  useEffect(() => {
    setNoMatch(false);
    setFeedback("");
  }, [native.page?.url, frame?.document]);
  useEffect(() => {
    drag.current = undefined;
    lastClick.current = undefined;
    pick(false);
  }, [frame?.document, frame?.width, frame?.height]);
  const url =
    entry?.value ??
    (ready && page?.url !== "about:blank" ? (page?.url ?? "") : "");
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
    setFeedback("");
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
    if (!visible || !ready || entry?.kind !== "queued") return;
    if (!preview && !send({ type: "navigate", url: entry.value })) return;
    const request: AddressEntry = { ...entry, kind: "submitted" };
    setEntry(request);
    if (preview)
      run(
        () => preview.perform("navigate", entry.value),
        () =>
          setEntry((current) =>
            current === request ? { ...entry, kind: "editing" } : current,
          ),
      );
  }, [entry, preview, ready, run, send, visible]);

  const unreachable = chromeReady && frame?.unreachable;
  const hasPage = !!page?.url && page.url !== "about:blank" && !unreachable;
  const external = hasPage && webAddress(page.url) ? page.url : undefined;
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

  const problem = native.error || (!preview && !unreachable && state?.error);
  const addressError = entry?.kind === "invalid" && t("invalidAddress");
  const addressField = (
    <Input
      ref={address}
      fullWidth
      aria-label={t("address")}
      style={!ready ? { paddingInlineStart: space.s9 } : undefined}
      placeholder={t("enterAddress")}
      inputMode="url"
      autoCapitalize="none"
      autoCorrect="off"
      autoComplete="off"
      spellCheck={false}
      readOnly={connecting}
      onKeyDown={(event) => {
        if (connecting || isImeKey(event.nativeEvent)) return;
        if (event.key === "Escape" && entry && entry.kind !== "submitted") {
          event.preventDefault();
          event.stopPropagation();
          dismissError();
          setEntry(undefined);
        }
      }}
      value={url}
      onChange={(event) => {
        if (problem) dismissError();
        setEntry({ value: event.target.value, kind: "editing" });
      }}
    />
  );
  const launch = (
    <div style={styles.launchRow}>
      <div style={{ flex: "1 1 15rem", minWidth: 0 }}>
        <FormField error={addressError}>
          <div style={styles.launchField}>
            {addressField}
            <Icon glyph={Globe} size="sm" style={styles.browserMark} />
          </div>
        </FormField>
      </div>
      <SplitButton
        type="submit"
        variant="primary"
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
                  {t(secondary === "Chrome" ? "chromeDetail" : "nativeDetail")}
                </span>
              </span>
            </Dropdown.Item>
          )
        }
      >
        {t(primary === "Chrome" ? "openChrome" : "openWebKit")}
      </SplitButton>
    </div>
  );

  const navigation = (
    <div style={styles.address}>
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
  );
  const addressBar = (
    <Form
      style={ready ? { gap: space.s2 } : styles.browserLaunch}
      onSubmit={(event) => {
        event.preventDefault();
        submit(ready ? engine : primary);
      }}
    >
      {ready ? (
        <FormField error={addressError}>{navigation}</FormField>
      ) : (
        launch
      )}
      {problem && (
        <Notice
          status="danger"
          action={{
            label: t("common.close"),
            onClick: dismissError,
            finalFocus: address,
          }}
        >
          {problem}
        </Notice>
      )}
    </Form>
  );

  return (
    <section aria-label={t("browser")} style={styles.pane}>
      {ready && addressBar}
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
      {ready && (
        <div style={styles.browserTools}>
          <bdi style={{ ...styles.secondary, marginInlineEnd: space.s1 }}>
            {engine}
          </bdi>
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
                run(() => preview.perform("stop"));
              } else history("reload");
            }}
          >
            <Icon glyph={native.page?.loading ? X : RotateRight} />
          </Tooltip.Button>
          {hasPage && (
            <>
              {preview && (
                <Tooltip.Button
                  size="sm"
                  variant="ghost"
                  isIconOnly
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
                    ref={triggers.inspect}
                    glyph={Crosshair}
                    label={t("inspect")}
                    pressed={picking}
                    onPressedChange={pick}
                  />
                  <Tooltip.Button
                    size="sm"
                    variant="ghost"
                    isIconOnly
                    ref={triggers.diagnostics}
                    aria-label={t("diagnostics")}
                    onClick={() => {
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
                ref={triggers.selection}
                aria-label={t("previewSelection")}
                onClick={() => {
                  if (preview) run(() => preview.perform("selection"));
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
                  ref={triggers.screenshot}
                  aria-label={t("screenshot")}
                  onClick={() => {
                    if (preview) run(() => preview.perform("screenshot"));
                    else if (frame) {
                      setFeedback("");
                      setSnapshot({
                        kind: "screenshot",
                        title: frame.title,
                        image: frame.data,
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
                  <a
                    target="_blank"
                    href={external}
                    rel="noreferrer noopener"
                  />
                }
                disabled={!external}
                aria-label={t("external")}
              >
                <Icon glyph={ExternalLink} />
              </Tooltip.Button>
              {chromeReady && context.composer && (
                <ShareButton
                  key={frame?.document}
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
            </>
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
              if (query) run(() => preview.perform("find", query));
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
        value={snapshot?.kind === "screenshot" ? undefined : snapshot}
        trigger={snapshot ? triggers[snapshot.kind] : address}
        returnFocus={() => address.current}
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
      <Screenshot
        value={snapshot?.kind === "screenshot" ? snapshot : undefined}
        trigger={triggers.screenshot}
        returnFocus={() => address.current}
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
      <div
        ref={viewport}
        style={{
          ...styles.screen,
          display: visible ? "grid" : "none",
          overflow: ready ? "hidden" : "auto",
          position: "relative",
          cursor: picking ? "crosshair" : "auto",
          touchAction: ready ? "none" : undefined,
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
            event.target !== keyboard.current ||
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
          if (event.target !== keyboard.current || !chromeReady || !frame)
            return;
          event.preventDefault();
          sendText(event.clipboardData.getData("text/plain"), (data) =>
            send({ type: "text", document: frame.document, data }),
          );
        }}
      >
        {!ready && addressBar}
        {chromeReady && hasPage && (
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
        {unreachable && (
          <Notice
            status="danger"
            action={{
              label: t("common.retry"),
              isPending: loading,
              disabled: !url.trim(),
              onClick: () => submit(engine),
              finalFocus: address,
            }}
          >
            {t("pageFailed")}
          </Notice>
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
