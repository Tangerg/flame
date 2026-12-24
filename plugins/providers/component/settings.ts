import {
  mutationSettlementIsUnknown,
  type WorkbenchContext,
  type ComponentSource,
  observeRuntimeSnapshot,
} from "@flame/component-sdk";
import {
  readConfiguredModelCatalog,
  type WorkbenchRuntime,
  type ModelCatalog,
  type MutationPromise,
} from "@flame/runtime-client";
import type { Provider, Probe, RoleModel } from "@flame/runtime-client/wire";
import { ProviderCredentialsDraft } from "./draft";

type SettingsContext = Pick<
  WorkbenchContext,
  "component" | "runtime" | "runtimeIdentity" | "signal" | "track"
>;

export type Feedback =
  | { kind: "saved" }
  | { kind: "connectionRemoved" }
  | { kind: "tested"; outcome: Probe["state"] }
  | { kind: "error"; error: unknown };
export type ConnectionRemoval = "key" | "connection";
export type Command =
  | { phase: "running" }
  /** It was never answered. `checking` asks what became of it. */
  | { phase: "unknown"; error: unknown; checking?: boolean };
export type Read<T> =
  | { readonly phase: "loading"; readonly data?: T }
  | { readonly phase: "failed"; readonly data?: T; readonly error: unknown }
  | { readonly phase: "ready"; readonly data: T };
interface Results {
  providers: Provider[];
  models: ModelCatalog;
  utility: RoleModel;
  embedding: RoleModel;
}
type ReadKey = keyof Results;

const ROLE_KINDS = ["utility", "embedding"] as const;
export type RoleKind = (typeof ROLE_KINDS)[number];

function isRoleKind(resource: string): resource is RoleKind {
  return (ROLE_KINDS as readonly string[]).includes(resource);
}
interface Snapshot {
  readonly providers: Read<Provider[]>;
  readonly models: Read<ModelCatalog>;
  readonly utility: Read<RoleModel>;
  readonly embedding: Read<RoleModel>;
  readonly observationFailure?: { readonly error: unknown };
  readonly drafts: ReadonlyMap<string, ProviderCredentialsDraft>;
  readonly commands: ReadonlyMap<string, Command>;
  readonly feedback: ReadonlyMap<string, Feedback>;
  readonly probing: ReadonlySet<string>;
}
interface CommandObservation {
  read(recover: boolean, context: SettingsContext): Promise<() => void>;
  readonly submission?: CredentialSubmission;
}

interface CredentialSubmission {
  readonly providerId: string;
  readonly revision: symbol | undefined;
  settle(): void;
}

type TrackedCommand = Command & { readonly observation: CommandObservation };

interface SettingsState extends Omit<Snapshot, "commands"> {
  readonly commands: ReadonlyMap<string, TrackedCommand>;
}

export const providerResource = (id: string) =>
  JSON.stringify(["provider", id]);

function loadingSnapshot(): SettingsState {
  return {
    providers: { phase: "loading" },
    models: { phase: "loading" },
    utility: { phase: "loading" },
    embedding: { phase: "loading" },
    drafts: new Map(),
    commands: new Map(),
    feedback: new Map(),
    probing: new Set(),
  };
}

export class ProviderSettings {
  readonly #runtimeIdentity: object;
  readonly #component: ComponentSource["component"];
  readonly #signal: AbortSignal;
  readonly #listeners = new Set<() => void>();
  readonly #reads = new Map<ReadKey, AbortController>();
  #snapshot = loadingSnapshot();

  constructor(source: ComponentSource) {
    source.signal.throwIfAborted();
    this.#runtimeIdentity = source.runtimeIdentity;
    this.#component = source.component;
    this.#signal = source.signal;
    this.#signal.addEventListener(
      "abort",
      () => {
        for (const controller of this.#reads.values()) controller.abort();
        this.#reads.clear();
        this.#snapshot = loadingSnapshot();
        this.#publish();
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
    if (this.#snapshot.observationFailure) {
      this.#snapshot = { ...this.#snapshot, observationFailure: undefined };
      this.#publish();
    }
    return observeRuntimeSnapshot(
      {
        runtime: context.runtime,
        signal: AbortSignal.any([context.signal, this.#signal]),
        track: context.track,
      },
      { topics: [{ name: "models" }] },
      (signal) => this.refresh(context, signal),
      (error) => {
        this.#snapshot = { ...this.#snapshot, observationFailure: { error } };
        this.#publish();
      },
    );
  }

  refresh(context: SettingsContext, signal = context.signal) {
    for (const key of ["providers", "models", ...ROLE_KINDS] as const)
      this.refreshRead(context, key, signal);
  }

  refreshRead<K extends ReadKey>(
    context: SettingsContext,
    key: K,
    parent = context.signal,
  ) {
    if (this.#signal.aborted || context.signal.aborted || parent.aborted)
      return;
    this.#assert(context);
    this.#cancelRead(key);
    const controller = new AbortController();
    this.#reads.set(key, controller);
    const signal = AbortSignal.any([
      controller.signal,
      this.#signal,
      context.signal,
      parent,
    ]);
    this.#snapshot = {
      ...this.#snapshot,
      [key]: { phase: "loading", data: this.#snapshot[key].data },
    };
    this.#publish();
    void context.track(async () => {
      try {
        const data = await readers[key](context.runtime, signal);
        if (signal.aborted) return;
        const previous = this.#snapshot.providers.data;
        this.#snapshot = {
          ...this.#snapshot,
          [key]: { phase: "ready", data },
        };
        if (key === "providers" && previous) {
          const next = this.#snapshot.providers.data;
          const drafts = new Map(this.#snapshot.drafts);
          for (const row of previous) {
            const current = next?.find(({ id }) => id === row.id);
            const source = row.profile?.source;
            const selected = current?.profile?.source;
            if (
              !selected ||
              selected.installationId !== source?.installationId ||
              selected.release !== source.release ||
              selected.contributionId !== source.contributionId
            ) {
              drafts.delete(row.id);
              this.#feedback(providerResource(row.id));
            }
          }
          this.#snapshot = { ...this.#snapshot, drafts };
        }
      } catch (error) {
        if (!signal.aborted)
          this.#snapshot = {
            ...this.#snapshot,
            [key]: { phase: "failed", data: this.#snapshot[key].data, error },
          };
      } finally {
        if (this.#reads.get(key) === controller) this.#reads.delete(key);
        if (!signal.aborted) this.#publish();
      }
    });
  }

  edit(
    context: SettingsContext,
    provider: Provider,
    draft: ProviderCredentialsDraft,
  ) {
    this.#assert(context);
    const resource = providerResource(provider.id);
    // A value equal to the current provider may be a correction to a pending save.
    const savingCredentials =
      this.#snapshot.commands.get(resource)?.observation.submission !==
      undefined;
    this.#storeDraft(
      provider.id,
      savingCredentials ? draft : draft.rebase(provider),
    );
    this.#feedback(resource);
    this.#publish();
  }

  save(
    context: SettingsContext,
    provider: Provider,
    submitted: ProviderCredentialsDraft,
  ) {
    this.#assert(context);
    if (this.#snapshot.probing.has(provider.id)) return Promise.resolve(false);
    return this.#save(context, provider, submitted);
  }

  #save(
    context: SettingsContext,
    provider: Provider,
    submitted: ProviderCredentialsDraft,
    applied?: (value: Provider) => void,
  ) {
    return this.#command(
      context,
      providerResource(provider.id),
      () => context.runtime.providers.update(submitted.toUpdate(provider)),
      {
        providerId: provider.id,
        revision: submitted.revision,
        settle: () => {
          const current = this.#snapshot.drafts.get(provider.id) ?? submitted;
          this.#storeDraft(provider.id, current.settle(submitted));
          if (current.revision === submitted.revision)
            this.#feedback(providerResource(provider.id), { kind: "saved" });
        },
      },
      applied,
    );
  }

  removeSaved(
    context: SettingsContext,
    selection: Provider,
    removal: ConnectionRemoval,
  ) {
    const provider = selection.id;
    this.#assert(context);
    if (this.#snapshot.probing.has(provider)) return Promise.resolve(false);
    const resource = providerResource(provider);
    const revision = this.#snapshot.drafts.get(provider)?.revision;
    const connection = removal === "connection";
    return this.#command(
      context,
      resource,
      () =>
        context.runtime.providers.update({
          provider,
          version: selection.version,
          credential: { op: "clear" },
          ...(connection ? { baseUrl: null } : {}),
        }),
      connection
        ? {
            providerId: provider,
            revision,
            settle: () => {
              if (this.#snapshot.drafts.get(provider)?.revision === revision)
                this.#feedback(resource, { kind: "connectionRemoved" });
            },
          }
        : undefined,
    );
  }

  /** What became of the last command stops speaking once its reader moves on. */
  dismissFeedback(resource: string) {
    this.#feedback(resource);
    this.#publish();
  }

  setRole(context: SettingsContext, next: RoleModel) {
    return this.#command(context, next.role, () =>
      context.runtime.models.setRole(next),
    );
  }

  async test(
    context: SettingsContext,
    provider: Provider,
    draft: ProviderCredentialsDraft,
  ) {
    this.#assert(context);
    const resource = providerResource(provider.id);
    if (
      this.#snapshot.commands.has(resource) ||
      this.#snapshot.probing.has(provider.id)
    )
      return;
    const probing = new Set(this.#snapshot.probing).add(provider.id);
    this.#snapshot = { ...this.#snapshot, probing };
    this.#feedback(resource);
    this.#publish();
    const revision = this.#snapshot.drafts.get(provider.id)?.revision;
    let version = provider.version;
    try {
      if (
        draft.dirty(provider) &&
        !(await this.#save(context, provider, draft, (saved) => {
          version = saved.version;
        }))
      )
        return;
      context.signal.throwIfAborted();
      this.#feedback(resource);
      this.#publish();
      await this.#command(
        context,
        resource,
        () =>
          context.runtime.providers.test({ provider: provider.id, version }),
        undefined,
        (result) => {
          if (this.#snapshot.drafts.get(provider.id)?.revision === revision)
            this.#feedback(resource, { kind: "tested", outcome: result.state });
        },
      );
    } catch (error) {
      if (
        !this.#signal.aborted &&
        !context.signal.aborted &&
        this.#snapshot.drafts.get(provider.id)?.revision === revision
      )
        this.#feedback(resource, { kind: "error", error });
    } finally {
      if (!this.#signal.aborted) {
        const probing = new Set(this.#snapshot.probing);
        probing.delete(provider.id);
        this.#snapshot = { ...this.#snapshot, probing };
        this.#publish();
      }
    }
  }

  recover(context: SettingsContext, resource: string) {
    this.#assert(context);
    const command = this.#snapshot.commands.get(resource);
    if (command?.phase !== "unknown" || command.checking) return;
    return this.#observe(context, resource, {
      ...command,
      checking: true,
    });
  }

  #command<T>(
    context: SettingsContext,
    resource: string,
    execute: () => MutationPromise<T>,
    submission?: CredentialSubmission,
    applied?: (result: T) => void,
  ) {
    this.#assert(context);
    if (this.#snapshot.commands.has(resource)) return Promise.resolve(false);
    this.#feedback(resource);
    try {
      const original = context.track(execute);
      const observation: CommandObservation = {
        submission,
        async read(recover, observer) {
          const result = await (recover
            ? observer.track(() => original.retry({ signal: observer.signal }))
            : original);
          return () => applied?.(result);
        },
      };
      return this.#observe(context, resource, {
        phase: "running",
        observation,
      });
    } catch (error) {
      this.#feedback(resource, { kind: "error", error });
      this.#publish();
      return Promise.resolve(false);
    }
  }

  async #observe(
    context: SettingsContext,
    resource: string,
    command: TrackedCommand,
  ) {
    const { observation } = command;
    const recover = command.phase === "unknown";
    this.#setCommand(resource, command);
    this.#publish();
    let apply: () => void;
    try {
      apply = await observation.read(recover, context);
    } catch (error) {
      if (this.#snapshot.commands.get(resource) !== command) return false;
      if (
        mutationSettlementIsUnknown(error) ||
        (recover && context.signal.aborted)
      )
        this.#setCommand(resource, { phase: "unknown", observation, error });
      else {
        const submitted = observation.submission;
        if (
          !submitted ||
          this.#snapshot.drafts.get(submitted.providerId)?.revision ===
            submitted.revision
        )
          this.#feedback(resource, { kind: "error", error });
        this.#setCommand(resource);
      }
      this.#publish();
      return false;
    }
    if (this.#snapshot.commands.get(resource) !== command) return false;
    this.#setCommand(resource);
    observation.submission?.settle();
    apply();
    this.#publish();
    if (isRoleKind(resource)) this.refreshRead(context, resource);
    else {
      this.refreshRead(context, "providers");
      this.refreshRead(context, "models");
    }
    return true;
  }

  #assert(context: SettingsContext) {
    this.#signal.throwIfAborted();
    context.signal.throwIfAborted();
    if (
      context.runtimeIdentity !== this.#runtimeIdentity ||
      context.component.installationId !== this.#component.installationId ||
      context.component.release !== this.#component.release ||
      context.component.componentId !== this.#component.componentId
    )
      throw new Error("provider settings belong to another installed source");
  }

  #cancelRead(key: ReadKey) {
    this.#reads.get(key)?.abort();
    this.#reads.delete(key);
  }

  #storeDraft(providerId: string, draft: ProviderCredentialsDraft) {
    const drafts = new Map(this.#snapshot.drafts).set(providerId, draft);
    this.#snapshot = { ...this.#snapshot, drafts };
  }

  #setCommand(resource: string, value?: TrackedCommand) {
    const commands = new Map(this.#snapshot.commands);
    if (value) commands.set(resource, value);
    else commands.delete(resource);
    this.#snapshot = { ...this.#snapshot, commands };
  }

  #feedback(resource: string, value?: Feedback) {
    const feedback = new Map(this.#snapshot.feedback);
    if (value) feedback.set(resource, value);
    else feedback.delete(resource);
    this.#snapshot = { ...this.#snapshot, feedback };
  }

  #publish() {
    for (const listener of this.#listeners) listener();
  }
}

const readers: {
  [K in ReadKey]: (
    client: WorkbenchRuntime,
    signal: AbortSignal,
  ) => Promise<Results[K]>;
} = {
  providers: async (client, signal) =>
    client.providers.list({}, signal).autoPagingToArray(),
  models: readConfiguredModelCatalog,
  utility: (client, signal) => client.models.role({ role: "utility" }, signal),
  embedding: (client, signal) =>
    client.models.role({ role: "embedding" }, signal),
};
