import { type WireMethodName, type WireParams } from "@flame/runtime-client/methods";
import { validateMethodParams } from "@flame/runtime-client/validation";
import { RpcProtocolError } from "./errors";
import type { PreparedUpload } from "./transport";
import type { ContentDecision } from "@flame/runtime-client/wire";
import { parseJSON } from "@frame/sdk/json";

export function checkRequest<M extends WireMethodName>(method: M, value: unknown): WireParams<M> {
  const violations = validateMethodParams(method, value);
  if (violations.length > 0) throw new RpcProtocolError(`${method} params`, violations);
  return value as WireParams<M>;
}

// This projection reads routing metadata without re-encoding the feature's
// canonical source. Runtime alone admits the complete callable contract.
export const PLUGIN_COMPOSITIONS = ["collection", "selection", "decoration"] as const;
export type PluginComposition = (typeof PLUGIN_COMPOSITIONS)[number];

function isPluginComposition(value: unknown): value is PluginComposition {
  return (PLUGIN_COMPOSITIONS as readonly unknown[]).includes(value);
}

export function pluginContract(text: string) {
  const contract = parseJSON(text);
  if (
    contract === null ||
    typeof contract !== "object" ||
    !("methods" in contract) ||
    !Array.isArray(contract.methods) ||
    !("reference" in contract) ||
    typeof contract.reference !== "string" ||
    !("composition" in contract) ||
    !isPluginComposition(contract.composition) ||
    !("scope" in contract) ||
    typeof contract.scope !== "string"
  )
    throw new TypeError("Plugin call requires a callable contract");
  return {
    reference: contract.reference,
    composition: contract.composition,
    scope: contract.scope,
    methods: contract.methods as unknown[],
  };
}

export async function contentDigest(data: Uint8Array<ArrayBuffer>): Promise<string> {
  const digest = await crypto.subtle.digest("SHA-256", data);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, "0")).join("");
}

export function verifyUpload(
  upload: PreparedUpload,
  result: ContentDecision,
  id?: string,
): ContentDecision {
  const { receipt, value } = result;
  if (
    result.state !== "done" ||
    receipt.method !== "content.stage" ||
    receipt.key !== upload.key ||
    receipt.scope !== upload.scope ||
    !receipt.requestId ||
    value.purpose !== upload.purpose ||
    value.name !== upload.name ||
    !value.ref ||
    value.sha256 !== upload.sha256 ||
    value.bytes !== String(upload.data.byteLength)
  )
    throw new RpcProtocolError(
      "Content receipt",
      [{ path: "$", detail: "Receipt does not match the uploaded bytes" }],
      id,
    );
  return result;
}

export interface PluginMethodReference {
  contract: string;
  method: string;
}

export function pluginMethod(request: PluginMethodReference) {
  const contract = pluginContract(request.contract);
  const members = contract.methods.filter(
    (member: unknown): member is Record<string, unknown> =>
      member !== null &&
      typeof member === "object" &&
      "name" in member &&
      member.name === request.method,
  );
  const method = members[0];
  if (
    members.length !== 1 ||
    !method ||
    (method.kind !== "query" && method.kind !== "command") ||
    typeof method.target !== "string"
  ) {
    throw new TypeError("Plugin call requires one admitted query or command method");
  }
  return {
    kind: method.kind,
    description: typeof method.description === "string" ? method.description.trim() : "",
    target: method.target,
    delivery: Object.hasOwn(method, "stream") ? "plugins.stream" : "plugins.call",
  } as const;
}

// Frame's installation target scope: the method addresses the installation that
// provides it, so callers bind that installation as the target reference.
export const INSTALLATION_SCOPE = "installation";

export type PluginDeliveryMethod = "plugins.call" | "plugins.stream";

export function isPluginDeliveryMethod(method: string): method is PluginDeliveryMethod {
  return method === "plugins.call" || method === "plugins.stream";
}
