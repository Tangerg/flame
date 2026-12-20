import { createContext, useContext } from "react";
import type { FileSaveResult } from "@flame/component-sdk";
import type { DraftFile } from "@/features/agent/public/contentBlock";

export interface MessageSave {
  image(source: string): Promise<FileSaveResult>;
  attachment(content: DraftFile["content"]): Promise<FileSaveResult>;
}

export const MessageSaveContext = createContext<MessageSave | null>(null);
export function useMessageSave(): MessageSave {
  const save = useContext(MessageSaveContext);
  if (!save) throw new Error("message save context is missing");
  return save;
}
