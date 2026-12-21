import {
  createContext,
  useContext,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type ComponentType,
  type ReactNode,
} from "react";
import { bindComponent, mount, type Mounted } from "@frame/runtime/react";
import type { Service } from "@frame/sdk";
import type { ObjectRef } from "@frame/runtime/protocol";
import { type Use } from "@frame/runtime/browser";
import { releaseComponent, trackComponentWork } from "./componentLifetime";
import type {
  ComponentContext,
  ComponentDefinition,
  FileComponentProps,
  PluginComponent,
  SaveFileRequest,
} from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import { Placed, useContentVisible, usePlacement, type Placement, isConcealed } from "@flame/ui";

const styles = stylex.create({ container: { display: "contents" } });
const ComponentUse = createContext<Use | undefined>(undefined);

export type ComponentAcquisition = (
  | {
      readonly file: FileComponentProps["context"]["file"]["source"];
      readonly runtime: FileComponentProps["context"]["runtime"];
    }
  | { readonly runtime: ComponentContext["runtime"] }
) & {
  readonly use: Use;
  readonly reference: ObjectRef;
  readonly contract: Service<SourceComponent>;
  flush(): Promise<void>;
};

type Instantiation = {
  instantiate(definition: ComponentDefinition, resources: AbortSignal): PluginComponent;
};
type HostInput = ComponentProps<PluginComponent> & Instantiation;
export type SourceComponent = ComponentType<
  (ComponentProps<PluginComponent> | FileComponentProps) & Instantiation
>;

type Props = HostInput & {
  acquire(context: ComponentContext, parent?: Use): Promise<ComponentAcquisition>;
  wrap(children: ReactNode): ReactNode;
  report(error: unknown): void;
};
type ComponentInput = ComponentProps<SourceComponent>;
interface ContextProjection {
  source?: ComponentContext;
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
  if ("file" in acquisition) {
    const { component, file } = input.context;
    if (
      !file ||
      file.source.workspaceId !== acquisition.file.workspaceId ||
      file.source.path !== acquisition.file.path ||
      file.source.version !== acquisition.file.version
    )
      throw new Error("File renderer lost its captured source");
    return {
      instantiate: input.instantiate,
      locale: input.locale,
      context: Object.freeze({ component, file, runtime: acquisition.runtime, signal, track }),
    };
  }
  const context: ComponentContext = Object.freeze({
    ...input.context,
    runtime: acquisition.runtime,
    signal,
    track,
    saveFile: (request: SaveFileRequest) => track(() => input.context.saveFile(request)),
  });
  projection.source = input.context;
  projection.value = context;
  return { ...input, context };
}

function readingHost(root: HTMLElement): HTMLElement | null {
  if (!root.isConnected || isConcealed(root)) return null;
  return root.parentElement?.closest<HTMLElement>("[tabindex]") ?? null;
}

export function NativeComponentMount({ acquire, wrap, report, ...input }: Props) {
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
  useEffect(() => {
    const retiredState = { value: false };
    const ownedState: { value: typeof current.current } = { value: undefined };
    const fail = (error: unknown) => {
      report(error);
      if (retiredState.value) return;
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
      const acquisition = await acquire(latest.current.context, parent);
      if (retiredState.value) {
        await releaseComponent(acquisition.use, acquisition.flush);
        return;
      }
      const projection: ContextProjection = {};
      let rendered: Mounted<ComponentInput>;
      try {
        rendered = await mount(
          bindComponent(acquisition.use, acquisition.reference, acquisition.contract),
          {
            container: container.current!,
            props: ownedInput(latest.current, acquisition, projection),
            onError: fail,
            wrap: (children) => (
              <ComponentUse.Provider value={acquisition.use}>
                {wrap(<Placed placement={latestPlacement.current}>{children}</Placed>)}
              </ComponentUse.Provider>
            ),
          },
        );
      } catch (error) {
        await releaseComponent(acquisition.use, acquisition.flush).catch(report);
        throw error;
      }
      if (retiredState.value) {
        await releaseComponent(acquisition.use, acquisition.flush, rendered);
      } else {
        current.current = ownedState.value = { acquisition, mount: rendered, projection };
      }
    };
    const work = parent ? parent.lifetime.withWork(setup) : setup();
    void work.catch(fail);
    return () => {
      retiredState.value = true;
      focused.current = null;
      if (current.current === ownedState.value) current.current = undefined;
      const owned = ownedState.value;
      if (owned)
        void releaseComponent(owned.acquisition.use, owned.acquisition.flush, owned.mount).catch(
          report,
        );
    };
  }, [acquire, parent, report, wrap]);
  useLayoutEffect(() => {
    const owned = current.current;
    if (owned)
      void owned.mount.render(ownedInput(input, owned.acquisition, owned.projection)).catch(report);
  }, [input, report, placement]);
  if (failure) throw failure.error;
  return (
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
            event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget)
          )
        ) {
          focused.current = null;
        }
      }}
      {...stylex.props(styles.container)}
    />
  );
}
