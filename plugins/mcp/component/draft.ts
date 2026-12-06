import type {
  MCPTransport,
  UpdateMCPServerRequest,
} from "@flame/runtime-client/wire";
import {
  directoryTarget,
  updateRequest,
  type MCPServerSettings,
} from "./model";
import {
  type MCPConnectionInput,
  type MCPServerInput,
  type MCPServerUpdateInput,
} from "./input";
import { positiveHandshakeSeconds } from "./timeout";

export interface ArgumentRow {
  id: number;
  value: string;
}

export interface PairRow extends ArgumentRow {
  name: string;
}

export type SecretEdit<T> =
  | { readonly disposition: "preserve" }
  | { readonly disposition: "replace"; readonly value: T }
  | { readonly disposition: "clear" };

export const PRESERVE = { disposition: "preserve" } as const;
export const CLEAR = { disposition: "clear" } as const;

type PairField = "environment" | "headers";

export interface MCPServerFields {
  name: string;
  transport: MCPTransport;
  description: string;
  command: string;
  args: readonly ArgumentRow[];
  environment: SecretEdit<readonly PairRow[]>;
  dir: string;
  url: string;
  authorization: SecretEdit<string>;
  headers: SecretEdit<readonly PairRow[]>;
  timeoutSec: string;
}

export class MCPServerEdit {
  private constructor(
    readonly fields: MCPServerFields,
    readonly original: MCPServerSettings | undefined,
  ) {}

  static of(server?: MCPServerSettings): MCPServerEdit {
    return new MCPServerEdit(
      {
        name: server?.id.name ?? "",
        transport: server?.type ?? "stdio",
        description: server?.description ?? "",
        command: server?.command ?? "",
        args: (server?.args ?? []).map((value, id) => ({ id, value })),
        environment: PRESERVE,
        dir: server?.dir ?? "",
        url: server?.url ?? "",
        authorization: PRESERVE,
        headers: PRESERVE,
        timeoutSec: server?.handshakeSeconds
          ? String(server.handshakeSeconds)
          : "",
      },
      server,
    );
  }

  with<K extends keyof MCPServerFields>(
    key: K,
    value: MCPServerFields[K],
  ): MCPServerEdit {
    return new MCPServerEdit({ ...this.fields, [key]: value }, this.original);
  }

  get target() {
    return this.original && directoryTarget(this.original);
  }

  get isValid(): boolean {
    const { name, transport, command, url } = this.fields;
    return (
      name.trim() !== "" &&
      (transport === "stdio" ? command !== "" : url.trim() !== "") &&
      !this.hasInvalidPairs(
        transport === "stdio" ? "environment" : "headers",
      ) &&
      !this.authorizationNeedsDisposition &&
      !this.headersNeedDisposition &&
      !this.environmentNeedsDisposition &&
      this.handshakeSeconds !== undefined
    );
  }

  get environmentNeedsDisposition(): boolean {
    return (
      this.fields.transport === "stdio" &&
      this.fields.environment.disposition === "preserve" &&
      this.original?.type === "stdio" &&
      Boolean(
        this.original.envMasked &&
        Object.keys(this.original.envMasked).length > 0,
      ) &&
      !this.sameStdioTarget(this.original)
    );
  }

  get headersNeedDisposition(): boolean {
    return (
      this.fields.transport === "streamableHttp" &&
      this.fields.headers.disposition === "preserve" &&
      this.original?.type === "streamableHttp" &&
      Boolean(
        this.original.headersMasked &&
        Object.keys(this.original.headersMasked).length > 0,
      ) &&
      !sameHTTPOrigin(this.original.url, this.fields.url)
    );
  }

  get authorizationNeedsDisposition(): boolean {
    return (
      this.fields.transport === "streamableHttp" &&
      this.fields.authorization.disposition === "preserve" &&
      this.original?.type === "streamableHttp" &&
      Boolean(this.original.authorizationMasked) &&
      !sameHTTPOrigin(this.original.url, this.fields.url)
    );
  }

  toInput(): MCPServerInput {
    const handshakeSeconds = this.handshakeSeconds;
    if (handshakeSeconds === undefined) {
      throw new Error(
        "mcp handshake timeout must be blank or a positive integer",
      );
    }
    return {
      ...this.connectionInput(),
      name: this.fields.name.trim(),
      enabled: this.original?.enabled ?? true,
      description: this.fields.description.trim() || undefined,
      handshakeSeconds,
    };
  }

  toUpdate(): UpdateMCPServerRequest | undefined {
    const original = this.original;
    const target = this.target;
    if (!original || !target)
      throw new Error("MCP update requires an observed directory revision");
    const input = this.toInput();
    const update: MCPServerUpdateInput = {};
    if ((input.description ?? "") !== (original.description ?? "")) {
      update.description = input.description ?? "";
    }
    if (input.handshakeSeconds !== original.handshakeSeconds) {
      update.handshakeSeconds = input.handshakeSeconds;
    }
    const connectionChanged =
      input.transport !== original.type ||
      (input.transport === "stdio"
        ? !this.sameStdioTarget(this.original) ||
          this.fields.environment.disposition !== "preserve"
        : input.url !== original.url ||
          this.fields.authorization.disposition !== "preserve" ||
          this.fields.headers.disposition !== "preserve");
    if (connectionChanged) update.connection = this.connectionInput();
    return Object.keys(update).length > 0
      ? updateRequest(target, update)
      : undefined;
  }

  private connectionInput(): MCPConnectionInput {
    const f = this.fields;
    if (f.transport === "stdio") {
      return {
        transport: f.transport,
        command: f.command,
        args: f.args.map(({ value }) => value),
        env: this.submitPairs("environment"),
        dir: f.dir || undefined,
      };
    }
    return {
      transport: f.transport,
      url: f.url.trim() || undefined,
      authorization: secretValue(f.authorization),
      headers: this.submitPairs("headers"),
    };
  }

  get handshakeSeconds(): number | undefined {
    const text = this.fields.timeoutSec.trim();
    if (text === "") return 0;
    return /^\d+$/.test(text)
      ? positiveHandshakeSeconds(Number(text))
      : undefined;
  }

  private sameStdioTarget(server: MCPServerSettings): boolean {
    const args = this.fields.args;
    const storedArgs = server.args ?? [];
    return (
      server.command === this.fields.command &&
      storedArgs.length === args.length &&
      storedArgs.every((value, index) => value === args[index]?.value) &&
      (server.dir ?? "") === this.fields.dir
    );
  }

  hasInvalidPairs(field: PairField): boolean {
    const value = this.fields[field];
    if (value.disposition !== "replace") return false;
    const names = new Set<string>();
    for (const { name } of value.value) {
      const key = field === "headers" ? name.toLowerCase() : name;
      if (key === "" || names.has(key)) return true;
      names.add(key);
    }
    return names.size === 0;
  }

  private submitPairs(
    field: PairField,
  ): Record<string, string> | null | undefined {
    const rows = secretValue(this.fields[field]);
    if (rows === undefined || rows === null) return rows;
    if (this.hasInvalidPairs(field))
      throw new Error("MCP entries need distinct names");
    return Object.fromEntries(rows.map(({ name, value }) => [name, value]));
  }
}

function secretValue<T>(edit: SecretEdit<T>): T | null | undefined {
  if (edit.disposition === "clear") return null;
  if (edit.disposition === "replace") return edit.value;
  return undefined;
}

function sameHTTPOrigin(left: string | undefined, right: string): boolean {
  try {
    return new URL(left ?? "").origin === new URL(right).origin;
  } catch {
    return false;
  }
}
