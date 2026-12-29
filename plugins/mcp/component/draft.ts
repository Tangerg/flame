import { validateWire } from "@flame/runtime-client/validation";
import type {
  Executable,
  MCPServer,
  MCPServerDraft,
  MCPTransport,
  SecretEdit,
  TestMCPServerRequest,
  UpdateMCPServerRequest,
} from "@flame/runtime-client/wire";
import type { SavedValueChange } from "@flame/ui";
import { directoryTarget, executableRef, storedSecrets } from "./model";
import { defaultHandshakeMs } from "./timeout";

export interface ArgumentRow {
  id: number;
  value: string;
}

export interface PairRow {
  id: number;
  name: string;
  /** Undefined keeps the stored value, which is never shown again. */
  value: string | undefined;
  isStored?: boolean;
}

export type PairField = "environment" | "headers";

export interface MCPServerFields {
  name: string;
  transport: MCPTransport;
  description: string;
  executable: Executable | undefined;
  workspaceId: string;
  /** Undefined while the saved launch settings stand. Their arguments are never shown again. */
  args: readonly ArgumentRow[] | undefined;
  environment: readonly PairRow[];
  url: string;
  authorization: SavedValueChange | undefined;
  headers: readonly PairRow[];
  handshakeMs: number | null;
}

type Field = keyof MCPServerFields;

/** What keeps a field from being sent. */
export interface Problem {
  /** What is `missing` only counts once the fields are sent. */
  kind: "missing" | "invalid" | "retargeted";
  /** The rows of a set that it is about. */
  rows?: readonly number[];
}

const CONNECTION_FIELDS: Readonly<Record<MCPTransport, readonly Field[]>> = {
  http: ["url", "authorization", "headers"],
  stdio: ["executable", "workspaceId", "args", "environment"],
};

const isKept = ({ value }: PairRow) => value === undefined;

const canonical = (field: PairField, name: string) =>
  field === "headers" ? name.toLowerCase() : name;

const isServerName = (name: string) =>
  !validateWire("MCPServerDraft", { name }).some(
    ({ path }) => path === "MCPServerDraft.name",
  );

const isWebAddress = (url: string) =>
  /^https?:/iu.test(url) && URL.canParse(url);

function enteredAuthorization(
  edit: SavedValueChange | undefined,
): SavedValueChange | undefined {
  if (edit?.op !== "set") return edit;
  const value = edit.value.trim();
  return value ? { op: "set", value } : undefined;
}

const writtenRows = (rows: readonly PairRow[]) =>
  rows
    .map((row) => ({ ...row, name: row.name.trim() }))
    .filter(({ name, value }) => name || value);

export class MCPServerEdit {
  private constructor(
    readonly fields: MCPServerFields,
    readonly original: MCPServer | undefined,
  ) {}

  static of(server?: MCPServer): MCPServerEdit {
    const connection = server?.connection;
    const process = connection?.transport === "stdio" ? connection : undefined;
    const stored = storedSecrets(server);
    const kept = (names: readonly string[]) =>
      names.map((name, id) => ({
        id,
        name,
        value: undefined,
        isStored: true,
      }));
    return new MCPServerEdit(
      {
        name: server?.name ?? "",
        transport: connection?.transport ?? "http",
        description: server?.description ?? "",
        executable: process?.executable,
        workspaceId: process?.workspaceId ?? "",
        args: process ? undefined : [],
        environment: kept(stored.environment),
        url: connection?.transport === "http" ? connection.url : "",
        authorization: undefined,
        headers: kept(stored.headers),
        handshakeMs: server?.handshakeMs ?? defaultHandshakeMs,
      },
      server,
    );
  }

  with(change: Partial<MCPServerFields>): MCPServerEdit {
    return new MCPServerEdit({ ...this.fields, ...change }, this.original);
  }

  /** Connection edits belong to the recipient the user saw. A saved launch hides its arguments. */
  onto(server: MCPServer): MCPServerEdit | undefined {
    const from = this.original?.connection;
    const to = server.connection;
    if (
      this.#connectionChanged &&
      (from?.transport !== "http" ||
        to.transport !== "http" ||
        from.url !== to.url)
    ) {
      return undefined;
    }
    const latest = MCPServerEdit.of(server);
    const changed = this.#changed.map((field) => [
      field,
      field === "headers" || field === "environment"
        ? this.#rowsOnto(field, latest.fields[field])
        : this.fields[field],
    ]);
    return latest.with(Object.fromEntries(changed));
  }

  /** Values stored elsewhere meanwhile stay, as do those left alone here. */
  #rowsOnto(field: PairField, latest: readonly PairRow[]): PairRow[] {
    const names = (rows: readonly PairRow[]) =>
      new Set(rows.map(({ name }) => canonical(field, name)));
    const rows = this.fields[field];
    const written = rows.filter((row) => !isKept(row));
    const rewritten = names(written);
    const left = names(rows);
    const known = names(MCPServerEdit.of(this.original).fields[field]);
    const stored = latest.filter(({ name }) => {
      const key = canonical(field, name);
      return !rewritten.has(key) && (left.has(key) || !known.has(key));
    });
    return [...stored, ...written].map((row, id) => ({ ...row, id }));
  }

  /** What was entered, without the spaces and empty rows left over from writing it. */
  get #entered(): MCPServerFields {
    const f = this.fields;
    return {
      ...f,
      name: f.name.trim(),
      description: f.description.trim(),
      environment: writtenRows(f.environment),
      url: f.url.trim(),
      authorization: enteredAuthorization(f.authorization),
      headers: writtenRows(f.headers),
    };
  }

  get #changed(): Field[] {
    const saved = MCPServerEdit.of(this.original).fields;
    const entered = this.#entered;
    return (Object.keys(saved) as Field[]).filter(
      (field) =>
        JSON.stringify(saved[field]) !== JSON.stringify(entered[field]),
    );
  }

  get #connectionChanged() {
    const connection = CONNECTION_FIELDS[this.fields.transport];
    return this.#changed.some((field) => connection.includes(field));
  }

  /** A stored value stays with the exact recipient it was entered for. */
  get keepsStored(): boolean {
    const saved = this.original?.connection;
    const { url, args } = this.#entered;
    return saved?.transport === "http" ? url === saved.url : args === undefined;
  }

  #keepsAuthorization(edit: SavedValueChange | undefined) {
    return !edit && storedSecrets(this.original).authorization;
  }

  /** By the field that settles it. */
  get problems(): Partial<Record<Field, Problem>> {
    const f = this.#entered;
    const problems: Partial<Record<Field, Problem>> = {};
    if (!f.name) {
      problems.name = { kind: "missing" };
    } else if (!isServerName(f.name)) {
      problems.name = { kind: "invalid" };
    }
    if (f.handshakeMs === null) problems.handshakeMs = { kind: "missing" };
    if (f.transport === "http") {
      if (!isWebAddress(f.url)) problems.url = { kind: "missing" };
      if (this.#keepsAuthorization(f.authorization) && !this.keepsStored) {
        problems.authorization = { kind: "retargeted" };
      }
      Object.assign(problems, this.#rowProblem("headers"));
    } else if (f.args) {
      if (!f.executable?.enabled) problems.executable = { kind: "missing" };
      Object.assign(problems, this.#rowProblem("environment"));
    } else if (this.#connectionChanged) {
      problems.args = { kind: "missing" };
    }
    return problems;
  }

  #rowProblem(field: PairField): Partial<Record<PairField, Problem>> {
    const rows = this.#entered[field];
    // `Authorization` has a field of its own.
    const taken = new Set(field === "headers" ? ["authorization"] : []);
    const repeated = rows.filter(({ name }) => {
      const key = canonical(field, name);
      const isTaken = key !== "" && taken.has(key);
      taken.add(key);
      return isTaken;
    });
    const candidates: [Problem["kind"], readonly PairRow[]][] = [
      ["invalid", repeated],
      ["retargeted", this.keepsStored ? [] : rows.filter(isKept)],
      ["missing", rows.filter(({ name }) => !name)],
    ];
    const found = candidates.find(([, concerned]) => concerned.length);
    if (!found) return {};
    const [kind, concerned] = found;
    return { [field]: { kind, rows: concerned.map(({ id }) => id) } };
  }

  get isValid(): boolean {
    return Object.keys(this.problems).length === 0;
  }

  #slots(field: PairField, clearsRemoved: boolean) {
    const rows = this.#entered[field];
    const edits: [string, SecretEdit][] = rows.flatMap(({ name, value }) =>
      value === undefined ? [] : [[name, { op: "set", value }]],
    );
    if (clearsRemoved) {
      const named = new Set(rows.map(({ name }) => canonical(field, name)));
      for (const name of storedSecrets(this.original)[field]) {
        if (!named.has(canonical(field, name))) {
          edits.push([name, { op: "clear" }]);
        }
      }
    }
    return edits.length ? Object.fromEntries(edits) : undefined;
  }

  #connection(clearsRemoved: boolean): MCPServerDraft["connection"] {
    const f = this.#entered;
    if (f.transport === "stdio") {
      if (!f.executable || !f.args) {
        throw new Error("MCP launch settings are required");
      }
      return {
        transport: f.transport,
        executable: executableRef(f.executable),
        args: f.args.map(({ value }) => value),
        env: this.#slots("environment", clearsRemoved),
        workspaceId: f.workspaceId || undefined,
      };
    }
    return {
      transport: f.transport,
      url: f.url,
      headers: this.#slots("headers", clearsRemoved),
      authorization:
        clearsRemoved || f.authorization?.op === "set"
          ? f.authorization
          : undefined,
    };
  }

  toDraft(): MCPServerDraft {
    const { name, description, handshakeMs } = this.#entered;
    if (!this.isValid || handshakeMs === null) {
      throw new Error("invalid MCP draft");
    }
    return {
      name,
      description: description || undefined,
      enabled: this.original?.enabled ?? true,
      handshakeMs,
      connection: this.#connection(false),
    };
  }

  /** Undefined when the test would lack a stored value, which only the saved server has. */
  toTest(): TestMCPServerRequest | undefined {
    if (this.original && !this.#connectionChanged) {
      return directoryTarget(this.original);
    }
    const { transport, authorization, headers, environment } = this.#entered;
    const lacksStored =
      transport === "http"
        ? this.#keepsAuthorization(authorization) || headers.some(isKept)
        : environment.some(isKept);
    return lacksStored ? undefined : { draft: this.toDraft() };
  }

  toUpdate(): UpdateMCPServerRequest | undefined {
    if (!this.original || !this.isValid) throw new Error("invalid MCP update");
    const changed = this.#changed;
    const { description, handshakeMs } = this.#entered;
    const update: Partial<UpdateMCPServerRequest> = {};
    if (changed.includes("description")) update.description = description;
    if (changed.includes("handshakeMs") && handshakeMs !== null) {
      update.handshakeMs = handshakeMs;
    }
    if (this.#connectionChanged) update.connection = this.#connection(true);
    return Object.keys(update).length
      ? { ...directoryTarget(this.original), ...update }
      : undefined;
  }
}
