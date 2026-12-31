import type { RuntimeEndpointRejection } from "@/features/connection/application/runtimeEndpoint";
import type { MessageKey, Translate } from "@/lib/i18n/index";
export type {
  RuntimeEndpointChange,
  RuntimeEndpointRejection,
} from "@/features/connection/application/runtimeEndpoint";
export { useRuntime } from "@/features/connection/public/runtime";

const REJECTIONS: Record<RuntimeEndpointRejection, MessageKey> = {
  invalid_url: "connection.error.invalidUrl",
  unsupported_scheme: "connection.error.urlScheme",
  insecure_bearer: "connection.error.insecureBearer",
  storage_failed: "connection.error.storage",
  invalid_token: "connection.error.token",
  token_required: "connection.error.tokenRequired",
  trust_failed: "connection.error.trust",
};

export function endpointRejectionText(reason: RuntimeEndpointRejection, t: Translate): string {
  return t(REJECTIONS[reason]);
}
