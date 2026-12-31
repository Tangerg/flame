import { useLayoutEffect, useRef, useState } from "react";
import { ARTIFACT_SURFACE } from "./artifact-surface";
import { CodeActions, CodeBody, CodeFrame } from "./code-block";
import type { CodeActionLabels } from "../code-actions";
import { Disclosure } from "../basic/disclosure";

/** A secondary text source, optionally formatted on demand from the current record. */
export interface SourceDetailsProps {
  summary: string;
  labels: CodeActionLabels;
  language?: string;
  children: string | (() => string);
}

function SourcePane({
  summary,
  language,
  children,
}: Omit<SourceDetailsProps, "labels">) {
  return (
    <CodeFrame bounded styles={ARTIFACT_SURFACE.source}>
      <CodeBody label={summary} language={language}>
        {typeof children === "function" ? children() : children}
      </CodeBody>
    </CodeFrame>
  );
}

/** Reveals raw text with wrap and copy controls beside its disclosure trigger. */
export function SourceDetails({ labels, ...source }: SourceDetailsProps) {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const details = root.current;
    if (!open || !details) return;
    const observer = new ResizeObserver(() => {
      if (details.matches(":focus-within")) {
        details.scrollIntoView({ block: "nearest", inline: "nearest" });
      }
    });
    observer.observe(details);
    return () => observer.disconnect();
  }, [open]);
  return (
    <Disclosure
      ref={root}
      summary={source.summary}
      open={open}
      onOpenChange={setOpen}
      controls={open && <CodeActions code={source.children} labels={labels} />}
    >
      <SourcePane {...source} />
    </Disclosure>
  );
}
