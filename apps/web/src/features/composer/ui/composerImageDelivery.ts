import { createContext } from "react";

export const ComposerImageDelivery = createContext<{
  acceptsImages: boolean;
  rejectsImages: boolean;
  warningId?: string;
}>({ acceptsImages: false, rejectsImages: false });
