import type {
  NotificationEntry,
  NotificationLevel,
  OperationNotice,
} from "@/features/notifications/public/types";
import { createStore } from "zustand/vanilla";
import { ExactSequence } from "@/foundation/exactSequence";

const MAX_ENTRIES = 200;

export type NotifySource =
  | "agentMemory"
  | "composer"
  | "events"
  | "goal"
  | "mcp"
  | "project"
  | "render"
  | "session"
  | "setup"
  | "skills";

interface NotificationPresentation {
  level: NotificationLevel | "success";
  message: string;
  description?: string;
  lifetime?: "persistent";
  action?: { label: string; run(): void };
}

export class NotificationFeed {
  readonly #history = createStore(() => ({ log: [] as NotificationEntry[] }));
  readonly #ids = new ExactSequence();
  readonly #present: (message: NotificationPresentation) => void;
  readonly #operationScopes = new WeakSet<AbortSignal>();
  #active = true;

  constructor(present: (message: NotificationPresentation) => void) {
    this.#present = present;
  }

  readonly snapshot = (): readonly NotificationEntry[] => this.#history.getState().log;
  readonly subscribe = (listener: () => void): (() => void) => this.#history.subscribe(listener);

  record(
    input: Pick<NotificationEntry, "plugin" | "level" | "message" | "read"> & {
      description?: string;
    },
  ): NotificationEntry | undefined {
    const { description, message, ...entry } = input;
    return this.#append({
      ...entry,
      message: description ? `${message} — ${description}` : message,
    });
  }

  #append(input: Pick<NotificationEntry, "plugin" | "level" | "message" | "read" | "operation">) {
    if (!this.#active) return;
    const entry: NotificationEntry = {
      ...input,
      id: this.#ids.issue().toString(),
      timestamp: Date.now(),
    };
    this.#history.setState(({ log }) => ({
      log: [
        ...log
          .slice(0, Math.max(0, log.length - MAX_ENTRIES + 1))
          .filter((notice) => notice.operation?.pending),
        ...log.slice(-(MAX_ENTRIES - 1)),
        entry,
      ],
    }));
    return entry;
  }

  beginOperation(plugin: string, message: string, scope: AbortSignal) {
    if (!this.#active || scope.aborted) return;
    if (!this.#operationScopes.has(scope)) {
      this.#operationScopes.add(scope);
      scope.addEventListener(
        "abort",
        () => {
          if (this.#active) {
            this.#history.setState(({ log }) => ({
              log: log.filter((entry) => entry.operation?.scope !== scope),
            }));
          }
        },
        { once: true },
      );
    }
    const accepted = this.#append({
      plugin,
      message,
      level: "info",
      operation: { scope, pending: true },
    });
    return (
      result: { level: NotificationLevel; message: string } & Pick<
        OperationNotice,
        "detail" | "action"
      >,
    ) => {
      if (!this.#active || scope.aborted) return;
      const { level, message, detail, action } = result;
      this.#history.setState(({ log }) => ({
        log: log.map((entry) =>
          entry.id === accepted?.id && entry.operation?.pending
            ? { ...entry, level, message, operation: { scope, pending: false, detail, action } }
            : entry,
        ),
      }));
    };
  }

  notify(
    level: NotificationLevel,
    message: string,
    options?: { description?: string; source?: string },
  ): void {
    if (!this.#active) return;
    this.record({
      plugin: options?.source ?? "app",
      level,
      message,
      description: options?.description,
    });
    this.show({ level, message, description: options?.description });
  }

  readonly show = (message: NotificationPresentation): void => {
    if (!this.#active) return;
    const action = message.action;
    this.#present({
      ...message,
      action: action && {
        label: action.label,
        run: () => {
          if (this.#active) action.run();
        },
      },
    });
  };

  readonly markRead = (id: string): void => {
    if (!this.#active) return;
    this.#history.setState(({ log }) => ({
      log: log.map((entry) =>
        entry.id === id && !entry.operation?.pending ? { ...entry, read: true } : entry,
      ),
    }));
  };

  readonly clearAll = (): void => {
    if (this.#active)
      this.#history.setState(({ log }) => ({
        log: log.filter((entry) => entry.operation?.pending),
      }));
  };

  dispose(): void {
    this.#active = false;
  }
}
