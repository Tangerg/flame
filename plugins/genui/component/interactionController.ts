import type {
  SessionComponentContext,
  InteractionSubmission,
} from "@flame/component-sdk";
import { type PluginCommand } from "@flame/runtime-client";
import {
  captureJSONInput,
  isJSONObject,
  prettyJSON,
  stringifyJSON,
} from "@frame/sdk/json";
import type { InvocationTarget } from "@flame/runtime-client/wire";
import type { ActionPayload, SurfaceModel } from "@a2ui/web_core";
import { operationResultPath } from "../contracts/surfaceData";
import { BUILTIN_ACTIONS } from "../contracts/policy";
import { limits, validateContentCapacity } from "../contracts/capacity";
import type { Operation } from "../contracts/operations";
import { recordedOperations } from "./recordedOperations";

type ReviewContent =
  | { binding: InvocationTarget; input: string }
  | { message: string; input: string };
type Review = ReviewContent & {
  approve(): void;
  cancel(): void;
};
type RecoveryView = { label: string; key: string };
type FollowupRecovery = RecoveryView & {
  recover(): Promise<void>;
};

type ForegroundView =
  | { status: "idle" }
  | { status: "running" }
  | { status: "review"; review: Review }
  | { status: "failed"; error: unknown }
  | { status: "complete" };

type Foreground =
  | ForegroundView
  | { status: "followupUnconfirmed"; recovery: FollowupRecovery };
type Outcome = "idle" | "complete";
type InteractionView = Readonly<
  ForegroundView | { status: "unknown"; recoveries: readonly RecoveryView[] }
>;

const initializing = { status: "running" } as const;

class UnconfirmedFollowup extends Error {
  constructor(
    readonly recovery: FollowupRecovery,
    cause?: unknown,
  ) {
    super("genui: recover the original action before continuing", { cause });
  }
}

class CanceledReview extends Error {}

export class InteractionController {
  readonly #context: SessionComponentContext;
  readonly #lifetime = new AbortController();
  readonly #signal: AbortSignal;
  #operations?: Map<string, Operation>;
  readonly #surface: SurfaceModel;
  readonly #listeners = new Set<() => void>();
  #foreground: Foreground = initializing;
  #view: InteractionView = initializing;
  #commandIntents = new Map<string, string>();
  constructor(
    context: SessionComponentContext,
    surface: SurfaceModel,
    ids: ReadonlySet<string>,
  ) {
    this.#context = context;
    this.#surface = surface;
    this.#signal = AbortSignal.any([this.#lifetime.signal, context.signal]);
    const events = surface.onAction.subscribe((action) => {
      if (action.name !== BUILTIN_ACTIONS.resetDraft)
        return this.#execute(action);
    });
    this.#signal.addEventListener("abort", () => events.unsubscribe(), {
      once: true,
    });
    if (ids.size) void this.#initialize(ids);
    else {
      this.#operations = new Map();
      this.#publish({ status: "idle" });
    }
  }

  readonly snapshot = (): InteractionView => this.#view;
  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => {
      this.#listeners.delete(listener);
    };
  };

  sourceOf(path: string) {
    if (!this.#operations) return;
    return [...this.#operations.values()].find(({ id }) =>
      path.startsWith(operationResultPath(id) + "/"),
    )?.binding;
  }

  get blocked(): boolean {
    return (
      !this.#operations ||
      this.#signal.aborted ||
      this.#view.status === "running" ||
      this.#view.status === "review" ||
      this.#view.status === "unknown"
    );
  }

  #publish(view: Foreground): void {
    this.#foreground = view;
    this.#project();
  }

  #project = (): void => {
    if (this.#signal.aborted) return;
    const foreground = this.#foreground;
    let view: InteractionView;
    if (foreground.status === "followupUnconfirmed") {
      const { label, key } = foreground.recovery;
      view = { status: "unknown", recoveries: [{ label, key }] };
    } else if (
      foreground.status === "running" ||
      foreground.status === "review"
    ) {
      view = foreground;
    } else {
      view = foreground;
      try {
        const originals = this.#commands();
        if (originals.some(({ command }) => command.state === "active")) {
          view = { status: "running" };
        } else if (originals.length) {
          view = {
            status: "unknown",
            recoveries: originals.map(({ id, command }) => ({
              label: id,
              key: command.idempotencyKey,
            })),
          };
        }
      } catch (error) {
        view = { status: "failed", error };
      }
    }
    this.#view = view;
    for (const listener of this.#listeners) listener();
  };

  dispose() {
    this.#lifetime.abort();
  }

  async #initialize(ids: ReadonlySet<string>): Promise<void> {
    const signal = this.#signal;
    try {
      const operations = await this.#context.track(() =>
        recordedOperations(this.#context, ids, signal),
      );
      const commands = [...operations.values()].filter(
        ({ kind }) => kind === "command",
      );
      const intents = await Promise.all(
        commands.map(async ({ id }) => [id, await this.#intent(id)] as const),
      );
      if (signal.aborted) return;
      this.#operations = operations;
      this.#commandIntents = new Map(intents);
      if (intents.length) {
        const unsubscribe = this.#context.runtime.plugins.subscribeCommands(
          this.#project,
        );
        signal.addEventListener("abort", unsubscribe, { once: true });
      }
      this.#publish({ status: "idle" });
    } catch (error) {
      if (!signal.aborted) this.#publish({ status: "failed", error });
    }
  }

  #commands(): { id: string; command: PluginCommand }[] {
    if (!this.#commandIntents.size) return [];
    return this.#context.runtime.plugins.commands().flatMap((command) => {
      for (const [id, intent] of this.#commandIntents)
        if (command.matchesIntent(intent)) return [{ id, command }];
      return [];
    });
  }

  async #execute({ name, surfaceId, context }: ActionPayload): Promise<void> {
    if (this.blocked) return;
    await this.#guard(async () => {
      if (surfaceId !== this.#surface.id)
        throw new Error("genui: action belongs to another surface");
      validateContentCapacity(context);
      if (name !== BUILTIN_ACTIONS.followup) {
        // Snapshot the input before confirmation without stripping Frame's exact numbers.
        const input = captureJSONInput(context);
        if (!isJSONObject(input))
          throw new Error("genui: an operation requires an input object");
        return this.#operation(name, input);
      }
      if (!this.#context.interaction?.source.blockId)
        throw new Error(
          "genui: original conversation interaction is unavailable",
        );
      const { message, payload } = context;
      if (
        typeof message !== "string" ||
        !message.trim() ||
        payload === undefined
      )
        throw new Error(
          "genui: followup requires explicit message and payload",
        );
      const payloadJSON = stringifyJSON(payload);
      if (
        new TextEncoder().encode(message + payloadJSON).byteLength >
        limits.followupBytes
      )
        throw new Error("genui: followup exceeds model context capacity");
      // A query response can contain fields the user never saw. Review the
      // actual next-turn message before any installed data leaves this block.
      if (this.#operations?.size)
        await this.#review({ message, input: payloadJSON });
      await this.#followup(
        await this.#context.interaction.submit({
          action: message,
          payloadJSON,
        }),
        name,
      );
      return "complete";
    });
  }

  async #guard(run: () => Promise<Outcome>): Promise<void> {
    this.#publish({ status: "running" });
    try {
      this.#signal.throwIfAborted();
      this.#publish({ status: await run() });
    } catch (error) {
      if (this.#signal.aborted) return;
      if (error instanceof UnconfirmedFollowup)
        this.#publish({
          status: "followupUnconfirmed",
          recovery: error.recovery,
        });
      else if (error instanceof CanceledReview)
        this.#publish({ status: "idle" });
      else this.#publish({ status: "failed", error });
    }
  }

  async recover(key: string): Promise<void> {
    const view = this.#view;
    if (view.status !== "unknown") return;
    if (!view.recoveries.some((entry) => entry.key === key)) return;
    const foreground = this.#foreground;
    await this.#guard(async () => {
      if (foreground.status === "followupUnconfirmed") {
        await foreground.recovery.recover();
        return "complete";
      }
      const original = this.#commands().find(
        ({ command }) => command.idempotencyKey === key,
      );
      if (original?.command.state !== "recoverable") return "idle";
      const { id, command } = original;
      return this.#observeOperation(id, () =>
        this.#context.track(() =>
          command.recover((value) => value, this.#signal),
        ),
      );
    });
  }

  async #followup(result: InteractionSubmission, label: string): Promise<void> {
    this.#signal.throwIfAborted();
    if (result.status === "unknown") {
      const recovery: FollowupRecovery = {
        label,
        key: result.idempotencyKey,
        recover: async () => {
          let settled: InteractionSubmission;
          try {
            settled = await result.recover();
          } catch (cause) {
            throw new UnconfirmedFollowup(recovery, cause);
          }
          await this.#followup(settled, label);
        },
      };
      throw new UnconfirmedFollowup(recovery);
    }
    if (result.status === "retired")
      throw new Error("genui: the original conversation input was retired");
  }

  async #intent(id: string): Promise<string> {
    const { message, interaction } = this.#context;
    const blockId = interaction?.source.blockId;
    if (!message?.runId || !blockId)
      throw new Error("genui: an action requires its original block");
    const identity = stringifyJSON([
      "flame.genui",
      message.sessionId,
      message.historyId,
      message.runId,
      message.itemId,
      blockId,
      id,
    ]);
    const digest = await crypto.subtle.digest(
      "SHA-256",
      new TextEncoder().encode(identity),
    );
    return (
      "genui:" +
      Array.from(new Uint8Array(digest), (byte) =>
        byte.toString(16).padStart(2, "0"),
      ).join("")
    );
  }

  async #review(content: ReviewContent): Promise<void> {
    const approved = await new Promise<boolean>((resolve) => {
      const abort = () => resolve(false);
      this.#signal.addEventListener("abort", abort, { once: true });
      const decide = (approved: boolean) => {
        this.#signal.removeEventListener("abort", abort);
        resolve(approved);
      };
      this.#publish({
        status: "review",
        review: {
          ...content,
          approve: () => decide(true),
          cancel: () => decide(false),
        },
      });
    });
    this.#signal.throwIfAborted();
    if (!approved) throw new CanceledReview();
    this.#publish({ status: "running" });
  }

  async #operation(
    id: string,
    input: Record<string, unknown>,
  ): Promise<Outcome> {
    this.#signal.throwIfAborted();
    const signal = this.#signal;
    const method = this.#operations?.get(id);
    if (!method) throw new Error("genui: unknown action");
    const route = method.binding;
    const streaming = method.delivery === "stream";
    if (method.kind === "command") {
      const intent = this.#commandIntents.get(id);
      if (intent === undefined)
        throw new Error("genui: the captured command intent is unavailable");
      await this.#review({ binding: route, input: prettyJSON(input) });
      if (this.#commands().length) return "idle";
      const { operation, ...binding } = route;
      const command = { operation, input };
      return this.#observeOperation(id, (consume) =>
        this.#context.track(() =>
          streaming
            ? this.#context.runtime.plugins.stream(
                intent,
                command,
                async () => binding,
                consume,
                (value) => value,
                signal,
              )
            : this.#context.runtime.plugins.command(
                intent,
                command,
                async () => binding,
                (value) => value,
                signal,
              ),
        ),
      );
    }
    return this.#observeOperation(id, (consume) =>
      this.#context.track(async () => {
        if (streaming)
          return this.#context.runtime.plugins.queryStream(
            { ...route, input },
            consume,
            (value) => value,
            signal,
          );
        const reply = await this.#context.runtime.plugins.call(
          { ...route, input },
          { signal },
        );
        return reply.output;
      }),
    );
  }

  async #observeOperation(
    id: string,
    attempt: (consume: (chunk: unknown) => void) => Promise<unknown>,
  ): Promise<Outcome> {
    const signal = this.#signal;
    const path = operationResultPath(id);
    const model = this.#surface.dataModel;
    model.set(path, { status: "loading" });
    try {
      const data = await attempt((chunk) => {
        signal.throwIfAborted();
        model.set(path, { status: "loading", chunk });
      });
      signal.throwIfAborted();
      model.set(path, { status: "success", data });
      return "complete";
    } catch (cause) {
      signal.throwIfAborted();
      if (
        this.#commandIntents.has(id) &&
        this.#commands().some((entry) => entry.id === id)
      ) {
        model.delete(path);
        return "idle";
      }
      model.set(path, {
        status: "error",
        error: cause instanceof Error ? cause.message : String(cause),
      });
      throw cause;
    }
  }
}
