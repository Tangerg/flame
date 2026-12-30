import * as stylex from "@stylexjs/stylex";
import { useEffect, useState } from "react";
import type { DocumentOptions } from "./markdown-renderer";
import { DocumentBody } from "../basic/records";
import { isHanText } from "./typesetting";

type Renderers = typeof import("./markdown-renderer");

const styles = stylex.create({
  // As written, a text takes about the room it needs once it is laid out.
  waiting: { visibility: "hidden" },
  written: { whiteSpace: "pre-wrap" },
});

let arrived: Renderers | undefined;

const request = async () => (arrived ??= await import("./markdown-renderer"));

/** The parser is large, so it comes with the first text that needs it. */
function useRenderers(): Renderers | "waiting" | "unavailable" {
  const [state, setState] = useState<Renderers | "waiting" | "unavailable">(
    () => arrived ?? "waiting",
  );
  useEffect(() => {
    if (state !== "waiting") return;
    let shown = true;
    request().then(
      (renderers) => shown && setState(renderers),
      (error: unknown) => {
        if (shown) setState("unavailable");
        reportError(error);
      },
    );
    return () => {
      shown = false;
    };
  }, [state]);
  return state;
}

export interface MarkdownProps extends DocumentOptions {
  /** `sm` is for a text within a record, `md` for a page to read. */
  size?: "sm" | "md";
}

/** A text that somebody wrote in Markdown, laid out as they meant it. */
export function Markdown({ size, children, ...options }: MarkdownProps) {
  const renderers = useRenderers();
  return (
    <DocumentBody han={isHanText(children)} size={size}>
      {typeof renderers === "object" ? (
        <renderers.MarkdownDocument {...options}>
          {children}
        </renderers.MarkdownDocument>
      ) : (
        <p
          {...stylex.props(
            styles.written,
            renderers === "waiting" && styles.waiting,
          )}
        >
          {children}
        </p>
      )}
    </DocumentBody>
  );
}

/** Emphasis and code in a line of text. Everything else in it stays as written. */
export function InlineMarkdown({ children }: { children: string }) {
  const renderers = useRenderers();
  if (typeof renderers === "object") {
    return <renderers.MarkdownLine>{children}</renderers.MarkdownLine>;
  }
  return (
    <span {...stylex.props(renderers === "waiting" && styles.waiting)}>
      {children}
    </span>
  );
}
