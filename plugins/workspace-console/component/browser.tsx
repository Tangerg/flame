import {
  type PluginComponentProps,
  type Translate,
  useTranslator,
} from "@flame/component-sdk";
import {
  useEffect,
  useEffectEvent,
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
import { styles } from "./surface";
import { catalogs } from "./catalogs";
import { Globe } from "@flame/icons/react";
import {
  ConfirmDialog,
  DialogPresence,
  EmptyState,
  FindBar,
  Notice,
  takeFreeFocus,
  useContentVisible,
  useFindBar,
  useFocusReturn,
} from "@flame/ui";
import {
  type AddressEntry,
  BrowserAddress,
  type Engine,
  typedAddress,
  useAddressEntry,
  webAddress,
} from "./address";
import { type Frame, type Problem, useConsoleChannel } from "./channel";
import { PageTools } from "./page-tools";
import { RemotePage, useRemoteInput } from "./remote-page";
import { useWebKit } from "./webkit";

function explain({ code }: Problem, isReady: boolean, t: Translate) {
  if (!isReady) return t("chromeUnavailable");
  switch (code) {
    case "navigation_failed":
      return t("pageFailed");
    case "navigation_timeout":
      return t("pageDelayed");
    case "stale_document":
      return t("pageChanged");
    default:
      return t("browserActionFailed");
  }
}

export function BrowserView(props: PluginComponentProps) {
  const { context, locale } = props;
  const t = useTranslator(catalogs, locale);
  if (!context.sessionId || !context.workspace) {
    return <EmptyState icon={Globe} title={t("choose")} />;
  }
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

function BrowserPane({ context, locale }: PluginComponentProps) {
  const t = useTranslator(catalogs, locale);
  const visible = useContentVisible();
  const viewport = useRef<HTMLDivElement>(null);
  const address = useRef<HTMLInputElement>(null);
  const {
    entry,
    setEntry,
    settle: settleAddress,
  } = useAddressEntry(context.views);
  const [stopping, setStopping] = useState(false);
  const stopButton = useRef<HTMLButtonElement>(null);
  const [frame, setFrame] = useState<Frame>();
  const selectionButton = useRef<HTMLButtonElement>(null);
  const inspectButton = useRef<HTMLButtonElement>(null);
  const diagnosticsButton = useRef<HTMLButtonElement>(null);
  const screenshotButton = useRef<HTMLButtonElement>(null);
  const triggers = {
    selection: selectionButton,
    inspect: inspectButton,
    diagnostics: diagnosticsButton,
    screenshot: screenshotButton,
  };
  const { openedFrom, finalFocus } = useFocusReturn();
  const [snapshot, setSnapshot] = useState<PageCapture | ScreenCapture>();
  const [feedback, setFeedback] = useState("");
  const finder = useFindBar({ returnFocus: focusAddress });
  const { dismiss: dismissFind } = finder;
  const [query, setQuery] = useState("");
  const [noMatch, setNoMatch] = useState(false);
  function focusAddress() {
    address.current?.focus();
    address.current?.select();
  }
  function show(capture: PageCapture | ScreenCapture | undefined) {
    const trigger = capture ? triggers[capture.kind].current : null;
    if (trigger) openedFrom(trigger);
    setFeedback(capture ? "" : t("noContent"));
    setSnapshot(capture);
  }
  const focusAfterCapture = () => finalFocus() || (address.current ?? false);
  const native = useWebKit(context, t, (state) => {
    if (state.error !== undefined) settleAddress(!state.error);
    if (state.focusAddress) focusAddress();
    if (state.found !== undefined) setNoMatch(!state.found);
    if (state.selection !== undefined) {
      const source = webAddress(state.url);
      show(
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
      show({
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
    {
      explain: (problem, isReady) => explain(problem, isReady, t),
      refer: (name) => ({
        label: t("browser"),
        text: `The user shared the live Dock browser document text, including offscreen content until the page navigates or reloads. Load workspace_console_read_browser_page with search_tools if needed, then call it with reference ${name}.`,
      }),
      receive(event) {
        if (event.type === "frame") {
          if (
            event.document !== frame?.document &&
            event.url &&
            event.url !== "about:blank"
          ) {
            settleAddress(true);
          }
          setFrame(event);
        } else if (event.type === "error") {
          if (
            event.code === "navigation_failed" ||
            event.code === "navigation_timeout" ||
            event.code === "input_denied"
          ) {
            settleAddress(false);
          }
        } else if (event.type === "snapshot") {
          const { scope, url, title, data } = event;
          const label = t(scope === "inspect" ? "element.picked" : scope);
          show(
            data ? { kind: scope, label, url, title, text: data } : undefined,
          );
        }
      },
    },
    t,
  );
  const chromeReady = state?.phase === "ready";
  const ready = chromeReady || !!preview;
  const begin = useEffectEvent(() => {
    if (visible) takeFreeFocus(address.current);
  });
  useLayoutEffect(() => {
    if (ready) begin();
  }, [ready]);
  const { views } = context;
  useEffect(() => {
    const field = visible && !ready && address.current;
    if (field) return views?.focusWhenOpened(field);
  }, [visible, ready, views]);
  const connecting = state?.phase === "connecting" || native.opening;
  const page = preview ? native.page : frame;
  const engine = preview ? "WebKit" : "Chrome";
  const [stoppedEngine, setStoppedEngine] = useState<Engine>();
  function dismissError() {
    if (native.error) {
      native.clearError();
    } else {
      dismissChromeError();
    }
  }
  function history(action: "back" | "forward" | "reload") {
    setEntry(undefined);
    if (preview) {
      run(() => preview.perform(action));
    } else {
      send({ type: action });
    }
  }
  useEffect(() => {
    if (!ready) {
      setStopping(false);
      dismissFind();
    }
  }, [ready, dismissFind]);
  function stop() {
    setStopping(false);
    setStoppedEngine(engine);
    if (preview) {
      native.close();
    } else {
      close();
    }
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

  useEffect(() => {
    setNoMatch(false);
    setFeedback("");
  }, [native.page?.url, frame?.document]);
  const url =
    entry?.value ??
    (ready && page?.url !== "about:blank" ? (page?.url ?? "") : "");
  const loading =
    ready && entry?.kind === "submitted" && !native.error && !state?.error;
  function submit(browser: Engine) {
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
    if (preview) {
      run(
        () => preview.perform("navigate", entry.value),
        () =>
          setEntry((current) =>
            current === request ? { ...entry, kind: "editing" } : current,
          ),
      );
    }
  }, [entry, preview, ready, run, send, visible]);

  const unreachable = chromeReady && frame?.unreachable;
  const hasPage = !!page?.url && page.url !== "about:blank" && !unreachable;
  const remotePage = chromeReady && hasPage ? frame : undefined;
  const remoteInput = useRemoteInput({
    page: remotePage,
    send,
    onLeave: focusAddress,
  });

  const tools = hasPage && (
    <PageTools
      triggers={triggers}
      external={webAddress(page.url) ? page.url : undefined}
      find={
        preview && {
          isOpen: finder.open,
          onToggle: () => (finder.open ? finder.dismiss() : finder.show()),
        }
      }
      inspect={
        remotePage && {
          isPicking: remoteInput.isPicking,
          onPick: remoteInput.pick,
          onDiagnose: () =>
            send({ type: "diagnostics", document: remotePage.document }),
        }
      }
      share={
        remotePage && context.composer
          ? {
              document: remotePage.document,
              isShared: !!state?.reference,
              onShare: (enabled) =>
                send({
                  type: "share",
                  enabled,
                  document: remotePage.document,
                }),
            }
          : undefined
      }
      onSelection={() => {
        if (preview) {
          run(() => preview.perform("selection"));
        } else if (frame) {
          send({ type: "selection", document: frame.document });
        }
      }}
      onScreenshot={
        context.composer?.addImage &&
        (() => {
          if (preview) {
            run(() => preview.perform("screenshot"));
          } else if (frame) {
            show({
              kind: "screenshot",
              title: frame.title,
              image: frame.data,
            });
          }
        })
      }
      t={t}
    />
  );
  const addressBar = (
    <BrowserAddress
      ref={address}
      value={url}
      entry={entry}
      onEntry={setEntry}
      engines={
        native.available
          ? stoppedEngine === "Chrome"
            ? ["Chrome", "WebKit"]
            : ["WebKit", "Chrome"]
          : ["Chrome"]
      }
      controls={
        ready
          ? {
              title: engine,
              back: {
                label: t("back"),
                onClick: page?.back ? () => history("back") : undefined,
              },
              forward: {
                label: t("forward"),
                onClick: page?.forward ? () => history("forward") : undefined,
              },
              reload: { label: t("reload"), onClick: () => history("reload") },
              stop:
                preview && native.page?.loading
                  ? {
                      label: t("stopLoading"),
                      onClick: () => {
                        settleAddress(false);
                        run(() => preview.perform("stop"));
                      },
                    }
                  : undefined,
              close: {
                label: t("close") + " " + engine,
                ref: stopButton,
                onClick: () => setStopping(true),
              },
              tools,
            }
          : undefined
      }
      isPending={ready ? loading : connecting}
      problem={
        native.error || (preview || unreachable ? undefined : state?.error)
      }
      onDismiss={dismissError}
      onSubmit={submit}
      t={t}
    />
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
      {preview && finder.open && (
        <div style={{ display: "flex", justifyContent: "flex-end" }}>
          <FindBar
            {...finder.bar}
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
          />
        </div>
      )}
      {feedback && (
        <Notice
          dismiss={{ label: t("common.close"), onClick: () => setFeedback("") }}
        >
          {feedback}
        </Notice>
      )}
      <Snapshot
        value={snapshot?.kind === "screenshot" ? undefined : snapshot}
        finalFocus={focusAfterCapture}
        dismiss={() => setSnapshot(undefined)}
        context={context}
        locale={locale}
      />
      <Screenshot
        value={snapshot?.kind === "screenshot" ? snapshot : undefined}
        finalFocus={focusAfterCapture}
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
          cursor: remoteInput.isPicking ? "crosshair" : "auto",
          touchAction: ready ? "none" : undefined,
          overscrollBehavior: "contain",
        }}
        role={chromeReady ? "application" : undefined}
        aria-label={ready ? t("preview") : undefined}
        {...remoteInput.handlers}
      >
        {!ready && addressBar}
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
        {remotePage && (
          <RemotePage
            page={remotePage}
            keyboard={remoteInput.attachKeyboard}
            send={send}
            t={t}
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
