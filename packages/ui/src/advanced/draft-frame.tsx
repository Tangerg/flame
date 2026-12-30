import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef, type ReactNode, type RefObject } from "react";
import { useContentVisible } from "../content-visibility";
import { color, motion } from "../tokens.stylex";

const styles = stylex.create({
  frame: {
    position: "relative",
    display: "flex",
    flexDirection: "column",
    justifyContent: "center",
    flexShrink: 0,
    // It moves within the padding around it only, even across a paste or a quick reversal.
    height: "var(--draft-height, auto)",
    minHeight: "calc(var(--draft-height) - 2 * var(--draft-travel, 0px))",
    maxHeight: "calc(var(--draft-height) + 2 * var(--draft-travel, 0px))",
    marginInline: "calc(-1 * var(--draft-inset, 0px))",
    transitionProperty: "height",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
});

/** The text of the editor in a `DraftFrame`, and what stands there while it is empty. */
export const draftText = stylex.create({
  text: {
    flexShrink: 0,
    paddingInline: "var(--draft-inset, 0px)",
    outline: "none",
    overflowY: "auto",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  // It does not size the editor, so a second line would run into the toolbar.
  placeholder: {
    position: "absolute",
    insetBlockStart: 0,
    insetInline: "var(--draft-inset, 0px)",
    overflow: "hidden",
    whiteSpace: "nowrap",
    textOverflow: "ellipsis",
    pointerEvents: "none",
    color: color.foregroundFaint,
    opacity: "var(--draft-placeholder, 1)",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
    transitionTimingFunction: motion.easeOut,
  },
});

/**
 * Holds an editor of the host's own in a `DraftBox` or an edited `SentMessage`. It grows along
 * with the text, and the text scrolls and takes the pointer up to the edge of the surface.
 */
export function DraftFrame({
  editor,
  children,
}: {
  editor: RefObject<HTMLElement | null>;
  children: ReactNode;
}) {
  const frame = useRef<HTMLDivElement>(null);
  const visible = useContentVisible();
  useLayoutEffect(() => {
    const host = frame.current;
    const text = editor.current;
    if (!visible || !host || !text) return;
    // Fit pasted lines before their first paint. Resizing the frame also
    // resizes the transcript, so never write inside its resize pass.
    let pending = 0;
    const schedule = () => {
      if (pending) return;
      pending = requestAnimationFrame(() => {
        pending = 0;
        host.style.setProperty("--draft-height", getComputedStyle(text).height);
      });
    };
    const edits = new MutationObserver(schedule);
    edits.observe(text, {
      subtree: true,
      childList: true,
      characterData: true,
    });
    const resize = new ResizeObserver(schedule);
    resize.observe(text);
    return () => {
      edits.disconnect();
      resize.disconnect();
      cancelAnimationFrame(pending);
      host.style.removeProperty("--draft-height");
    };
  }, [editor, visible]);
  return (
    <div ref={frame} data-slot="draft-frame" {...stylex.props(styles.frame)}>
      {children}
    </div>
  );
}
