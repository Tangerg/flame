import {
  useCallback,
  useState,
  useSyncExternalStore,
  type SetStateAction,
} from "react";
import type { ComponentRef } from "@flame/runtime-client/wire";

const localChanges = new EventTarget();

export interface KeptStateIssue<T = unknown> {
  kind: "read" | "write" | "clear" | "changed";
  original: T | undefined;
  retry(): void;
}

type Copy<T> = {
  value: T | undefined;
  // null means no saved value. undefined means the device refused the read.
  stored: string | null | undefined;
  pending?: { encoded: string | null; original: T | undefined };
};

const isStorageRefused = (error: unknown) =>
  error instanceof DOMException &&
  (error.name === "SecurityError" || error.name === "QuotaExceededError");

function read(key: string) {
  try {
    return localStorage.getItem(key);
  } catch (error) {
    if (!isStorageRefused(error)) throw error;
    return undefined;
  }
}

function decode(text: string | null): unknown {
  try {
    return text === null ? null : JSON.parse(text);
  } catch (error) {
    if (error instanceof SyntaxError) return null;
    throw error;
  }
}

interface KeptRecords<T> {
  get(id: string): { value: T | undefined; issue?: KeptStateIssue<T> };
  update(id: string, mutate: (current: T | undefined) => T | undefined): void;
}

class KeptStore<T> {
  readonly #observed = new Map<string, Copy<T>>();
  readonly #prefix: string;
  readonly #parse: (kept: unknown) => T | undefined;
  #records: KeptRecords<T>;

  constructor(prefix: string, parse: (kept: unknown) => T | undefined) {
    this.#prefix = prefix;
    this.#parse = parse;
    this.#records = this.#handOut();
  }

  // What a component reads must change its identity with its content, or React
  // keeps what was derived from the older content.
  #handOut(): KeptRecords<T> {
    return { get: (id) => this.#get(id), update: this.update };
  }

  records = () => this.#records;

  subscribe = (listener: () => void) => {
    const changed = () => {
      this.#records = this.#handOut();
      listener();
    };
    const external = (event: StorageEvent) => {
      if (event.key === null || this.#observed.has(event.key)) changed();
    };
    localChanges.addEventListener(this.#prefix, changed);
    window.addEventListener("storage", external);
    for (const [key, copy] of this.#observed) {
      if (copy.stored !== read(key)) {
        changed();
        break;
      }
    }
    return () => {
      localChanges.removeEventListener(this.#prefix, changed);
      window.removeEventListener("storage", external);
    };
  };

  #current(key: string): Copy<T> & { problem?: KeptStateIssue["kind"] } {
    const previous = this.#observed.get(key);
    const stored = read(key);
    if (previous?.pending && previous.pending.encoded !== stored) {
      if (stored === undefined || stored === (previous.stored ?? null)) {
        return {
          ...previous,
          problem: previous.pending.encoded === null ? "clear" : "write",
        };
      }
      if (previous.pending.encoded !== null) {
        return { ...previous, problem: "changed" };
      }
    }
    if (stored === undefined) {
      const copy = previous ?? { stored, value: undefined };
      this.#observed.set(key, copy);
      return { ...copy, problem: "read" };
    }
    if (previous?.stored === stored && previous.pending === undefined) {
      return previous;
    }
    const value =
      previous?.pending?.encoded === stored
        ? previous.value
        : this.#parse(decode(stored));
    const copy = { stored, value };
    this.#observed.set(key, copy);
    return copy;
  }

  #get(id: string) {
    const key = this.#prefix + id;
    const { value, pending, problem } = this.#current(key);
    const issue = problem && {
      kind: problem,
      original: pending ? pending.original : value,
      retry: () => this.#retry(key),
    };
    return { value, issue };
  }

  update: KeptRecords<T>["update"] = (id, mutate) => {
    const key = this.#prefix + id;
    // Never adopt an unread value as the baseline for an edit made against an empty field.
    const current = this.#observed.get(key) ?? this.#current(key);
    const value = mutate(current.value);
    if (Object.is(value, current.value)) return;
    this.#persist(key, current, value);
    localChanges.dispatchEvent(new Event(this.#prefix));
  };

  #retry(key: string) {
    const current = this.#current(key);
    if (current.problem === "write" || current.problem === "clear") {
      this.#persist(key, current, current.value);
    }
    localChanges.dispatchEvent(new Event(this.#prefix));
  }

  #persist(key: string, previous: Copy<T>, value: T | undefined) {
    const encoded = value === undefined ? null : JSON.stringify(value);
    const stored = read(key);
    if (
      stored !== undefined &&
      (stored === (previous.stored ?? null) || stored === encoded)
    ) {
      try {
        if (stored !== encoded) {
          if (encoded === null) {
            localStorage.removeItem(key);
          } else {
            localStorage.setItem(key, encoded);
          }
        }
        this.#observed.set(key, { stored: encoded, value });
        return;
      } catch (error) {
        if (!isStorageRefused(error)) throw error;
      }
    }
    const original = previous.pending
      ? previous.pending.original
      : previous.value;
    this.#observed.set(key, {
      stored: previous.stored,
      value,
      pending: { encoded, original },
    });
  }
}

/** A collection of independently saved values under an installation-specific prefix. */
export function useKeptRecords<T>(
  prefix: string,
  parse: (kept: unknown) => T | undefined,
) {
  const [store] = useState(() => new KeptStore(prefix, parse));
  return useSyncExternalStore(store.subscribe, store.records);
}

/** State kept on this device for the plugin installation. The view captures its key and parser on mount. */
export function useKeptState<T>(
  {
    component: { installationId, componentId },
  }: { component: Pick<ComponentRef, "installationId" | "componentId"> },
  name: string,
  parse: (kept: unknown) => T | undefined,
) {
  const { get, update } = useKeptRecords(
    ["flame.view", installationId, componentId, name].join("."),
    parse,
  );
  const { value, issue } = get("");
  const setValue = useCallback(
    (next: SetStateAction<T | undefined>) => {
      update(
        "",
        typeof next === "function"
          ? (next as (current: T | undefined) => T | undefined)
          : () => next,
      );
    },
    [update],
  );
  return [value, setValue, issue] as const;
}
