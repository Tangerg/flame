import { MIME } from "../contracts/media";
import { createHash } from "node:crypto";
import { canonicalJSON } from "@flame/backend-sdk";
import {
  schemas,
  type Header,
  type Revision,
  type Provenance,
} from "../contracts/capability";
import type { Format } from "../contracts/content";
import type { Command } from "./command";
import { refusal } from "./refusal";

export function digest(bytes: Uint8Array | string): string {
  return createHash("sha256").update(bytes).digest("hex");
}

export function filename(title: string, extension: string): string {
  const cleaned = title
    .replace(/[\p{Cc}<>:"/\\|?*]/gu, "_")
    .replace(/[. ]+$/u, "");
  let stem = "";
  for (const character of cleaned) {
    if (Buffer.byteLength(stem + character) > 180) break;
    stem += character;
  }
  if (!stem || /^(?:CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])(?:\.|$)/iu.test(stem)) {
    stem = `deliverable${stem ? `-${stem}` : ""}`;
  }
  return `${stem}.${extension}`;
}

export type Origin =
  | { operation: Exclude<Revision["operation"], "restore"> }
  | { operation: "restore"; restored: string };

export function revision(
  input: Origin & {
    command: Command;
    documentId: string;
    title: string;
    format: Format;
    parent?: string;
    bytes: Uint8Array;
    provenance: Provenance;
  },
): Revision {
  const hash = digest(input.bytes);
  const id = digest(
    canonicalJSON({
      command: input.command.id,
      documentId: input.documentId,
      parent: input.parent ?? null,
      hash,
    }),
  );
  return schemas.revision.parse({
    id,
    documentId: input.documentId,
    ...(input.parent ? { parent: input.parent } : {}),
    createdAt: input.command.at,
    author: input.command.author,
    operation: input.operation,
    ...(input.operation === "restore" ? { restored: input.restored } : {}),
    format: input.format,
    sha256: hash,
    size: input.bytes.byteLength,
    provenance: input.provenance,
    native: {
      id,
      filename: filename(input.title, input.format),
      mime: MIME[input.format],
      size: input.bytes.byteLength,
      sha256: hash,
    },
  });
}

export class Document {
  readonly #header: Header;

  constructor(value: Header) {
    this.#header = value;
  }

  static create(title: string, initial: Revision, project?: string): Document {
    if (
      initial.parent ||
      !["create", "import", "copy"].includes(initial.operation)
    ) {
      throw new Error(
        "deliverables: initial revision must create a deliverable",
      );
    }
    return new Document({
      id: initial.documentId,
      title,
      format: initial.format,
      head: initial.id,
      createdAt: initial.createdAt,
      ...(project ? { project } : {}),
    });
  }

  snapshot(): Header {
    return this.#header;
  }

  requireHead(expected: string): void {
    if (this.#header.head !== expected) {
      throw refusal(
        "revision_conflict",
        "the deliverable changed; inspect its current revision before editing",
      );
    }
  }

  revise(next: Revision): Document {
    if (
      !next.parent ||
      next.documentId !== this.#header.id ||
      next.format !== this.#header.format ||
      !["edit", "recalculate", "restore"].includes(next.operation) ||
      next.id === next.parent
    ) {
      throw new Error(
        "deliverables: revision ancestry or format differs from its document",
      );
    }
    this.requireHead(next.parent);
    return new Document({ ...this.#header, head: next.id });
  }
}
