import { Refusal, type Capability } from "@flame/backend-sdk";
import { Commands, Database, JSONColumn } from "@flame/backend-sdk/sqlite";
import type { MethodOutputs } from "../component/methods.generated";
import { LIMITS } from "../contracts/limits";
import { METHODS } from "../contracts/methods";

export type Report = MethodOutputs[typeof METHODS.get];
type Header = Omit<Report, "summary">;

function missing(): Refusal {
  return new Refusal("report_not_found", "saved report was not found");
}

export class Archive {
  readonly commands: Commands;
  readonly #db: Database;
  readonly #report: JSONColumn<Report>;

  constructor(path: string, contract: Capability) {
    this.#report = new JSONColumn(
      "report",
      contract.portable.method(METHODS.get).descriptor.output,
    );
    this.#db = Database.open(path, [
      Commands.schema,
      `CREATE TABLE reports (sequence INTEGER PRIMARY KEY, ${this.#report.definition}, id ${this.#report.member("id")} NOT NULL UNIQUE)`,
    ]);
    this.commands = new Commands(this.#db);
  }

  add(report: Report): Header {
    const { saved } = this.#db
      .prepare("SELECT count(*) AS saved FROM reports")
      .get()!;
    if ((saved as bigint) >= LIMITS.maxReports) {
      throw new Refusal(
        "archive_capacity",
        "remove a saved report before capturing another",
      );
    }
    this.#db
      .prepare("INSERT INTO reports(report) VALUES(?)")
      .run(this.#report.of(report));
    const { summary: _, ...header } = report;
    return header;
  }

  read(id: string): Report {
    const row = this.#db
      .prepare("SELECT report FROM reports WHERE id=?")
      .get(id);
    if (!row) throw missing();
    return this.#report.from(row.report);
  }

  list(): Header[] {
    return this.#db
      .prepare("SELECT report FROM reports ORDER BY sequence DESC")
      .all()
      .map((row) => {
        const { summary: _, ...header } = this.#report.from(row.report);
        return header;
      });
  }

  remove(id: string): { id: string } {
    const { changes } = this.#db
      .prepare("DELETE FROM reports WHERE id=?")
      .run(id);
    if (!changes) throw missing();
    return { id };
  }

  close(): void {
    this.#db.close();
  }
}
