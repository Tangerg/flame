import type { PropsWithChildren } from "react";
import { isHanText, Prose, type ProseProps } from "@flame/ui";
import { MARKDOWN_ROOT } from "@/ui/atoms/excerpt";

export function MarkdownProse({
  children,
  text,
  scale,
  pending,
}: PropsWithChildren<{ text: string; scale: ProseProps["scale"]; pending?: boolean }>) {
  return (
    <Prose
      {...MARKDOWN_ROOT}
      scale={scale}
      han={isHanText(text)}
      dir="auto"
      aria-busy={pending || undefined}
    >
      {children}
    </Prose>
  );
}
