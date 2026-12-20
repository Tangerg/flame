import { CLIENT_VERSION, PRODUCT_SLUG } from "@/app/product";
import { type ClientCapabilities, type RequestMeta } from "@flame/runtime-client";
const CLIENT_CAPABILITIES: ClientCapabilities = {
  features: {
    multimodal: { enabled: true },
    childRuns: { enabled: true },
  },
  interruptTypes: ["approval", "question"],
};

export function runtimeRequestMeta(surface: "desktop" | "web"): RequestMeta {
  return {
    clientInfo: { name: `${PRODUCT_SLUG}-${surface}`, version: CLIENT_VERSION },
    clientCapabilities: CLIENT_CAPABILITIES,
  };
}
