import { CONFLICT_CODE } from "@frame/sdk/node";
import { METHODS } from "../contracts/methods";
import { openPrivateDatabase, type Database } from "@flame/backend-sdk/sqlite";
import { Temporal } from "@js-temporal/polyfill";
import {
  Capability,
  Refusal,
  canonicalJSON,
  admitReply,
  decodeReply,
  type CommandReply,
  digestJSON,
  identifyJSON,
  originalCommand,
  parseJSON,
  validCommandID,
  type CallContext,
  type CommandEvidence,
  type ReceiptRequest,
  type Method,
  type Receipt,
} from "@flame/backend-sdk";
import { validateWire } from "@flame/runtime-client/validation";
import { LIMITS } from "../contracts/limits";

type Period = "daily" | "weekly";
type RecordValue = Record<string, unknown>;
export type Capture = { period: Period };
type Header = { id: string; period: Period; observedAt: string; since: string };
type ReportRemoval = { id: string };
type Snapshot = {
  id: string;
  command: string;
  period: Period;
  value: RecordValue;
};
type StoredCommand = {
  method: string;
  input: string;
  digest: string;
  reply: CommandReply | null;
};

const refusalCode = {
  accountingUnavailable: "accounting_unavailable",
  invalidReport: "invalid_report",
  archiveCapacity: "archive_capacity",
  missingReport: "report_not_found",
  interrupted: "interrupted",
} as const;
const receiptRefusals: ReadonlySet<string> = new Set(
  Object.values(refusalCode),
);
const interruptedCapture = {
  code: refusalCode.interrupted,
  message: "accounting capture interrupted before publication",
};

const schemas = {
  commands:
    "CREATE TABLE commands (id TEXT PRIMARY KEY NOT NULL, method TEXT NOT NULL, input TEXT NOT NULL CHECK(json_valid(input)), digest TEXT NOT NULL, reply TEXT CHECK(reply IS NULL OR json_valid(reply)))",
  reports:
    "CREATE TABLE reports (id TEXT PRIMARY KEY NOT NULL, snapshot TEXT NOT NULL CHECK(json_valid(snapshot)))",
};
function object(
  value: unknown,
  fields?: string[],
): asserts value is RecordValue {
  if (
    !value ||
    typeof value !== "object" ||
    Array.isArray(value) ||
    (fields &&
      (Object.keys(value).length !== fields.length ||
        fields.some((field) => !Object.hasOwn(value, field))))
  )
    throw new Error("usage reports: invalid stored evidence");
}
function timestamp(value: unknown): Temporal.Instant {
  if (
    typeof value !== "string" ||
    !/^\d{4}-\d\d-\d\dT\d\d:\d\d:[0-5]\d(?:\.\d{1,9})?(?:Z|[+-]\d\d:\d\d)$/.test(
      value,
    )
  )
    throw new Error("usage reports: accounting timestamp is invalid");
  const instant = Temporal.Instant.from(value);
  if (instant.equals(Temporal.Instant.from("0001-01-01T00:00:00Z")))
    throw new Error("usage reports: accounting timestamp is zero");
  return instant;
}
function summary(value: unknown): asserts value is RecordValue {
  object(value);
  if (validateWire("UsageSummary", value).length)
    throw new Error("usage reports: invalid accounting wire evidence");
  if (
    Temporal.Instant.compare(
      timestamp(value.since),
      timestamp(value.observedAt),
    ) > 0
  )
    throw new Error(
      "usage reports: accounting range ends before its lower bound",
    );
}
function header(snapshot: Snapshot): Header {
  return {
    id: snapshot.id,
    period: snapshot.period,
    observedAt: snapshot.value.observedAt as string,
    since: snapshot.value.since as string,
  };
}
function reportId(command: string, period: Period, value: unknown): string {
  return digestJSON({ Command: command, Period: period, Value: value });
}
function admitHeader(value: unknown): void {
  object(value);
  if (
    typeof value.id !== "string" ||
    !/^[a-f0-9]{64}$/.test(value.id) ||
    Temporal.Instant.compare(
      timestamp(value.since),
      timestamp(value.observedAt),
    ) > 0
  )
    throw new Error("usage reports: invalid saved report header");
}
function conflict(): never {
  throw new Refusal(
    CONFLICT_CODE,
    "original command identity binds different input",
  );
}
function unconfirmed(): never {
  throw new Error("usage reports: original command outcome is unconfirmed");
}

export class Archive {
  readonly #db: Database;
  readonly #contract: Capability["portable"];

  constructor(path: string, contract: Capability) {
    this.#contract = contract.portable;
    this.#db = openPrivateDatabase(path, "usage reports", { objects: schemas });
    try {
      // Publication and settlement share one commit. The exclusive lock rules
      // out a later commit by the original process.
      const reply = canonicalJSON({ failure: interruptedCapture });
      this.#db.transaction(() =>
        this.#db
          .prepare(
            "UPDATE commands SET reply=? WHERE method=? AND reply IS NULL",
          )
          .run(reply, METHODS.capture),
      );
    } catch (cause) {
      try {
        this.#db.close();
      } catch (close) {
        throw new AggregateError(
          [cause, close],
          "usage reports: archive startup cleanup failed",
        );
      }
      throw cause;
    }
  }

  #method(name: string): Method {
    const method = this.#contract.method(name);
    if (method.descriptor.kind !== "command")
      throw new Error("usage reports: a query cannot have a receipt");
    return method;
  }

  #command(id: string): StoredCommand | undefined {
    if (!validCommandID(id))
      throw new Error("usage reports: invalid stored command identity");
    const row = this.#db
      .prepare("SELECT id,method,input,digest,reply FROM commands WHERE id=?")
      .get(id);
    if (!row) return undefined;
    if (
      row.id !== id ||
      typeof row.method !== "string" ||
      typeof row.input !== "string" ||
      typeof row.digest !== "string" ||
      (row.reply !== null && typeof row.reply !== "string")
    )
      throw new Error("usage reports: invalid stored command");
    const method = this.#method(row.method);
    const input = method.admitInput(parseJSON(row.input));
    const identity = identifyJSON(input);
    if (identity.canonical !== row.input || identity.digest !== row.digest)
      throw new Error("usage reports: corrupt original command evidence");
    const reply =
      row.reply === null
        ? null
        : this.#reply(method, admitReply(parseJSON(row.reply)));
    if (reply && canonicalJSON(reply) !== row.reply)
      throw new Error("usage reports: corrupt original outcome");
    if (reply) this.#assertReplyMatches(method, reply, input);
    return { method: row.method, input: row.input, digest: row.digest, reply };
  }
  #assertReplyMatches(
    method: Method,
    reply: CommandReply,
    input: unknown,
  ): void {
    if (!("value" in reply)) return;
    if (method.descriptor.name === METHODS.capture) {
      if ((reply.value as Header).period !== (input as Capture).period)
        throw new Error(
          "usage reports: capture receipt differs from its original period",
        );
    } else if (
      (reply.value as ReportRemoval).id !== (input as ReportRemoval).id
    ) {
      throw new Error(
        "usage reports: removal receipt differs from its original report",
      );
    }
  }

  #reply(method: Method, reply: CommandReply): CommandReply {
    if ("failure" in reply) {
      if (!receiptRefusals.has(reply.failure.code))
        throw new Error("usage reports: unknown retained refusal");
    } else {
      const output = method.admitOutput(reply.value);
      if (method.descriptor.name === METHODS.capture) admitHeader(output);
    }
    return reply;
  }

  #admit(command: CommandEvidence): CommandReply | undefined {
    const { id, method, input, inputDigest } = command;
    const previous = this.#command(id);
    if (previous) {
      if (
        previous.method !== method ||
        previous.input !== input ||
        previous.digest !== inputDigest
      )
        conflict();
      if (previous.reply === null) unconfirmed();
      return previous.reply;
    }
    this.#db
      .prepare("INSERT INTO commands(id,method,input,digest) VALUES(?,?,?,?)")
      .run(id, method, input, inputDigest);
  }

  #settle(command: CommandEvidence, reply: CommandReply): CommandReply {
    const raw = canonicalJSON(this.#reply(this.#method(command.method), reply));
    const result = this.#db
      .prepare(
        "UPDATE commands SET reply=? WHERE id=? AND method=? AND input=? AND digest=? AND reply IS NULL",
      )
      .run(raw, command.id, command.method, command.input, command.inputDigest);
    if (result.changes !== 1n)
      throw new Error("usage reports: original admission is not pending");
    return reply;
  }

  async capture(
    context: CallContext,
    input: Capture,
    read: (days: number) => Promise<unknown>,
  ): Promise<Header> {
    context.signal.throwIfAborted();
    const command = originalCommand(context);
    const previous = this.#db.transaction(() => this.#admit(command));
    if (previous) return decodeReply(previous) as Header;
    let value: RecordValue;
    try {
      const observation = await read(input.period === "daily" ? 1 : 7);
      context.signal.throwIfAborted();
      summary(observation);
      value = observation;
    } catch {
      const failure = context.signal.aborted
        ? interruptedCapture
        : {
            code: refusalCode.accountingUnavailable,
            message:
              "could not capture Runtime accounting before saving the report",
          };
      this.#db.transaction(() => this.#settle(command, { failure }));
      throw new Refusal(failure.code, failure.message);
    }
    const snapshot: Snapshot = {
      id: reportId(command.id, input.period, value),
      command: command.id,
      period: input.period,
      value,
    };
    const reply = this.#db.transaction(() => {
      const count = this.#db
        .prepare("SELECT COUNT(*) AS count FROM reports")
        .get()!.count as bigint;
      if (count > BigInt(LIMITS.maxReports))
        throw new Error("usage reports: invalid stored archive capacity");
      let refusal: Refusal | undefined;
      if (Buffer.byteLength(canonicalJSON(value)) > LIMITS.maxReportBytes)
        refusal = new Refusal(
          refusalCode.invalidReport,
          "captured accounting exceeds the report capacity",
        );
      else if (count === BigInt(LIMITS.maxReports))
        refusal = new Refusal(
          refusalCode.archiveCapacity,
          "remove a saved report before capturing another",
        );
      if (refusal)
        return this.#settle(command, {
          failure: { code: refusal.code, message: refusal.message },
        });
      this.#contract
        .method(METHODS.get)
        .admitOutput({ ...header(snapshot), summary: value });
      this.#db
        .prepare("INSERT INTO reports(id,snapshot) VALUES(?,?)")
        .run(snapshot.id, canonicalJSON(snapshot));
      return this.#settle(command, { value: header(snapshot) });
    });
    return decodeReply(reply) as Header;
  }

  #report(id: string, raw: string): { snapshot: Snapshot; header: Header } {
    const snapshot = parseJSON(raw);
    object(snapshot, ["id", "command", "period", "value"]);
    if (
      snapshot.id !== id ||
      typeof snapshot.command !== "string" ||
      (snapshot.period !== "daily" && snapshot.period !== "weekly")
    )
      throw new Error("usage reports: corrupt saved report identity");
    summary(snapshot.value);
    if (
      Buffer.byteLength(canonicalJSON(snapshot.value)) >
        LIMITS.maxReportBytes ||
      reportId(snapshot.command, snapshot.period, snapshot.value) !== id
    )
      throw new Error("usage reports: corrupt saved report content");
    const original = this.#command(snapshot.command);
    if (
      !original ||
      original.method !== METHODS.capture ||
      original.reply === null ||
      original.input !== canonicalJSON({ period: snapshot.period })
    )
      throw new Error("usage reports: saved report lacks original settlement");
    const projected = header(snapshot as Snapshot);
    if (canonicalJSON(decodeReply(original.reply)) !== canonicalJSON(projected))
      throw new Error(
        "usage reports: saved report differs from its settlement",
      );
    this.#contract
      .method(METHODS.get)
      .admitOutput({ ...projected, summary: snapshot.value });
    return { snapshot: snapshot as Snapshot, header: projected };
  }
  read(id: string): RecordValue {
    const row = this.#db
      .prepare("SELECT snapshot FROM reports WHERE id=?")
      .get(id);
    if (!row)
      throw new Refusal(
        refusalCode.missingReport,
        "saved report was not found",
      );
    if (typeof row.snapshot !== "string")
      throw new Error("usage reports: invalid stored report");
    const report = this.#report(id, row.snapshot);
    return { ...report.header, summary: report.snapshot.value };
  }
  list(): Header[] {
    const rows = this.#db
      .prepare("SELECT id,snapshot FROM reports ORDER BY rowid DESC LIMIT ?")
      .all(LIMITS.maxReports + 1);
    if (rows.length > LIMITS.maxReports)
      throw new Error("usage reports: invalid stored archive capacity");
    return rows.map((row) => {
      if (typeof row.id !== "string" || typeof row.snapshot !== "string")
        throw new Error("usage reports: invalid stored report");
      return this.#report(row.id, row.snapshot).header;
    });
  }
  remove(context: CallContext, { id }: ReportRemoval): ReportRemoval {
    context.signal.throwIfAborted();
    const command = originalCommand(context);
    return decodeReply(
      this.#db.transaction(() => {
        const previous = this.#admit(command);
        if (previous) return previous;
        const row = this.#db
          .prepare("DELETE FROM reports WHERE id=? RETURNING id,snapshot")
          .get(id);
        if (!row)
          return this.#settle(command, {
            failure: {
              code: refusalCode.missingReport,
              message: "saved report was not found",
            },
          });
        if (typeof row.id !== "string" || typeof row.snapshot !== "string")
          throw new Error("usage reports: invalid stored report");
        this.#report(row.id, row.snapshot);
        return this.#settle(command, { value: { id: row.id } });
      }),
    ) as ReportRemoval;
  }
  receipt(request: ReceiptRequest): Receipt {
    const original = this.#command(request.id);
    if (!original) return { found: false };
    if (
      original.method !== request.method ||
      original.digest !== request.inputDigest
    )
      conflict();
    if (original.reply === null) return { found: false };
    return { found: true, reply: original.reply };
  }
  close(): void {
    this.#db.close();
  }
}
