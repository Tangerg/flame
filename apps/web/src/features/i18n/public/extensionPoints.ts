import type { LocaleSpec } from "./types";
import { defineExtensionPoint } from "@/extensions/contracts";
export const LOCALE = defineExtensionPoint<LocaleSpec>({
  id: "flame.locale",
  keying: "single",
});
