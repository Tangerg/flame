import { createContext, type RefObject } from "react";
import { type SendReadiness } from "@/features/composer/application/submitComposer";

export const ComposerCapabilities = createContext<{
  input?: RefObject<HTMLDivElement | null>;
  offerStarters: boolean;
  readiness: SendReadiness;
  waiting?: boolean;
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ offerStarters: false, readiness: "refused", acceptsImages: false, rejectsImages: false });
