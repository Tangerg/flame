import { createContext, type RefObject } from "react";

export const ComposerCapabilities = createContext<{
  input?: RefObject<HTMLDivElement | null>;
  offerStarters: boolean;
  agentCanSend: boolean;
  waiting?: boolean;
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ offerStarters: false, agentCanSend: false, acceptsImages: false, rejectsImages: false });
