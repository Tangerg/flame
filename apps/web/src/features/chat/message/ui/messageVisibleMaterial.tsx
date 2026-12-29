import {
  createContext,
  type ReactNode,
  use,
  useLayoutEffect,
  useMemo,
  useState,
  useSyncExternalStore,
} from "react";
import type { MessageActionMaterialization } from "@/features/chat/message-actions/public/messageActions";

/** Whether every text of a message is on the page in full. */
export class MessageVisibleMaterialOwner {
  readonly #shown = new Map<symbol, boolean>();
  readonly #listeners = new Set<() => void>();

  observe(text: symbol, shown: boolean): void {
    this.#change(() => this.#shown.set(text, shown));
  }

  retire(text: symbol): void {
    this.#change(() => this.#shown.delete(text));
  }

  readonly allShown = (): boolean => this.#shown.values().every(Boolean);

  readonly subscribe = (listener: () => void): (() => void) => {
    this.#listeners.add(listener);
    return () => this.#listeners.delete(listener);
  };

  #change(apply: () => void): void {
    const before = this.allShown();
    apply();
    if (before !== this.allShown()) {
      for (const listener of this.#listeners) {
        listener();
      }
    }
  }
}

interface MessageVisibleMaterialContextValue {
  owner: MessageVisibleMaterialOwner;
  source: MessageActionMaterialization;
}

const MessageVisibleMaterialContext = createContext<MessageVisibleMaterialContextValue | null>(
  null,
);

export function MessageVisibleMaterialProvider({
  owner,
  source,
  children,
}: MessageVisibleMaterialContextValue & { children: ReactNode }) {
  const material = useMemo(() => ({ owner, source }), [owner, source]);
  return (
    <MessageVisibleMaterialContext.Provider value={material}>
      {children}
    </MessageVisibleMaterialContext.Provider>
  );
}

export function useVisibleActionMaterialization(
  owner: MessageVisibleMaterialOwner,
  source: MessageActionMaterialization,
): MessageActionMaterialization {
  const shown = useSyncExternalStore(owner.subscribe, owner.allShown);
  return shown ? source : "active";
}

export function useVisibleTextMaterial(shown: boolean): void {
  const material = use(MessageVisibleMaterialContext);
  const [text] = useState(() => Symbol("visible-text-material"));
  const owner = material?.owner;
  // What is shown while the message is being written says nothing about its last words.
  const complete = shown && material?.source === "settled";

  useLayoutEffect(() => owner?.observe(text, complete), [owner, complete, text]);
  useLayoutEffect(() => () => owner?.retire(text), [owner, text]);
}
