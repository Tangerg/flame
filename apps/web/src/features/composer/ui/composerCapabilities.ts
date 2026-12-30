import { createContext, type RefObject } from "react";
import type { WordsUse } from "@/features/agent/public/hitl";
import type { SendReadiness } from "@/features/composer/application/submitComposer";

export const ComposerCapabilities = createContext<{
  input?: RefObject<HTMLDivElement | null>;
  offerStarters: boolean;
  readiness: SendReadiness;
  /** The work waits for an answer. */
  waiting?: boolean;
  /** What the words are for, when they answer what the work waits for. */
  wordsUse?: WordsUse;
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ offerStarters: false, readiness: "refused", acceptsImages: false, rejectsImages: false });
