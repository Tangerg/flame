import {
  mutationSettlementIsUnknown,
  observeRuntimeSnapshot,
  type ComponentSource,
  type WorkbenchContext,
} from "@flame/component-sdk";
import {
  readConfiguredModelCatalog,
  type ModelCatalog,
  type MutationPromise,
  type WorkbenchRuntime,
} from "@flame/runtime-client";
import type {
  Probe,
  Provider,
  RoleModel,
  UpdateProviderRequest,
} from "@flame/runtime-client/wire";
import type { ProviderEdit } from "./edit";

export type SettingsContext = Pick<
  WorkbenchContext,
  "component" | "runtime" | "runtimeIdentity" | "signal" | "track"
>;

export interface Read<T> {
  readonly value?: T;
  /** The last read failed. An earlier value stands. */
  readonly error?: unknown;
  readonly loading: boolean;
}

export type RoleKind = RoleModel["role"];
export const ROLES = [
  "utility",
  "embedding",
] as const satisfies readonly RoleKind[];

interface Values {
  providers: Provider[];
  models: ModelCatalog;
  utility: RoleModel;
  embedding: RoleModel;
}
type Reads = { readonly [K in keyof Values]: Read<Values[K]> };

type Subject = { provider: string; test?: string } | { role: RoleKind };

/** A command until it has worked. */
export type Command =
  | { readonly phase: "running" }
  | {
      readonly phase: "refused";
      readonly subject: Subject;
      readonly error: unknown;
    }
  | {
      /** It was never answered. */
      readonly phase: "unknown";
      readonly subject: Subject;
      readonly error: unknown;
      readonly isChecking: boolean;
      /** Asks what became of it. */
      check(context: SettingsContext): Promise<boolean>;
    };

interface Snapshot extends Reads {
  /** The page no longer hears of changes. */
  readonly unwatched?: unknown;
  /** By provider ID, model role or tested version. */
  readonly commands: ReadonlyMap<string, Command>;
  /** By tested version, so a changed provider has none. */
  readonly outcomes: ReadonlyMap<string, Probe["state"]>;
}

const testPrefix = ({ id }: Provider) => `test/${encodeURIComponent(id)}@`;
export const testOf = (provider: Provider) =>
  testPrefix(provider) + provider.version;

export function previousTest(
  commands: Snapshot["commands"],
  provider: Provider,
) {
  const prefix = testPrefix(provider);
  const current = testOf(provider);
  let refused: Command | undefined;
  for (const [key, command] of commands) {
    if (key === current || !key.startsWith(prefix)) continue;
    if (command.phase === "unknown") return command;
    if (command.phase === "refused") refused = command;
  }
  return refused;
}

const UNREAD = { loading: true } as const;
const initial = (): Snapshot => ({
  providers: UNREAD,
  models: UNREAD,
  utility: UNREAD,
  embedding: UNREAD,
  commands: new Map(),
  outcomes: new Map(),
});

export class ProviderSettings {
  readonly #source: ComponentSource;
  readonly #listeners = new Set<() => void>();
  readonly #reads = new Map<keyof Values, AbortController>();
  #snapshot = initial();

  constructor(source: ComponentSource) {
    source.signal.throwIfAborted();
    this.#source = source;
    source.signal.addEventListener(
      "abort",
      () => {
        for (const read of this.#reads.values()) read.abort();
        this.#reads.clear();
        this.#update(initial());
      },
      { once: true },
    );
  }

  getSnapshot = (): Snapshot => this.#snapshot;
  subscribe = (listener: () => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  observe(context: SettingsContext) {
    this.#assert(context);
    // What an earlier visit was told has been read.
    this.#update({
      unwatched: undefined,
      outcomes: new Map(),
      commands: new Map(
        [...this.#snapshot.commands].filter(
          ([, { phase }]) => phase !== "refused",
        ),
      ),
    });
    return observeRuntimeSnapshot(
      {
        runtime: context.runtime,
        signal: AbortSignal.any([context.signal, this.#source.signal]),
        track: context.track,
      },
      { topics: [{ name: "models" }] },
      (signal) => {
        for (const key of ["providers", "models", ...ROLES] as const)
          this.read(context, key, signal);
      },
      (error) => this.#update({ unwatched: error }),
    );
  }

  read<K extends keyof Values>(
    context: SettingsContext,
    key: K,
    parent = context.signal,
  ) {
    if (this.#source.signal.aborted || context.signal.aborted || parent.aborted)
      return;
    this.#assert(context);
    this.#reads.get(key)?.abort();
    const controller = new AbortController();
    this.#reads.set(key, controller);
    const signal = AbortSignal.any([
      controller.signal,
      this.#source.signal,
      context.signal,
      parent,
    ]);
    this.#show(key, { ...this.#read(key), loading: true });
    void context
      .track(() => READERS[key](context.runtime, signal))
      .then(
        (value): Read<Values[K]> => ({ value, loading: false }),
        (error: unknown): Read<Values[K]> => ({
          value: this.#read(key).value,
          error,
          loading: false,
        }),
      )
      .then((read) => {
        if (this.#reads.get(key) === controller) this.#reads.delete(key);
        if (!signal.aborted) this.#show(key, read);
      });
  }

  /** Saves a connection, then finds out whether it works. */
  async save(context: SettingsContext, edit: ProviderEdit): Promise<boolean> {
    const request = edit.toUpdate();
    return (
      !request ||
      this.#change(context, request, (context, provider) => {
        if (provider.enabled && provider.configured)
          void this.test(context, provider);
      })
    );
  }

  setEnabled(
    context: SettingsContext,
    { id, version }: Provider,
    enabled: boolean,
  ) {
    return this.#change(context, { provider: id, version, enabled });
  }

  /** Takes away what is saved for a provider: its key and its address. */
  disconnect(context: SettingsContext, { id, version }: Provider) {
    return this.#change(context, {
      provider: id,
      version,
      credential: { op: "clear" },
      baseUrl: null,
    });
  }

  test(context: SettingsContext, provider: Provider) {
    const tested = testOf(provider);
    const { id, version } = provider;
    const prefix = testPrefix(provider);
    for (const key of this.#snapshot.commands.keys()) {
      if (key.startsWith(prefix)) this.dismissRefusal(key);
    }
    return this.#send(
      context,
      { provider: id, test: tested },
      () => context.runtime.providers.test({ provider: id, version }),
      (_, { state }) =>
        this.#update({
          outcomes: new Map(this.#snapshot.outcomes).set(tested, state),
        }),
    );
  }

  setRole(context: SettingsContext, next: RoleModel) {
    const { role, version } = next;
    return this.#send(
      context,
      { role },
      () => context.runtime.models.setRole(next),
      (context, saved) => {
        if (this.#snapshot[role].value?.version === version)
          this.#show(role, { value: saved, loading: false });
        this.read(context, role);
      },
    );
  }

  /** Its last command is under way or unanswered, which holds back the next one. */
  isHeld(resource: string): boolean {
    const phase = this.#snapshot.commands.get(resource)?.phase;
    return phase === "running" || phase === "unknown";
  }

  /** Why a command was refused no longer matters once its reader moves on. */
  dismissRefusal(resource: string) {
    if (this.#snapshot.commands.get(resource)?.phase === "refused")
      this.#command(resource);
  }

  // An answer stands until the next read. It replaces only the version its command
  // was sent for, because a read may have seen more by the time it arrives.
  #change(
    context: SettingsContext,
    request: UpdateProviderRequest,
    changed?: (context: SettingsContext, provider: Provider) => void,
  ) {
    return this.#send(
      context,
      { provider: request.provider },
      () => context.runtime.providers.update(request),
      (context, provider) => {
        const { providers } = this.#snapshot;
        this.#show("providers", {
          ...providers,
          value: providers.value?.map((other) =>
            other.id === provider.id && other.version === request.version
              ? provider
              : other,
          ),
        });
        this.read(context, "providers");
        changed?.(context, provider);
      },
    );
  }

  /** Resolves to whether the command worked. */
  #send<T>(
    context: SettingsContext,
    subject: Subject,
    execute: () => MutationPromise<T>,
    accept: (context: SettingsContext, answer: T) => void,
  ): Promise<boolean> {
    this.#assert(context);
    const resource =
      "role" in subject ? subject.role : (subject.test ?? subject.provider);
    if (this.isHeld(resource)) return Promise.resolve(false);
    const original = context.track(execute);
    const unanswered = (error: unknown, isChecking = false): Command => ({
      phase: "unknown",
      subject,
      error,
      isChecking,
      check: (context) => {
        this.#assert(context);
        return settle(
          context,
          context.track(() => original.retry({ signal: context.signal })),
          unanswered(error, true),
        );
      },
    });
    const settle = async (
      context: SettingsContext,
      answer: Promise<T>,
      command: Command,
    ) => {
      this.#command(resource, command);
      const isCurrent = () => this.#snapshot.commands.get(resource) === command;
      let value: T;
      try {
        value = await answer;
      } catch (error) {
        if (!isCurrent()) return false;
        const isUnanswered =
          mutationSettlementIsUnknown(error) ||
          (command.phase === "unknown" && context.signal.aborted);
        this.#command(
          resource,
          isUnanswered
            ? unanswered(error)
            : { phase: "refused", subject, error },
        );
        return false;
      }
      if (!isCurrent()) return false;
      this.#command(resource);
      accept(context, value);
      return true;
    };
    return settle(context, original, { phase: "running" });
  }

  #assert(context: SettingsContext) {
    this.#source.signal.throwIfAborted();
    context.signal.throwIfAborted();
    const { component, runtimeIdentity } = this.#source;
    if (
      context.runtimeIdentity !== runtimeIdentity ||
      context.component.installationId !== component.installationId ||
      context.component.release !== component.release ||
      context.component.componentId !== component.componentId
    )
      throw new Error("provider settings belong to another installed source");
  }

  #read<K extends keyof Values>(key: K): Read<Values[K]> {
    const reads: Reads = this.#snapshot;
    return reads[key];
  }

  #show<K extends keyof Values>(key: K, read: Read<Values[K]>) {
    this.#update({ [key]: read });
  }

  #command(resource: string, value?: Command) {
    const commands = new Map(this.#snapshot.commands);
    if (value) commands.set(resource, value);
    else commands.delete(resource);
    this.#update({ commands });
  }

  #update(change: Partial<Snapshot>) {
    this.#snapshot = { ...this.#snapshot, ...change };
    for (const listener of this.#listeners) listener();
  }
}

const READERS: {
  readonly [K in keyof Values]: (
    client: WorkbenchRuntime,
    signal: AbortSignal,
  ) => Promise<Values[K]>;
} = {
  providers: async (client, signal) =>
    client.providers.list({}, signal).autoPagingToArray(),
  models: readConfiguredModelCatalog,
  utility: (client, signal) => client.models.role({ role: "utility" }, signal),
  embedding: (client, signal) =>
    client.models.role({ role: "embedding" }, signal),
};
