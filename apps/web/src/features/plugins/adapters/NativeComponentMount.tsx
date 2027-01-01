import {
  createContext,
  useContext,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ComponentType,
  type ReactNode,
} from "react";
import { bindComponent, mount, type Mounted } from "@frame/runtime/react";
import type { Service } from "@frame/sdk";
import type { ObjectRef, Use } from "@frame/runtime/browser";
import { releaseComponent, trackComponentWork } from "./componentLifetime";
import { componentTiming } from "./componentTiming";
import { RpcCancellationError, type ComponentAccess } from "@flame/runtime-client";
import type { HostComponent, HostContext } from "./componentContext";
import type {
  ComponentContext,
  ComponentDefinition,
  PluginComponentProps,
  SessionComponentContext,
  ToolResultComponentContext,
  PluginComponent,
  SaveFileRequest,
} from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { Placed, useContentVisible, usePlacement, type Placement, isConcealed } from "@flame/ui";

const styles = stylex.create({ container: { display: "contents" } });
const ComponentUse = createContext<Use | undefined>(undefined);

/** The admitted Frame use and the component contract it authorizes for this mount. */
export type ComponentAcquisition = ComponentAccess & {
  readonly use: Use;
  readonly reference: ObjectRef;
  readonly contract: Service<SourceComponent>;
  flush(): Promise<void>;
};

type Instantiation = {
  instantiate(definition: ComponentDefinition, resources: AbortSignal): PluginComponent;
};
type HostInput = ComponentProps<HostComponent> & Instantiation;
/** A plugin component supplied with host-scoped instantiation for its nested definitions. */
export type SourceComponent = ComponentType<
  PluginComponentProps<unknown, unknown, ComponentContext> & Instantiation
>;

type Props = HostInput & {
  acquire(context: HostContext, signal: AbortSignal, parent?: Use): Promise<ComponentAcquisition>;
  wrap(children: ReactNode): ReactNode;
  report(error: unknown): void;
};
type ComponentInput = ComponentProps<SourceComponent>;
interface ContextProjection {
  source?: HostContext;
  value?: ComponentContext;
}

function ownedInput(
  input: HostInput,
  acquisition: ComponentAcquisition,
  projection: ContextProjection,
): ComponentInput {
  if (projection.source === input.context) return { ...input, context: projection.value! };
  const lifetime = acquisition.use.lifetime;
  const signal = AbortSignal.any([input.context.signal, lifetime.signal]);
  const track: ComponentContext["track"] = (operation) =>
    trackComponentWork(lifetime, signal, operation);
  const host = input.context;
  const { component, runtimeIdentity, binding, views } = host;
  const lifetimeContext = { component, signal, track };
  const presentation = { ...lifetimeContext, runtimeIdentity, binding, views };
  const saveFile = (request: SaveFileRequest) => track(() => host.saveFile(request));
  let context: ComponentContext;
  switch (acquisition.scope) {
    case "file": {
      const { file } = host;
      if (
        !file ||
        file.source.workspaceId !== acquisition.file.workspaceId ||
        file.source.path !== acquisition.file.path ||
        file.source.version !== acquisition.file.version
      ) {
        throw new Error("File renderer lost its captured source");
      }
      context = Object.freeze({ ...lifetimeContext, file, runtime: acquisition.runtime });
      break;
    }
    case "toolResult": {
      if (!host.toolResult) throw new Error("Missing captured tool result");
      context = Object.freeze({
        ...presentation,
        runtime: acquisition.runtime,
        toolResult: host.toolResult,
        interaction: host.interaction,
      } satisfies ToolResultComponentContext);
      break;
    }
    case "session": {
      if (!host.sessionId || !host.historyId) throw new Error("Missing captured session");
      context = Object.freeze({
        ...presentation,
        runtime: acquisition.runtime,
        sessionId: host.sessionId,
        historyId: host.historyId,
        sessionTarget: host.sessionTarget,
        message: host.message,
        interaction: host.interaction,
        captureFocusReturn: host.captureFocusReturn,
        registerCommand: host.registerCommand,
        registerComposerSlashCommand: host.registerComposerSlashCommand,
        compose: host.compose,
        saveFile,
      } satisfies SessionComponentContext);
      break;
    }
    case "workspace": {
      if (!host.workspace) throw new Error("Missing captured workspace");
      const { runtime } = acquisition;
      const { workspaceFiles, openSession } = host;
      const sessions = runtime.sessions;
      const openTaskSession =
        sessions && openSession
          ? (workspaceId: string, sessionId: string) =>
              track(async (reading) => {
                const page = await sessions.list(
                  { workspaceId, idPrefix: sessionId, limit: 1 },
                  reading,
                );
                reading.throwIfAborted();
                if (page.items[0]?.session.id !== sessionId) return "missing" as const;
                return openSession(sessionId);
              })
          : undefined;
      context = Object.freeze({
        ...presentation,
        runtime,
        workspace: host.workspace,
        sessionId: host.sessionId,
        ...(sessions && { project: host.project, openTaskSession }),
        ...(runtime.changes && { composer: host.composer }),
        ...(workspaceFiles &&
          (runtime.changes || runtime.files) && {
            workspaceFiles: Object.freeze({
              open: workspaceFiles.open,
              ...(runtime.files && {
                useDirectory: workspaceFiles.useDirectory,
                useSearch: workspaceFiles.useSearch,
                useNavigation: workspaceFiles.useNavigation,
                setExpandedDirs: workspaceFiles.setExpandedDirs,
                reveal: workspaceFiles.reveal,
                openBrowserPreview: workspaceFiles.openBrowserPreview,
              }),
              ...(runtime.changes && {
                useChanges: workspaceFiles.useChanges,
                refreshChanges: workspaceFiles.refreshChanges,
                openTerminal: workspaceFiles.openTerminal,
              }),
            }),
          }),
      });
      break;
    }
    case "client":
    case "installation":
      context = Object.freeze({ ...host, runtime: acquisition.runtime, signal, track, saveFile });
      break;
  }
  projection.source = input.context;
  projection.value = context;
  return { ...input, context };
}

function readingHost(root: HTMLElement): HTMLElement | null {
  if (!root.isConnected || isConcealed(root)) return null;
  return root.parentElement?.closest<HTMLElement>("[tabindex]") ?? null;
}

// The component draws in a React root of its own. A layout effect there reaches
// the host in the same frame, so neither a gap nor both of them ever show.
function Drawn({ onDrawn, children }: { onDrawn(): void; children: ReactNode }) {
  useLayoutEffect(onDrawn, [onDrawn]);
  return children;
}

/** Keeps the host placeholder until the authorized component commits its own React tree. */
export function NativeComponentMount({
  acquire,
  wrap,
  report,
  waiting,
  fallback,
  ...input
}: Props) {
  const parent = useContext(ComponentUse);
  const visible = useContentVisible();
  const container = useRef<HTMLDivElement>(null);
  const focused = useRef<Element | null>(null);
  const current = useRef<
    | {
        acquisition: ComponentAcquisition;
        mount: Mounted<ComponentInput>;
        projection: ContextProjection;
      }
    | undefined
  >(undefined);
  const latest = useRef(input);
  const placement = usePlacement();
  const latestPlacement = useRef<Placement>(placement);
  const [failure, setFailure] = useState<{ error: unknown }>();
  const [stage, setStage] = useState<"opening" | "drawn" | "closed">("opening");
  useLayoutEffect(() => {
    latest.current = input;
    latestPlacement.current = placement;
    if (!visible) focused.current = null;
  });
  useLayoutEffect(() => {
    if (!visible) return;
    const root = container.current!;
    const signal = input.context.signal;
    // Context retirement removes the reader without a React render error.
    const retire = () => {
      if (root.contains(root.ownerDocument.activeElement)) {
        readingHost(root)?.focus({ preventScroll: true });
      }
    };
    signal.addEventListener("abort", retire, { once: true });
    return () => signal.removeEventListener("abort", retire);
  }, [input.context.signal, visible]);
  useLayoutEffect(() => {
    const root = container.current!;
    // An earlier inner-root update must not leave a stale recovery target.
    const observer = new MutationObserver(() => {
      if (focused.current && !focused.current.isConnected) focused.current = null;
    });
    observer.observe(root, { childList: true, subtree: true });
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    // Start the asynchronous acquisition at commit. The same mount can
    // receive new interaction permissions while its delegate opens.
    const controller = new AbortController();
    const { signal } = controller;
    const ownedState: { value: typeof current.current } = { value: undefined };
    const fail = (error: unknown) => {
      if (
        signal.aborted &&
        (error === signal.reason ||
          (error instanceof RpcCancellationError && error.cause === signal.reason))
      ) {
        return;
      }
      report(error);
      if (signal.aborted) return;
      const source = focused.current;
      focused.current = null;
      const root = container.current;
      // Frame's separate React root removes the focused node before reporting failure.
      if (
        source &&
        !source.isConnected &&
        root &&
        root.ownerDocument.activeElement === root.ownerDocument.body
      ) {
        readingHost(root)?.focus({ preventScroll: true });
      }
      setFailure({ error });
    };
    const setup = async () => {
      const acquisition = await acquire(latest.current.context, signal, parent);
      if (signal.aborted) {
        await releaseComponent(acquisition.use, acquisition.flush);
        return;
      }
      const drawing = componentTiming();
      const onDrawn = () => {
        drawing?.("draw");
        setStage("drawn");
      };
      const projection: ContextProjection = {};
      const initial = latest.current;
      let rendered: Mounted<ComponentInput>;
      try {
        rendered = await mount(
          bindComponent(acquisition.use, acquisition.reference, acquisition.contract),
          {
            container: container.current!,
            props: ownedInput(initial, acquisition, projection),
            onError: fail,
            wrap: (children) => (
              <ComponentUse.Provider value={acquisition.use}>
                <Drawn onDrawn={onDrawn}>
                  {wrap(<Placed placement={latestPlacement.current}>{children}</Placed>)}
                </Drawn>
              </ComponentUse.Provider>
            ),
          },
        );
      } catch (error) {
        await releaseComponent(acquisition.use, acquisition.flush).catch(report);
        throw error;
      }
      if (signal.aborted) {
        await releaseComponent(acquisition.use, acquisition.flush, rendered);
      } else {
        current.current = ownedState.value = { acquisition, mount: rendered, projection };
        const closed = acquisition.use.lifetime.signal;
        closed.addEventListener("abort", () => setStage("closed"), { once: true, signal });
        if (latest.current !== initial) {
          await rendered.render(ownedInput(latest.current, acquisition, projection));
        }
      }
    };
    const work = parent ? parent.lifetime.withWork(setup) : setup();
    void work.catch(fail);
    return () => {
      controller.abort();
      focused.current = null;
      if (current.current === ownedState.value) current.current = undefined;
      const owned = ownedState.value;
      if (owned) {
        void releaseComponent(owned.acquisition.use, owned.acquisition.flush, owned.mount).catch(
          report,
        );
      }
    };
  }, [acquire, parent, report, wrap]);
  useLayoutEffect(() => {
    const owned = current.current;
    if (owned) {
      void owned.mount.render(ownedInput(input, owned.acquisition, owned.projection)).catch(report);
    }
  }, [input, report, placement]);
  if (failure) throw failure.error;
  return (
    <>
      {stage === "opening" && waiting}
      {stage === "closed" && fallback}
      <div
        ref={container}
        data-slot="installed-component-mount"
        onFocusCapture={(event) => {
          focused.current = visible && event.target instanceof Element ? event.target : null;
        }}
        onBlurCapture={(event) => {
          if (
            focused.current?.isConnected &&
            !(
              event.relatedTarget instanceof Node &&
              event.currentTarget.contains(event.relatedTarget)
            )
          ) {
            focused.current = null;
          }
        }}
        {...stylex.props(styles.container)}
      />
    </>
  );
}
