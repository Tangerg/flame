import { type Ref, type RefObject } from "react";
import { type FileVersion } from "@flame/runtime-client/wire";
import { quoteSourceProps } from "@flame/ui";
import { PierreFile } from "@/lib/highlight/PierreFile";
import { fileReferenceProps } from "@/features/workspace/public/fileReference";
export function FileView({
  path,
  content,
  version,
  sessionId,
  startLine,
  endLine,
  targetLine,
  intent,
  shouldCenterTarget,
  ref,
  selectionContentRef,
  sourceScrollRef,
}: {
  path: string;
  content: string;
  version: FileVersion;
  sessionId?: string;
  startLine: number;
  endLine: number;
  targetLine: number;
  intent: object | null;
  shouldCenterTarget: () => boolean;
  ref?: Ref<HTMLDivElement>;
  selectionContentRef: RefObject<Element | null>;
  sourceScrollRef: RefObject<HTMLElement | null>;
}) {
  return (
    <div ref={ref} {...quoteSourceProps({ kind: "file", path })} {...fileReferenceProps(version, sessionId)}>
      <PierreFile
        path={path}
        source={content}
        lineRange={{ start: startLine, end: endLine }}
        targetLine={targetLine}
        intent={intent}
        shouldCenterTarget={shouldCenterTarget}
        selectionContentRef={selectionContentRef}
        sourceScrollRef={sourceScrollRef}
      />
    </div>
  );
}
