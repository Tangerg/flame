import { CodeBody, CodeFrame } from "@flame/ui";
import { resultFrame } from "@/features/chat/tools/ui/resultFrame";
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
  const text = source.replace(/\n$/, "");
  const end = start + text.split("\n").length - 1;
  return (
    <CodeFrame bounded styles={resultFrame.size}>
      <CodeBody label={path} language={fileLanguage(path)} lineRange={{ start, end }}>
        {text}
      </CodeBody>
    </CodeFrame>
  );
}
