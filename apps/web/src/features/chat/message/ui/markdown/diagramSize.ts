import { z } from "zod";
import { type ReadingTypography } from "@/lib/appearance";
import { withLocalStorage } from "@/lib/localStorage";
import { tupleKey } from "@/lib/tupleKey";

const STORAGE_KEY = "flame.diagram-sizes";
const KEEP = 200;

const storedSchema = z.array(z.tuple([z.string(), z.number(), z.number()])).max(KEEP);

export interface DiagramSize {
  readonly width: number;
  readonly height: number;
}

let kept: Map<string, DiagramSize> | undefined;

function sizes(): Map<string, DiagramSize> {
  if (kept) return kept;
  const stored = withLocalStorage((storage) => storage.getItem(STORAGE_KEY));
  let entries: z.infer<typeof storedSchema> = [];
  try {
    entries = storedSchema.parse(JSON.parse(stored ?? "[]"));
  } catch {
    // Without them a diagram makes its own room once more.
  }
  return (kept = new Map(entries.map(([key, width, height]) => [key, { width, height }])));
}

/** Short enough to keep hundreds. Two sources that share one get the wrong room for a moment. */
function sourceKey(
  code: string,
  { fontFamily, fontFamilyMono, fontSize }: ReadingTypography,
): string {
  const source = tupleKey(code, fontFamily, fontFamilyMono, String(fontSize));
  let hash = 0x811c9dc5;
  for (let at = 0; at < source.length; at++) {
    hash = Math.imul(hash ^ source.charCodeAt(at), 0x01000193);
  }
  return `${(hash >>> 0).toString(36)}.${source.length.toString(36)}`;
}

/** The size a diagram had when it was last drawn, in this window or an earlier one. */
export function knownDiagramSize(
  code: string,
  typography: ReadingTypography,
): DiagramSize | undefined {
  return sizes().get(sourceKey(code, typography));
}

export function keepDiagramSize(
  code: string,
  typography: ReadingTypography,
  { width, height }: DiagramSize,
): void {
  const known = sizes();
  const key = sourceKey(code, typography);
  const before = known.get(key);
  if (before?.width === width && before.height === height) return;
  known.delete(key);
  known.set(key, { width, height });
  for (const oldest of known.keys()) {
    if (known.size <= KEEP) break;
    known.delete(oldest);
  }
  const stored = Array.from(known, ([key, { width, height }]) => [key, width, height]);
  withLocalStorage((storage) => storage.setItem(STORAGE_KEY, JSON.stringify(stored)));
}
