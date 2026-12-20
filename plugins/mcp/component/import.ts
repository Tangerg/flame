import { z } from "zod";
import { parseJSON } from "@frame/sdk/json";
import { validateWire } from "@flame/runtime-client/validation";
import {
  MAXIMUM_MCP_HANDSHAKE_MS,
  type MCPTransport,
} from "@flame/runtime-client/wire";
import type { MCPServerDraft, Executable } from "@flame/runtime-client/wire";
import { executableRef, setSlots } from "./model";

export interface LaunchSelection {
  executable?: Executable;
  workspaceId?: string;
}
interface ImportEntry {
  name: string;
  process?: { command: string; directory?: string };
  draft(selection?: LaunchSelection): MCPServerDraft;
}

import { defaultHandshakeMs, positiveHandshakeMs } from "./timeout";
const envSchema = z
  .union([z.record(z.string(), z.string()), z.array(z.string())])
  .optional()
  .transform((env) => {
    if (env === undefined) return undefined;
    if (!Array.isArray(env)) return env;
    const out = new Map<string, string>();
    for (const kv of env) {
      const i = kv.indexOf("=");
      if (out.has(i === -1 ? kv : kv.slice(0, i)))
        throw new McpImportError({ kind: "shape" });
      if (i === -1) out.set(kv, "");
      else out.set(kv.slice(0, i), kv.slice(i + 1));
    }
    return Object.fromEntries(out);
  });

const serverSchema = z.object({
  type: z.string().optional(),
  command: z.string().optional(),
  args: z.array(z.string()).optional(),
  env: envSchema,
  dir: z.string().optional(),
  cwd: z.string().optional(),
  url: z.string().optional(),
  authorization: z.string().optional(),
  headers: z.record(z.string(), z.string()).optional(),
  timeout: z.unknown().optional(),
});

type ParsedServer = z.infer<typeof serverSchema>;

function credentialsOf(server: string, source: ParsedServer) {
  let authorization = source.authorization;
  const seen = new Set<string>();
  const headers = new Map<string, string>();
  for (const [key, value] of Object.entries(source.headers ?? {})) {
    const field = key.toLowerCase();
    if (
      seen.has(field) ||
      (field === "authorization" && authorization !== undefined)
    ) {
      throw new McpImportError({
        kind: "headerConflict",
        server,
        header: field,
      });
    }
    seen.add(field);
    if (field === "authorization") authorization = value;
    else headers.set(key, value);
  }
  return {
    authorization,
    headers: headers.size ? Object.fromEntries(headers) : undefined,
  };
}

export type McpImportIssue =
  | { readonly kind: "json" }
  | { readonly kind: "shape" }
  | { readonly kind: "name"; readonly server: string }
  | {
      readonly kind: "headerConflict";
      readonly server: string;
      readonly header: string;
    }
  | { readonly kind: "unsupportedTransport"; readonly server: string }
  | { readonly kind: "transport"; readonly server: string }
  | { readonly kind: "command"; readonly server: string }
  | { readonly kind: "launch"; readonly server: string }
  | { readonly kind: "url"; readonly server: string }
  | {
      readonly kind: "timeout";
      readonly server: string;
      readonly maximum: number;
    }
  | { readonly kind: "empty" };

export class McpImportError extends Error {
  constructor(readonly issue: McpImportIssue) {
    super("invalid_mcp_import");
    this.name = "McpImportError";
  }
}

function transportOf(server: string, source: ParsedServer): MCPTransport {
  if (
    source.type !== undefined &&
    validateWire("MCPTransport", source.type).length
  ) {
    throw new McpImportError({ kind: "unsupportedTransport", server });
  }
  const hasCommand = source.command !== undefined;
  const hasURL = source.url !== undefined;
  if (
    (hasCommand && hasURL) ||
    (source.type === undefined && !hasCommand && !hasURL)
  ) {
    throw new McpImportError({ kind: "transport", server });
  }
  return (
    (source.type as MCPTransport | undefined) ?? (hasCommand ? "stdio" : "http")
  );
}

export function parseMcpImport(text: string): ImportEntry[] {
  let raw: unknown;
  try {
    raw = parseJSON(text);
  } catch (error) {
    if (error instanceof SyntaxError)
      throw new McpImportError({ kind: "json" });
    throw error;
  }
  const parsed = z
    .object({ mcpServers: z.record(z.string(), serverSchema) })
    .safeParse(raw);
  if (!parsed.success) throw new McpImportError({ kind: "shape" });
  const servers: ImportEntry[] = [];
  for (const [name, s] of Object.entries(parsed.data.mcpServers)) {
    const type = transportOf(name, s);
    const handshakeMs =
      s.timeout === undefined
        ? defaultHandshakeMs
        : positiveHandshakeMs(s.timeout);
    if (handshakeMs === undefined) {
      throw new McpImportError({
        kind: "timeout",
        server: name,
        maximum: MAXIMUM_MCP_HANDSHAKE_MS,
      });
    }
    const base = { name, enabled: true, handshakeMs };
    const checked = (
      connection: MCPServerDraft["connection"],
    ): MCPServerDraft => {
      const draft = { ...base, connection };
      if (validateWire("MCPServerDraft", draft).length)
        throw new McpImportError({ kind: "name", server: name });
      return draft;
    };
    if (type === "stdio") {
      if (!s.command?.trim())
        throw new McpImportError({ kind: "command", server: name });
      if (
        s.url !== undefined ||
        s.headers !== undefined ||
        s.authorization !== undefined ||
        (s.cwd !== undefined && s.dir !== undefined)
      )
        throw new McpImportError({ kind: "transport", server: name });
      const directory = s.dir ?? s.cwd;
      servers.push({
        name,
        process: { command: s.command, directory },
        draft(selection) {
          if (
            !selection?.executable?.enabled ||
            (directory && !selection.workspaceId)
          )
            throw new McpImportError({ kind: "launch", server: name });
          return checked({
            transport: type,
            executable: executableRef(selection.executable),
            args: s.args ?? [],
            workspaceId: selection.workspaceId,
            env: setSlots(s.env),
          });
        },
      });
    } else {
      if (!s.url?.trim())
        throw new McpImportError({ kind: "url", server: name });
      if (
        s.command !== undefined ||
        s.args !== undefined ||
        s.env !== undefined ||
        s.dir !== undefined ||
        s.cwd !== undefined
      )
        throw new McpImportError({ kind: "transport", server: name });
      const { authorization, headers } = credentialsOf(name, s);
      const draft = checked({
        transport: type,
        url: s.url,
        headers: setSlots(headers),
        authorization:
          authorization === undefined
            ? undefined
            : { op: "set", value: authorization },
      });
      servers.push({ name, draft: () => draft });
    }
  }
  if (servers.length === 0) throw new McpImportError({ kind: "empty" });
  return servers;
}
