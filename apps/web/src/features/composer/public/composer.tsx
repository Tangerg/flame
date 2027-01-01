import { createContext, useContext, type ReactNode } from "react";
import type { ComposerStatePort } from "@/features/composer/application/state";
export type {
  ComposerDraftRecovery,
  ComposerStatePort as ComposerAccess,
  MessageDraft,
} from "@/features/composer/application/state";
const ComposerContext = createContext<ComposerStatePort | null>(null);
export function ComposerProvider({
  value,
  children,
}: {
  value: ComposerStatePort;
  children: ReactNode;
}) {
  return <ComposerContext value={value}>{children}</ComposerContext>;
}
export function useOptionalComposer(): ComposerStatePort | null {
  return useContext(ComposerContext);
}
export function useComposer(): ComposerStatePort {
  const value = useOptionalComposer();
  if (!value) throw new Error("ComposerProvider is missing");
  return value;
}
