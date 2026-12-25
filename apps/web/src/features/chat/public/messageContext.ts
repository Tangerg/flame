import { type Message } from "@/features/agent/public/sessionView";
import { createContext, use, type RefObject } from "react";

interface MessageContextValue {
  sessionId: string;
  message: Message;
  runActive: boolean;
  /** Opens the message for changes, in its own place. */
  edit(): void;
  /** Gets the focus back when they are given up. */
  editButton: RefObject<HTMLButtonElement | null>;
}

export const MessageContext = createContext<MessageContextValue | null>(null);

export function useMessageContext(): MessageContextValue {
  const ctx = use(MessageContext);
  if (!ctx) throw new Error("useMessageContext() must be called inside a MessageBlock");
  return ctx;
}

export function useCurrentMessage(): Message {
  return useMessageContext().message;
}

export function useCurrentMessageSessionId(): string {
  return useMessageContext().sessionId;
}
