import type { HostContext } from "@/features/plugins/adapters/componentContext";
import type { InstalledPackage } from "@/features/plugins/adapters/packages";
import { useEffect, useMemo, useRef, useSyncExternalStore, type ReactNode } from "react";
import type { ChildLifetime } from "dougong";
import { parseJSON, stringifyJSON } from "@frame/sdk/json";
import { checkRequest, type FlameClient } from "@flame/runtime-client";
import { type ComponentScope, type ResolvePluginPointRequest } from "@flame/runtime-client/wire";
import {
  type ComponentComposition,
  type ComponentReference,
  type ComponentValue,
} from "@flame/component-sdk";
import { type ContributionScope } from "@/extensions/definePlugin";
import { reportPluginError } from "@/extensions/errors";
import { ASYNC_OWNERSHIP_RETIRED, settleBeforeAbort } from "@/lib/asyncOwnership";
import { operationBinding, usePackages } from "@/features/plugins/adapters/packages";
import {
  ComponentModules,
  type LoadedComponent,
} from "@/features/plugins/adapters/componentModules";
import {
  ComponentBoundary,
  ComponentLoading,
  RenderingComponent,
  componentFailureScope,
} from "@/features/plugins/ui/InstalledComponent";
import { type RuntimeConnectionGeneration } from "@/features/connection/public/services";
import { packageId } from "@/features/plugins/adapters/packages";
interface LoadedContribution extends LoadedComponent {
  valueSource: unknown;
  key: string;
  reference: ComponentReference;
  value: ComponentValue;
  binding: HostContext["binding"];
}

interface ResolvedComponent extends LoadedContribution {
  compose: ComponentContextRenderer;
}

type ComponentContextRenderer = (
  context: HostContext,
  composition: ComponentComposition,
) => ReactNode;

type CompositionContext = Pick<
  HostContext,
  "component" | "signal" | "workspace" | "sessionId" | "historyId" | "file" | "toolResult"
>;

function identity(value: ComponentReference): string {
  return `${value.installationId}/${value.release}/${value.componentId}`;
}

// A composed component cannot choose its own target; its scope reads the one
// the composing host captured.
const CAPTURED_SCOPE_CONTEXT: Partial<Record<ComponentScope, keyof CompositionContext>> = {
  workspace: "workspace",
  session: "sessionId",
  file: "file",
  toolResult: "toolResult",
};

function assertCapturedScope(scope: ComponentScope, context: CompositionContext): void {
  const key = CAPTURED_SCOPE_CONTEXT[scope];
  if ((key && !context[key]) || (scope === "session" && !context.historyId))
    throw new Error(`The composed component requires captured ${scope} context.`);
}

function composedValue(value: unknown): ComponentValue {
  if (
    !value ||
    typeof value !== "object" ||
    !("component" in value) ||
    typeof value.component !== "string"
  )
    throw new Error("The component point value must name a local component.");
  return { component: value.component, props: "props" in value ? value.props : undefined };
}

// Runtime owns contribution membership and order. This adapter only realizes
// exact component bindings and keeps the captured parent context/lifetime.
export class ComponentCompositions {
  constructor(
    readonly client: FlameClient,
    private readonly modules: ComponentModules,
    readonly generation: RuntimeConnectionGeneration,
    private readonly moduleScope: ContributionScope,
  ) {}

  reload = () => this.modules.reload();

  renderer(
    lifetime: ContributionScope,
    ancestry: readonly ComponentReference[],
  ): ComponentContextRenderer {
    return (context, composition) => (
      <ComposedComponents
        host={this}
        lifetime={lifetime}
        ancestry={ancestry}
        context={context}
        composition={composition}
      />
    );
  }

  async resolve(
    request: ResolvePluginPointRequest,
    installations: readonly InstalledPackage[],
    context: CompositionContext,
    lifetime: ContributionScope,
    ancestry: readonly ComponentReference[],
  ): Promise<LoadedContribution[]> {
    const signal = AbortSignal.any([context.signal, lifetime.lifetime.signal]);
    const page = await lifetime.lifetime.track(() => this.client.bindings.point(request, signal));
    signal.throwIfAborted();
    return Promise.all(
      page.matches.map(async (binding) => {
        const installation = installations.find(
          (row) =>
            row.id === binding.source.installationId &&
            row.selected.digest === binding.source.release &&
            row.presentation === "admitted",
        );
        if (!installation) throw new Error("The composed plugin release is no longer available.");
        const value = composedValue(binding.value);
        const entry = installation.release.components.find(
          (row) => row.id === value.component && row.placement === "export",
        );
        if (!entry)
          throw new Error(
            `The composed component "${value.component}" is not exported by its bound release.`,
          );
        const reference: ComponentReference = {
          installationId: binding.source.installationId,
          release: binding.source.release,
          componentId: entry.id,
        };
        if (ancestry.some((parent) => identity(parent) === identity(reference)))
          throw new Error(
            `Component composition cycle: ${[...ancestry, reference].map(identity).join(" -> ")}`,
          );
        assertCapturedScope(entry.scope, context);
        const operations = operationBinding(installation, entry);
        const loaded = await settleBeforeAbort(
          this.modules.component(this.moduleScope, this.generation, installation, entry),
          signal,
        );
        if (loaded === ASYNC_OWNERSHIP_RETIRED) throw signal.reason;
        signal.throwIfAborted();
        return {
          ...loaded,
          valueSource: binding.value,
          key: `${binding.source.installationId}/${binding.source.release}/${binding.source.contributionId}`,
          reference,
          value,
          binding: operations,
        };
      }),
    );
  }
}

interface CompositionProps {
  host: ComponentCompositions;
  lifetime: ContributionScope;
  ancestry: readonly ComponentReference[];
  context: HostContext;
  composition: ComponentComposition;
}

function ComposedComponents(props: CompositionProps) {
  const packages = usePackages();
  const { composition } = props;
  const requestKey = stringifyJSON({
    owner: {
      installationId: props.context.component.installationId,
      release: props.context.component.release,
    },
    pointId: composition.pointId,
    target: composition.target,
    attributes: composition.attributes,
    ...(composition.order !== undefined ? { order: composition.order } : {}),
  });
  const resetKey = useMemo(
    () => ({ requestKey, rows: packages.data }),
    [requestKey, packages.data],
  );
  return (
    <ComponentBoundary
      scope={componentFailureScope(props.context.component, props.host.generation)}
      resetKey={resetKey}
      reload={props.host.reload}
    >
      <InstalledComposition
        {...props}
        rows={packages.data}
        failure={packages.error}
        requestKey={requestKey}
      />
    </ComponentBoundary>
  );
}

type CompositionSnapshot =
  | { status: "loading" }
  | { status: "failed"; error: unknown }
  | {
      status: "ready";
      signature: string;
      entries: ResolvedComponent[];
      lifetime: ContributionScope<ChildLifetime>;
    };

class CompositionInstance {
  private snapshot: CompositionSnapshot = { status: "loading" };
  private readonly listeners = new Set<() => void>();
  private readonly reads = new Map<ChildLifetime, Promise<void>>();
  private retiring = Promise.resolve();

  constructor(
    private readonly host: ComponentCompositions,
    private readonly lifetime: ContributionScope,
    private readonly ancestry: readonly ComponentReference[],
    private readonly context: CompositionContext,
    private readonly requestKey: string,
  ) {}

  getSnapshot = () => this.snapshot;
  subscribe = (listener: () => void) => {
    this.listeners.add(listener);
    return () => {
      this.listeners.delete(listener);
    };
  };

  private publish(snapshot: CompositionSnapshot) {
    this.snapshot = snapshot;
    for (const listener of this.listeners) listener();
  }

  private retireRendering(): Promise<void> {
    if (this.snapshot.status === "ready") {
      const current = this.snapshot;
      this.publish({ status: "loading" });
      const closing = current.lifetime.lifetime.dispose();
      this.retiring = Promise.all([this.retiring, closing]).then(() => undefined);
    }
    return this.retiring;
  }

  refresh(rows: InstalledPackage[], predecessor: Promise<void>): () => void {
    if (this.lifetime.lifetime.signal.aborted || this.context.signal.aborted) return () => {};
    const read = this.lifetime.child("component-point-read");
    const { lifetime } = read;
    const signal = AbortSignal.any([this.context.signal, lifetime.signal]);
    if (
      this.snapshot.status === "ready" &&
      this.snapshot.entries.some(
        ({ reference }) =>
          !rows.some(
            (row) =>
              row.id === reference.installationId &&
              row.selected.digest === reference.release &&
              row.presentation === "admitted",
          ),
      )
    ) {
      void this.retireRendering().catch((error: unknown) => this.report(error));
    }
    const load = async () => {
      try {
        await predecessor;
        await this.retiring;
        signal.throwIfAborted();
        const contributions = await this.host.resolve(
          checkRequest("bindings.point", parseJSON(this.requestKey)),
          rows,
          this.context,
          read,
          this.ancestry,
        );
        signal.throwIfAborted();
        const signature = stringifyJSON(
          contributions.map((entry) => [entry.key, entry.valueSource]),
        );
        if (this.snapshot.status === "ready" && this.snapshot.signature === signature) return;
        await this.retireRendering();
        signal.throwIfAborted();
        const rendering = this.lifetime.child("component-composition");
        const entries = contributions.map((entry) => ({
          ...entry,
          compose: this.host.renderer(rendering, [...this.ancestry, entry.reference]),
        }));
        this.publish({ status: "ready", signature, entries, lifetime: rendering });
      } catch (error) {
        if (!signal.aborted) {
          let reason = error;
          try {
            await this.retireRendering();
          } catch (cleanupError) {
            reason = new AggregateError(
              [error, cleanupError],
              "Component composition failed to retire",
            );
          }
          if (!signal.aborted) this.publish({ status: "failed", error: reason });
        }
      } finally {
        try {
          await lifetime.dispose();
        } finally {
          this.reads.delete(lifetime);
        }
      }
    };
    const work = this.lifetime.lifetime.track(() => load());
    this.reads.set(lifetime, work);
    void work.catch((error: unknown) => this.report(error));
    return () => {
      void lifetime.dispose().catch((error: unknown) => this.report(error));
    };
  }

  report(error: unknown) {
    reportPluginError(packageId(this.context.component.installationId), "other", error);
  }

  async dispose(): Promise<void> {
    const rendering = this.retireRendering();
    const reads = [...this.reads].map(async ([lifetime, work]) => {
      await Promise.all([lifetime.dispose(), work]);
    });
    await Promise.all([rendering, ...reads]);
  }
}

function InstalledComposition({
  host,
  lifetime,
  ancestry,
  context,
  composition,
  rows,
  failure,
  requestKey,
}: CompositionProps & {
  rows: InstalledPackage[] | undefined;
  failure: unknown;
  requestKey: string;
}) {
  const retiring = useRef(Promise.resolve());
  const { component, signal, workspace, sessionId, historyId, file, toolResult } = context;
  const instance = useMemo(
    () =>
      new CompositionInstance(
        host,
        lifetime,
        ancestry,
        { component, signal, workspace, sessionId, historyId, file, toolResult },
        requestKey,
      ),
    [
      host,
      lifetime,
      ancestry,
      component,
      signal,
      workspace,
      sessionId,
      historyId,
      file,
      toolResult,
      requestKey,
    ],
  );
  const result = useSyncExternalStore(instance.subscribe, instance.getSnapshot);
  useEffect(
    () => () => {
      retiring.current = instance.dispose();
      void retiring.current.catch((error: unknown) => instance.report(error));
    },
    [instance],
  );
  useEffect(() => (rows ? instance.refresh(rows, retiring.current) : undefined), [instance, rows]);
  if (failure) throw failure;
  if (result.status === "failed") throw result.error;
  if (!rows) return <ComponentLoading />;
  const descriptor = rows
    .find((row) => row.id === component.installationId && row.selected.digest === component.release)
    ?.release.points.find((point) => point.id === composition.pointId);
  if (!descriptor) throw new Error("The composing component's point is unavailable.");
  if (descriptor.ordering === "explicitList" && composition.order === undefined)
    throw new Error("An explicit composition requires a choice or order.");
  if (result.status === "loading") return <ComponentLoading />;
  const render = (entry: ResolvedComponent, children?: ReactNode) => (
    <RenderingComponent
      key={entry.key}
      entry={entry.component}
      reload={entry.reload}
      resources={entry.signal}
      runtime={host.client}
      binding={entry.binding}
      lifetime={result.lifetime}
      component={entry.reference}
      generation={host.generation}
      compose={entry.compose}
      saveFile={context.saveFile}
      workspace={context.workspace}
      sessionId={context.sessionId}
      historyId={context.historyId}
      file={context.file}
      toolResult={context.toolResult}
      sessionTarget={context.sessionTarget}
      input={composition.input}
      contribution={entry.value.props}
    >
      {children}
    </RenderingComponent>
  );
  if (descriptor.composition === "decoration")
    return result.entries.reduceRight<ReactNode>(
      (children, entry) => render(entry, children),
      composition.children,
    );
  if (descriptor.composition === "selection")
    return result.entries.length ? render(result.entries[0]!) : composition.children;
  if (descriptor.composition === "collection")
    return (
      <>
        {composition.children}
        {result.entries.map((entry) => render(entry))}
      </>
    );
  throw new Error("The component point has an unsupported composition rule.");
}
