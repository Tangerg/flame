import * as stylex from "@stylexjs/stylex";
import {
  type ClipboardEventHandler,
  type KeyboardEventHandler,
  type ReactNode,
  type Ref,
  type UIEventHandler,
} from "react";
import { clsx } from "clsx";
import { edge } from "@flame/ui/tokens.stylex";
const styles = stylex.create({
  port: { minHeight: 0, flex: 1, overflowY: "auto", overscrollBehavior: "contain" },
  // Content clips at the padding edge, before the inset focus perimeter.
  focusable: {
    borderWidth: edge.focusInset,
    borderStyle: "solid",
    borderColor: "transparent",
  },
});

interface Props {
  className?: string;
  children: ReactNode;
  ref?: Ref<HTMLDivElement>;
  tabIndex?: number;
  role?: string;
  "aria-label"?: string;
  onKeyDown?: KeyboardEventHandler<HTMLDivElement>;
  onCopy?: ClipboardEventHandler<HTMLDivElement>;
  onScroll?: UIEventHandler<HTMLDivElement>;
}

export function ScrollArea({ className, children, ref, ...attributes }: Props) {
  const styled = stylex.props(styles.port, attributes.tabIndex !== undefined && styles.focusable);
  return (
    <div ref={ref} {...attributes} {...styled} className={clsx(styled.className, className)}>
      {children}
    </div>
  );
}
