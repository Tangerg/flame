import { createContext, type RefObject } from "react";

export const ComposerCapabilities = createContext<{
  surface?: RefObject<HTMLDivElement | null>;
  input?: RefObject<HTMLDivElement | null>;
  offerStarters: boolean;
  agentCanSend: boolean;
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ offerStarters: false, agentCanSend: false, acceptsImages: false, rejectsImages: false });
