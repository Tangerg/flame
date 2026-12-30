import { createContext, use, type ReactNode } from "react";
import type { CodeActionLabels } from "./code-actions";
import type { CalloutKind } from "./markdown-syntax";

/** What the application says around a text that somebody wrote in Markdown. */
export interface MarkdownLabels {
  callout: Readonly<Record<CalloutKind, string>>;
  code: Readonly<CodeActionLabels>;
  codeBlock: string;
  table: string;
  /** Stands for an image that is part of the text and is not shown. */
  image: string;
  footnotes: string;
  backReference(reference: string): string;
}

const Labels = createContext<MarkdownLabels | null>(null);

export function MarkdownLabelsProvider({
  labels,
  children,
}: {
  labels: MarkdownLabels;
  children: ReactNode;
}) {
  return <Labels value={labels}>{children}</Labels>;
}

export function useMarkdownLabels(): MarkdownLabels {
  const labels = use(Labels);
  if (!labels) throw new Error("markdown labels provider is missing");
  return labels;
}
