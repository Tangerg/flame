import { canonicalJSON, cloneJSON } from "@frame/sdk/json";
import {
  WIRE_METHOD_POLICY,
  wireMethodRequiresIdempotency,
  type WireMethodName,
  type WireMutationMethodName,
} from "@flame/runtime-client/methods";
import { z } from "zod";
import type {
  CallPluginRequest,
  Confirmation,
  InvocationTarget,
  HistoryProposal,
  RestorePreview,
} from "@flame/runtime-client/wire";
import { checkRequest } from "./request";
import { validateWire } from "./generated/wire.validate.generated";
import { MutationJournalError } from "./mutationJournalErrors";
import { isIdempotencyKey } from "./idempotencyKey";

const FINGERPRINT_FIELD_SEPARATOR = "\u0000";

export const MAX_IDENTITY_LENGTH = 255;

const FINGERPRINT_HEX_LENGTH = 32;

const FINGERPRINT_PATTERN = new RegExp(`^[0-9a-f]{${FINGERPRINT_HEX_LENGTH}}$`);

export const CREATE_TASK_WORKTREE = "tasks.create";
export const APPLY_WORKTREE_HANDOFF = "tasks.handoff";
export const RELEASE_TASK_WORKTREE = "tasks.release";

export type JournalMethod = WireMethodName | "content.stage";

export type RuntimeCommandMethod = {
  [M in WireMutationMethodName]: (typeof WIRE_METHOD_POLICY)[M]["idempotency"] extends "ownerRun"
    ? never
    : M;
}[WireMutationMethodName];

export interface MutationKey {
  readonly namespace: string;
  readonly idempotencyKey: string;
}

export interface PendingRuntimeCommand extends MutationKey {
  readonly method: RuntimeCommandMethod;
}

function isRuntimeCommandMethod(value: unknown): value is RuntimeCommandMethod {
  if (typeof value !== "string" || !Object.hasOwn(WIRE_METHOD_POLICY, value)) return false;
  const method = value as WireMethodName;
  return (
    wireMethodRequiresIdempotency(method) && WIRE_METHOD_POLICY[method].idempotency !== "ownerRun"
  );
}

function commandParams<M extends WireMethodName>(method: M) {
  return z.custom<ReturnType<typeof checkRequest<M>>>((value) => {
    try {
      checkRequest(method, value);
      return true;
    } catch {
      return false;
    }
  });
}

const runCommand = z.discriminatedUnion("operation", [
  z.strictObject({ operation: z.literal("start"), params: commandParams("runs.start") }),
  z.strictObject({ operation: z.literal("respond"), params: commandParams("runs.respond") }),
  z.strictObject({ operation: z.literal("steer"), params: commandParams("runs.steer") }),
]);

export type RunCommand = z.infer<typeof runCommand>;

const worktreeCommand = z.discriminatedUnion("method", [
  z.strictObject({
    method: z.literal(CREATE_TASK_WORKTREE),
    params: commandParams(CREATE_TASK_WORKTREE),
  }),
  z.strictObject({
    method: z.literal(APPLY_WORKTREE_HANDOFF),
    params: commandParams(APPLY_WORKTREE_HANDOFF),
  }),
  z.strictObject({
    method: z.literal(RELEASE_TASK_WORKTREE),
    params: commandParams(RELEASE_TASK_WORKTREE),
  }),
]);

export type WorktreeCommand = z.infer<typeof worktreeCommand>;

const boundedText = z.string().min(1).max(MAX_IDENTITY_LENGTH);

const digest = z.string().regex(FINGERPRINT_PATTERN);

const originalSession = z.strictObject({ sessionId: boundedText, historyId: boundedText });
const reviewIntent = z.discriminatedUnion("kind", [
  originalSession.extend({
    kind: z.enum(["fork", "rollback"]),
    boundary: z.strictObject({
      position: z.enum(["beginning", "latest", "before", "through"]),
      runId: boundedText.optional(),
    }),
    scope: z.enum(["files", "history", "historyAndFiles"]).optional(),
    newTask: z.boolean(),
    destination: digest.optional(),
    workspaceId: boundedText.optional(),
    handoff: z.boolean(),
  }),
  z.strictObject({
    kind: z.literal("restore"),
    mode: z.enum(["create", "replace"]),
    existing: originalSession.optional(),
    sessionId: boundedText,
    workspaceId: boundedText,
    sha256: boundedText,
  }),
]);
export type ReviewIntent = z.infer<typeof reviewIntent>;

// Preview ids rotate. Only the original command stores its confirmation.
// The target includes the destination but never persists a user-supplied title.
export function historyIntent(proposal: HistoryProposal, handoff = false): ReviewIntent {
  const { kind, sessionId, historyId, boundary, scope, destination, newTask } = proposal;
  return reviewIntent.parse({
    kind,
    sessionId,
    historyId,
    boundary,
    newTask: newTask === true,
    handoff,
    ...(scope ? { scope } : {}),
    ...(destination
      ? {
          destination: fingerprint(canonicalJSON(destination)),
          ...(destination.workspaceId ? { workspaceId: destination.workspaceId } : {}),
        }
      : {}),
  });
}

export function restoreIntent({
  sessionId,
  workspaceId,
  sha256,
  mode,
  existing,
}: RestorePreview): ReviewIntent {
  return reviewIntent.parse({
    kind: "restore",
    sessionId,
    workspaceId,
    sha256,
    mode,
    ...(existing ? { existing } : {}),
  });
}

const journalCommand = z.discriminatedUnion("kind", [
  z.strictObject({ kind: z.literal("upload") }),
  z.strictObject({ kind: z.literal("run"), request: runCommand }),
  z.strictObject({ kind: z.literal("worktree"), request: worktreeCommand }),
  z.strictObject({
    kind: z.literal("history"),
    intent: reviewIntent,
    request: z.strictObject({
      method: z.enum(["history.restore", "history.fork", "history.rollback"]),
      params: z.custom<Confirmation>((value) => validateWire("Confirmation", value).length === 0),
    }),
  }),
  z.strictObject({
    kind: z.literal("plugin"),
    intentFingerprint: digest.nullable(),
    method: z.enum(["plugins.call", "plugins.stream"]),
    binding: z.custom<InvocationTarget>(
      (value) => validateWire("InvocationTarget", value).length === 0,
    ),
  }),
  z.strictObject({
    kind: z.literal("method"),
    method: z.custom<RuntimeCommandMethod>(isRuntimeCommandMethod),
  }),
]);

type JournalCommand = z.infer<typeof journalCommand>;

const entrySchema = z.strictObject({
  delivery: z.enum(["reserved", "dispatched"]),
  salt: boundedText,
  namespace: boundedText,
  fingerprint: digest,
  idempotencyKey: z.custom<string>(isIdempotencyKey),
  createdAt: z.number(),
  expiresAt: z.number(),
  command: journalCommand,
});

export type JournalEntry = z.infer<typeof entrySchema>;

export type PluginCommandInput = Pick<CallPluginRequest, "operation" | "input">;

export type PluginCommandBinding = Omit<InvocationTarget, "operation">;

export interface CapturedPluginCommand {
  identity: DurableMutationIdentity;
  request: CallPluginRequest;
}

export type DurableMutationIdentity = Readonly<Omit<JournalEntry, "delivery">>;

export function mutationIdentity(entry: JournalEntry): DurableMutationIdentity {
  const { delivery: _, ...identity } = entry;
  return identity;
}

export function commandMethod(command: JournalCommand): JournalMethod {
  switch (command.kind) {
    case "upload":
      return "content.stage";
    case "run":
      return `runs.${command.request.operation}`;
    case "plugin":
      return command.method;
    case "history":
    case "worktree":
      return command.request.method;
    case "method":
      return command.method;
  }
}

export function runtimeCommandMethod(command: JournalCommand): RuntimeCommandMethod | undefined {
  switch (command.kind) {
    case "method":
      return command.method;
    case "history":
    case "worktree":
      return command.request.method;
    default:
      return undefined;
  }
}

export function validText(value: unknown, maximum: number): value is string {
  return typeof value === "string" && value.length > 0 && value.length <= maximum;
}

export function decodeJournalEntry(value: unknown): JournalEntry | undefined {
  const admission = entrySchema.safeParse(value);
  if (!admission.success) return undefined;
  const entry = admission.data;
  if (entry.expiresAt <= entry.createdAt) return undefined;
  if (
    entry.command.kind === "history" &&
    entry.command.request.method !== `history.${entry.command.intent.kind}`
  )
    return undefined;
  if (
    (entry.command.kind === "run" ||
      entry.command.kind === "history" ||
      entry.command.kind === "worktree") &&
    !matchesCommand(entry, commandMethod(entry.command), entry.command.request.params)
  )
    return undefined;
  return entry;
}

export function captureJournalCommand(
  method: JournalMethod,
  params: unknown,
  salt: string,
  intent: string | ReviewIntent | null,
): JournalCommand {
  switch (method) {
    case "content.stage":
      return { kind: "upload" };
    case "history.fork":
    case "history.rollback":
    case "history.restore":
      if (!intent) return { kind: "method", method };
      if (typeof intent === "string" || method !== `history.${intent.kind}`)
        throw new MutationJournalError("Incorrect history confirmation");
      return {
        kind: "history",
        intent,
        request: { method, params: checkRequest(method, cloneJSON(params)) },
      };
    case "runs.start":
      return {
        kind: "run",
        request: { operation: "start", params: checkRequest(method, cloneJSON(params)) },
      };
    case "runs.respond":
      return {
        kind: "run",
        request: { operation: "respond", params: checkRequest(method, cloneJSON(params)) },
      };
    case "runs.steer":
      return {
        kind: "run",
        request: { operation: "steer", params: checkRequest(method, cloneJSON(params)) },
      };
    case CREATE_TASK_WORKTREE:
      return {
        kind: "worktree",
        request: { method, params: checkRequest(method, cloneJSON(params)) },
      };
    case APPLY_WORKTREE_HANDOFF:
      return {
        kind: "worktree",
        request: { method, params: checkRequest(method, cloneJSON(params)) },
      };
    case RELEASE_TASK_WORKTREE:
      return {
        kind: "worktree",
        request: { method, params: checkRequest(method, cloneJSON(params)) },
      };
    case "plugins.call":
    case "plugins.stream": {
      if (intent !== null && typeof intent !== "string")
        throw new MutationJournalError("Incorrect plugin intent");
      const { source, operation, target } = checkRequest(method, cloneJSON(params));
      return {
        kind: "plugin",
        method,
        binding: { source, operation, target },
        intentFingerprint: intent === null ? null : pluginIntentFingerprint(salt, intent),
      };
    }
    default:
      if (!isRuntimeCommandMethod(method))
        throw new MutationJournalError("Runtime method cannot reserve a command");
      return { kind: "method", method };
  }
}

function fingerprint(value: string): string {
  let h1 = 1_779_033_703;
  let h2 = 3_144_134_277;
  let h3 = 1_013_904_242;
  let h4 = 2_773_480_762;
  for (let index = 0; index < value.length; index++) {
    const code = value.charCodeAt(index);
    h1 = h2 ^ Math.imul(h1 ^ code, 597_399_067);
    h2 = h3 ^ Math.imul(h2 ^ code, 2_869_860_233);
    h3 = h4 ^ Math.imul(h3 ^ code, 951_274_213);
    h4 = h1 ^ Math.imul(h4 ^ code, 2_716_044_179);
  }
  h1 = Math.imul(h3 ^ (h1 >>> 18), 597_399_067);
  h2 = Math.imul(h4 ^ (h2 >>> 22), 2_869_860_233);
  h3 = Math.imul(h1 ^ (h3 >>> 17), 951_274_213);
  h4 = Math.imul(h2 ^ (h4 >>> 19), 2_716_044_179);
  const hex = (part: number) => (part >>> 0).toString(16).padStart(8, "0");
  return hex(h1) + hex(h2) + hex(h3) + hex(h4);
}

function pluginIntentFingerprint(salt: string, intent: string): string {
  return fingerprint([salt, "plugin", intent].join(FINGERPRINT_FIELD_SEPARATOR));
}

export function pluginBindingForIntent(
  entry: DurableMutationIdentity,
  intent: string,
): InvocationTarget | undefined {
  const { command } = entry;
  if (
    command.kind === "plugin" &&
    command.intentFingerprint === pluginIntentFingerprint(entry.salt, intent)
  )
    return command.binding;
  return undefined;
}

export function fingerprintCommand(salt: string, method: JournalMethod, params: unknown): string {
  return fingerprint([salt, method, canonicalJSON(params)].join(FINGERPRINT_FIELD_SEPARATOR));
}

export function matchesCommand(
  identity: DurableMutationIdentity,
  method: JournalMethod,
  params: unknown,
): boolean {
  return (
    commandMethod(identity.command) === method &&
    identity.fingerprint === fingerprintCommand(identity.salt, method, params)
  );
}
