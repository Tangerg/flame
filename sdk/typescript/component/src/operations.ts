import { canonicalJSON } from "@frame/sdk/json";
import {
  pluginContract,
  pluginMethod,
  type SessionRuntime,
  type MutationPromise,
  type PluginRecoveryResolution,
} from "@flame/runtime-client";
import type { Source, PluginOutput, Target } from "@flame/runtime-client/wire";

function output<R>(reply: PluginOutput): R {
  return reply.output as R;
}

export interface ComponentLifetime {
  readonly signal: AbortSignal;
  /**
   * Admission happens synchronously and preserves the original command's retry identity.
   */
  track<P extends Promise<unknown>>(operation: (signal: AbortSignal) => P): P;
}

export type OperationContext = ComponentLifetime & {
  readonly runtime: { readonly plugins?: SessionRuntime["plugins"] };
  readonly binding?: Readonly<Source>;
};

type BoundCommand<K extends string, O> = {
  readonly method: K;
  readonly idempotencyKey: string;
} & (
  | { readonly state: "active" }
  | {
      readonly state: "recoverable";
      recover(signal?: AbortSignal): Promise<O>;
      retire(signal?: AbortSignal): Promise<void>;
    }
);

// The typed output must retain the reservation used by an uncertain delivery.
function mapMutation<R>(
  source: MutationPromise<PluginOutput>,
  context: OperationContext,
): MutationPromise<R> {
  const mapped = Object.defineProperties(source.then(output<R>), {
    idempotencyKey: { enumerable: true, value: source.idempotencyKey },
    retry: {
      enumerable: true,
      value: (options?: { signal?: AbortSignal }) => {
        context.signal.throwIfAborted();
        return context.track(() =>
          mapMutation<R>(
            source.retry({
              signal: options?.signal
                ? AbortSignal.any([context.signal, options.signal])
                : context.signal,
            }),
            context,
          ),
        );
      },
    },
  }) as MutationPromise<R>;
  return mapped;
}

export function bindOperations<
  Inputs,
  Outputs extends { [K in keyof Inputs]: unknown },
  Chunks extends { [K in keyof Inputs]?: unknown } = {},
>(context: OperationContext, contract: string, target: Target) {
  if (!context.binding || !context.runtime.plugins) {
    throw new Error("component has no declared callable contribution");
  }
  const binding = structuredClone(context.binding);
  if (pluginContract(contract).reference !== binding.contract) {
    throw new Error(
      "component contract differs from its declared contribution",
    );
  }
  const captured = structuredClone(target);
  const journal = context.runtime.plugins;
  function route<K extends keyof Inputs & string>(
    method: K,
    kind: "query" | "command",
    delivery: ReturnType<typeof pluginMethod>["delivery"],
  ) {
    context.signal.throwIfAborted();
    const descriptor = pluginMethod({ contract, method });
    if (
      descriptor.delivery !== delivery ||
      descriptor.kind !== kind ||
      descriptor.target !== captured.scope
    ) {
      throw new Error(
        "plugin operation differs from its required contract or target",
      );
    }
    return {
      source: binding,
      operation: method,
      target: captured,
    };
  }
  function request<K extends keyof Inputs & string>(
    method: K,
    input: Inputs[K],
    kind: "query" | "command",
    delivery: ReturnType<typeof pluginMethod>["delivery"],
  ) {
    return {
      ...route(method, kind, delivery),
      input,
    };
  }
  function commands<K extends keyof Inputs & string>(
    ...methods: readonly K[]
  ): { [M in K]: BoundCommand<M, Outputs[M]> }[K][] {
    context.signal.throwIfAborted();
    return journal
      .commands()
      .flatMap<BoundCommand<K, Outputs[K]>>((command) => {
        const original = command.binding;
        const method = methods.find((method) => method === original.operation);
        if (
          method === undefined ||
          canonicalJSON(original.source) !== canonicalJSON(binding) ||
          original.target.scope !== captured.scope ||
          original.target.reference !== captured.reference
        ) {
          return [];
        }
        const identity = { method, idempotencyKey: command.idempotencyKey };
        if (command.state === "active") {
          return [{ ...identity, state: "active" }];
        }
        return [
          {
            ...identity,
            state: "recoverable",
            retire: (signal = context.signal) => {
              context.signal.throwIfAborted();
              return context.track(() =>
                command.retire(AbortSignal.any([context.signal, signal])),
              );
            },
            recover: (signal = context.signal) => {
              context.signal.throwIfAborted();
              return context.track(() =>
                command.recover(
                  (value) => value as Outputs[K],
                  AbortSignal.any([context.signal, signal]),
                ),
              );
            },
          },
        ];
      }) as { [M in K]: BoundCommand<M, Outputs[M]> }[K][];
  }
  return {
    commands,
    commandsVersion: journal.commandsVersion,
    subscribeCommands: journal.subscribeCommands,
    observeRecovery: <K extends keyof Inputs & string>(
      method: K,
      idempotencyKey: string,
      listener: (resolution: PluginRecoveryResolution<Outputs[K]>) => void,
      signal: AbortSignal = context.signal,
    ) =>
      journal.observeRecovery(
        idempotencyKey,
        route(method, "command", "plugins.call"),
        (resolution) =>
          listener(resolution as PluginRecoveryResolution<Outputs[K]>),
        AbortSignal.any([context.signal, signal]),
      ),
    authoring: (name: string) => {
      const intent = `${name}/${binding.installationId}`;
      const originalCommand = () => {
        context.signal.throwIfAborted();
        const original = journal
          .commands()
          .find((command) => command.matchesIntent(intent));
        if (!original) return;
        const identity = {
          method: original.binding.operation,
          idempotencyKey: original.idempotencyKey,
        };
        if (original.state === "active") {
          return { ...identity, state: "active" } as const;
        }
        return {
          ...identity,
          state: "recoverable",
          recover: () =>
            context.track((signal) =>
              original.recover(
                (value) => value as Outputs[keyof Inputs],
                signal,
              ),
            ),
        } as const;
      };
      return {
        originalCommand,
        commandsVersion: journal.commandsVersion,
        subscribeCommands: journal.subscribeCommands,
        submit<K extends keyof Inputs & string>(
          method: K,
          input: Inputs[K],
        ): Promise<Outputs[K]> | undefined {
          if (originalCommand()) return;
          const invocation = request(method, input, "command", "plugins.call");
          const { operation, input: payload, ...binding } = invocation;
          return context.track((signal) =>
            journal.command(
              intent,
              { operation, input: payload },
              async () => binding,
              (value) => value as Outputs[K],
              signal,
            ),
          );
        },
      };
    },
    queryStream: <K extends keyof Inputs & keyof Chunks & string>(
      method: K,
      input: Inputs[K],
      consume: (chunk: Chunks[K], signal: AbortSignal) => void | Promise<void>,
      signal: AbortSignal = context.signal,
    ): Promise<Outputs[K]> =>
      context.track(() =>
        journal.queryStream(
          request(method, input, "query", "plugins.stream"),
          (chunk, signal) => consume(chunk as Chunks[K], signal),
          (value) => value as Outputs[K],
          AbortSignal.any([context.signal, signal]),
        ),
      ),
    stream: <K extends keyof Inputs & keyof Chunks & string>(
      intent: string,
      method: K,
      input: Inputs[K],
      consume: (chunk: Chunks[K], signal: AbortSignal) => void | Promise<void>,
      signal: AbortSignal = context.signal,
    ): Promise<Outputs[K]> => {
      const invocation = request(method, input, "command", "plugins.stream");
      const { operation, input: payload, ...binding } = invocation;
      return context.track(() =>
        journal.stream(
          intent,
          { operation, input: payload },
          async () => binding,
          (chunk, signal) => consume(chunk as Chunks[K], signal),
          (value) => value as Outputs[K],
          AbortSignal.any([context.signal, signal]),
        ),
      );
    },
    query: async <K extends keyof Inputs & string>(
      method: K,
      input: Inputs[K],
      signal: AbortSignal = context.signal,
    ): Promise<Outputs[K]> =>
      context.track<Promise<Outputs[K]>>(() =>
        journal
          .call(request(method, input, "query", "plugins.call"), {
            signal: AbortSignal.any([context.signal, signal]),
          })
          .then(output<Outputs[K]>),
      ),
    command: <K extends keyof Inputs & string>(
      method: K,
      input: Inputs[K],
    ): MutationPromise<Outputs[K]> =>
      context.track(() => {
        const mutation = journal.invoke(
          request(method, input, "command", "plugins.call"),
          { signal: context.signal },
        );
        return mapMutation<Outputs[K]>(mutation, context);
      }),
  };
}
