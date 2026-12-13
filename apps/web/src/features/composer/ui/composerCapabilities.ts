import { createContext } from "react";

export const ComposerCapabilities = createContext<{
  offerStarters: boolean;
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ offerStarters: false, acceptsImages: false, rejectsImages: false });
