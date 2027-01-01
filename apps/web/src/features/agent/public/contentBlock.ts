import type { Content, ItemBody, RunCompaction } from "@flame/runtime-client/wire";
import type { LiveText } from "@/lib/liveText";

/** A file reads from the current history or carries its own bytes after rollback. */
export type DraftFile = { kind: "attachment"; label: string } & (
  | { content: Content; data?: undefined }
  | { content: Pick<Content, "name" | "mediaType" | "sha256"> & { ref?: never }; data: string }
);

/** Keep the edited file's identity when its Runtime reference expires. */
export function savedAttachment({ label, content }: DraftFile, data: string): DraftFile {
  const { name, mediaType, sha256 } = content;
  return { kind: "attachment", label, content: { name, mediaType, sha256 }, data };
}

/** Resolve a file for submission or download without consulting a retired history. */
export async function attachmentBytes(
  file: DraftFile,
  read: (content: Content) => Promise<Uint8Array>,
): Promise<Uint8Array> {
  return file.data === undefined ? read(file.content) : Uint8Array.fromBase64(file.data);
}

export type DraftPart =
  | DraftFile
  | { kind: "text"; text: string }
  | { kind: "reference"; label: string; text: string }
  | { kind: "image"; mime: string; data: string; label?: string };

/** What an item holds beside its text. */
export type MediaPart = Exclude<DraftPart, { kind: "text" }>;

export interface AssistantTextSource {
  readonly sessionId: string;
  readonly historyId: string;
  readonly runId: string;
  readonly itemId: string;
  readonly block: number;
}

export type WrittenStatus = "complete" | "incomplete";
export type BlockStatus = "running" | WrittenStatus;

/** What a person is asked, and how it was resolved. It waits until it is. */
export type QuestionBody = Extract<ItemBody, { type: "question" | "planReview" }>;

export type CompactionBlock = {
  kind: "compaction";
  /** Set if the user asked for it. */
  requested?: RunCompaction;
} & (
  | { status: "running"; since: number }
  | { status: "complete"; summary: string }
  | { status: "incomplete" }
);

interface ContentBlockMap {
  text: { kind: "text"; assistant?: AssistantTextSource; itemId?: string } & (
    { status: "running"; text: LiveText } | { status: WrittenStatus; text: string }
  );
  image: { kind: "image"; mime: string; data: string; label?: string; itemId?: string };
  restricted: { kind: "restricted"; part: "reference" | "tool"; itemId: string };
  attachment: DraftFile & { itemId?: string };
  reference: { kind: "reference"; label: string; text: string; itemId?: string };
  tool: { kind: "tool"; itemId: string };
  question: { kind: "question"; itemId: string; body: QuestionBody };
  compaction: CompactionBlock;
}

export type ContentBlock = ContentBlockMap[keyof ContentBlockMap];

/** The words of a text that is no longer being written. */
export function writtenText(block: ContentBlock): string | undefined {
  return block.kind === "text" && block.status !== "running" ? block.text : undefined;
}
