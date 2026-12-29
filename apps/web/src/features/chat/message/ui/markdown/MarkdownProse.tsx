import type { PropsWithChildren } from "react";
import { isHanText } from "@flame/ui";
import { MARKDOWN_COPY_ROOT } from "./markdownSelectionCopy";

export function MarkdownProse({
  children,
  text,
  pending,
}: PropsWithChildren<{ text: string; pending?: boolean }>) {
  return (
    <div
      {...MARKDOWN_COPY_ROOT}
      className="md"
      data-prose=""
      data-han={isHanText(text) ? "" : undefined}
      dir="auto"
      aria-busy={pending || undefined}
    >
      {children}
    </div>
  );
}
