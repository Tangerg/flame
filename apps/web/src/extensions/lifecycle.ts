import { defineExtensionPoint } from "@/extensions/contracts";
export const READY_HANDLER = defineExtensionPoint<() => void>({
  id: "flame.lifecycle.ready",
  keying: "multi",
});
