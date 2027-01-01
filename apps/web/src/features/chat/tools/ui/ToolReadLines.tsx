import { CodeBody, CodeFrame } from "@flame/ui";
import { fileLanguage } from "@/lib/fileKind";

/** The lines a call read, numbered as they are in the file. */
export function ToolReadLines({
  path,
  source,
  start,
}: {
  path: string;
  source: string;
  start: number;
}) {
  return (
    <CodeFrame bounded>
      <CodeBody label={path} language={fileLanguage(path)} firstLine={start}>
        {source}
      </CodeBody>
    </CodeFrame>
  );
}
