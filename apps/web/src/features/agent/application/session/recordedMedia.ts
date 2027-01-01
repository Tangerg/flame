import type { Block } from "@flame/runtime-client/wire";
import type { MediaPart } from "@/features/agent/public/contentBlock";

export type RecordedMedia = ReadonlyMap<string, MediaPart>;

/** What a block refers to. Reading an item also reads all of its media. */
export function mediaPart(
  media: RecordedMedia,
  { content }: Extract<Block, { kind: "image" | "attachment" }>,
): MediaPart {
  const part = media.get(content.ref);
  if (!part) throw new Error("the content of a recorded item is missing");
  return part;
}
