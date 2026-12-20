import type {
  Executable,
  MCPServer,
  MCPServerDraft,
  MCPTransport,
  UpdateMCPServerRequest,
  TestMCPServerRequest,
  SecretEdit as Slot,
} from "@flame/runtime-client/wire";
import {
  directoryTarget,
  executableRef,
  configured,
  configuredNames,
  setSlots,
} from "./model";
import { defaultHandshakeMs, positiveHandshakeMs } from "./timeout";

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
  executable?: Executable;
  args: readonly ArgumentRow[] | undefined;
  environment: SecretEdit<readonly PairRow[]>;
  workspaceId: string;
  url: string;
  authorization: SecretEdit<string>;
  headers: SecretEdit<readonly PairRow[]>;
  timeoutMs: string;
}

export class MCPServerEdit {
  private constructor(
    readonly fields: MCPServerFields,
    readonly original: MCPServer | undefined,
  ) {}

  static of(server?: MCPServer): MCPServerEdit {
    const connection = server?.connection;
    const process = connection?.transport === "stdio" ? connection : undefined;
    return new MCPServerEdit(
      {
        name: server?.name ?? "",
        transport: connection?.transport ?? "http",
        description: server?.description ?? "",
        executable: process?.executable,
        args: process ? process.args?.map((value, id) => ({ value, id })) : [],
        environment: PRESERVE,
        workspaceId: process?.workspaceId ?? "",
        url: connection?.transport === "http" ? connection.url : "",
        authorization: PRESERVE,
        headers: PRESERVE,
        timeoutMs: String(server?.handshakeMs ?? defaultHandshakeMs),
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
    const f = this.fields;
    if (!f.name.trim() || !this.handshakeMs || this.transportBlocked)
      return false;
    if (f.transport === "stdio")
      return (
        Boolean(f.executable?.enabled) &&
        !this.argumentsRequired &&
        !this.hasInvalidPairs("environment") &&
        !this.environmentNeedsDisposition
      );
    return (
      Boolean(f.url.trim()) &&
      !this.hasInvalidPairs("headers") &&
      !this.authorizationNeedsDisposition &&
      !this.headersNeedDisposition
    );
  }

  get transportBlocked() {
    const stored = configured(this.original);
    return (
      this.original !== undefined &&
      this.fields.transport !== this.original.connection.transport &&
      (stored.authorization ||
        configuredNames(stored.headers).length > 0 ||
        configuredNames(stored.environment).length > 0)
    );
  }

  private get sameProgram() {
    const f = this.fields;
    const previous = this.original?.connection;
    return (
      previous?.transport === "stdio" &&
      previous.executable.id === f.executable?.id &&
      previous.executable.version === f.executable.version &&
      (previous.workspaceId ?? "") === f.workspaceId
    );
  }

  private get sameArgs() {
    const original = this.original?.connection;
    const { args } = this.fields;
    if (original?.transport !== "stdio") return false;
    if (!args || !original.args)
      return args === undefined && original.args === undefined;
    return (
      args.length === original.args.length &&
      original.args.every((value, i) => args[i]?.value === value)
    );
  }

  get argumentsRequired() {
    return (
      this.fields.transport === "stdio" &&
      !this.fields.args &&
      (!this.sameProgram || this.fields.environment.disposition !== "preserve")
    );
  }

  get environmentNeedsDisposition() {
    return (
      this.fields.transport === "stdio" &&
      this.fields.environment.disposition === "preserve" &&
      configuredNames(configured(this.original).environment).length > 0 &&
      (!this.sameProgram || !this.sameArgs)
    );
  }

  private get sameURL() {
    const previous = this.original?.connection;
    return (
      previous?.transport === "http" && this.fields.url.trim() === previous.url
    );
  }

  get headersNeedDisposition() {
    return (
      this.fields.transport === "http" &&
      this.fields.headers.disposition === "preserve" &&
      configuredNames(configured(this.original).headers).length > 0 &&
      !this.sameURL
    );
  }

  get authorizationNeedsDisposition() {
    return (
      this.fields.transport === "http" &&
      this.fields.authorization.disposition === "preserve" &&
      configured(this.original).authorization &&
      !this.sameURL
    );
  }

  private get connectionChanged() {
    const f = this.fields;
    return f.transport === "stdio"
      ? !this.sameProgram ||
          !this.sameArgs ||
          f.environment.disposition !== "preserve"
      : !this.sameURL ||
          f.headers.disposition !== "preserve" ||
          f.authorization.disposition !== "preserve";
  }

  private connection(write: "replace" | "draft"): MCPServerDraft["connection"] {
    const f = this.fields;
    const slots = (field: PairField) => {
      const change = f[field];
      if (change.disposition === "preserve") return undefined;
      const values = change.disposition === "replace" ? change.value : [];
      const edits: Record<string, Slot> =
        setSlots(
          Object.fromEntries(values.map(({ name, value }) => [name, value])),
        ) ?? {};
      if (write === "replace") {
        const key = (name: string) =>
          field === "headers" ? name.toLowerCase() : name;
        const replaced = new Set(Object.keys(edits).map(key));
        for (const name of configuredNames(configured(this.original)[field])) {
          if (!replaced.has(key(name)))
            Object.defineProperty(edits, name, {
              value: { op: "clear" },
              enumerable: true,
            });
        }
      }
      return Object.keys(edits).length ? edits : undefined;
    };
    if (f.transport === "stdio") {
      if (!f.executable || !f.args)
        throw new Error("MCP executable and arguments are required");
      return {
        transport: f.transport,
        executable: executableRef(f.executable),
        args: f.args.map(({ value }) => value),
        env: slots("environment"),
        workspaceId: f.workspaceId || undefined,
      };
    }
    const authorization = f.authorization;
    return {
      transport: f.transport,
      url: f.url.trim(),
      headers: slots("headers"),
      authorization:
        authorization.disposition === "replace"
          ? { op: "set", value: authorization.value }
          : authorization.disposition === "clear" && write === "replace"
            ? { op: "clear" }
            : undefined,
    };
  }

  toDraft(): MCPServerDraft {
    const handshakeMs = this.handshakeMs;
    if (!this.isValid || handshakeMs === undefined)
      throw new Error("invalid MCP draft");
    return {
      name: this.fields.name.trim(),
      description: this.fields.description.trim() || undefined,
      enabled: this.original?.enabled ?? true,
      handshakeMs,
      connection: this.connection("draft"),
    };
  }

  toTest(): TestMCPServerRequest {
    if (this.target && !this.connectionChanged) return this.target;
    return { draft: this.toDraft() };
  }

  toUpdate(): UpdateMCPServerRequest | undefined {
    const { target, original } = this;
    if (!original || !target || !this.isValid)
      throw new Error("invalid MCP update");
    const update: Partial<UpdateMCPServerRequest> = {};
    const description = this.fields.description.trim();
    if (description !== original.description) update.description = description;
    if (this.handshakeMs !== original.handshakeMs)
      update.handshakeMs = this.handshakeMs;
    if (this.connectionChanged) update.connection = this.connection("replace");
    return Object.keys(update).length ? { ...target, ...update } : undefined;
  }

  get handshakeMs(): number | undefined {
    const text = this.fields.timeoutMs.trim();
    if (text === "") return undefined;
    return /^\d+$/.test(text) ? positiveHandshakeMs(Number(text)) : undefined;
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
}
