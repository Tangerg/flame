import * as stylex from "@stylexjs/stylex";
import { space, surface } from "@flame/ui/tokens.stylex";
import {
  type ClipboardEventHandler,
  type KeyboardEventHandler,
  type ReactNode,
  type Ref,
  type UIEventHandler,
} from "react";
import { ScrollArea } from "@/ui/index";
import { AgentWorkspaceView } from "@/ui/agent/index";
import { ViewHeader, type ViewHeaderProps } from "@/features/workspace/ui/ViewHeader";
const wl = stylex.create({
  viewport: {
    backgroundColor: surface.canvas,
    backgroundImage: { default: null, ":is([data-paper-texture] *)": surface.texture },
  },
  rows: { paddingBlock: space.s1 },
});

interface Props extends ViewHeaderProps {
  scrollInset?: "rows" | "flush";
  scrollRef?: Ref<HTMLDivElement>;
  // When the scrolled content has no focusable elements (a file viewer), name
  // the region so it is keyboard-focusable and scrollable.
  scrollLabel?: string;
  onScrollKeyDown?: KeyboardEventHandler<HTMLDivElement>;
  onScrollCopy?: ClipboardEventHandler<HTMLDivElement>;
  onScroll?: UIEventHandler<HTMLDivElement>;
  beforeScroll?: ReactNode;
  children: ReactNode;
}

export function WorkspaceViewLayout({
  scrollInset = "rows",
  scrollRef,
  scrollLabel,
  onScrollKeyDown,
  onScrollCopy,
  onScroll,
  beforeScroll,
  children,
  ...header
}: Props) {
  return (
    <AgentWorkspaceView>
      <ViewHeader {...header} />
      {beforeScroll}
      <ScrollArea
        ref={scrollRef}
        tabIndex={scrollLabel ? 0 : undefined}
        role={scrollLabel ? "region" : undefined}
        aria-label={scrollLabel}
        onKeyDown={onScrollKeyDown}
        onCopy={onScrollCopy}
        onScroll={onScroll}
        className={stylex.props(wl.viewport, scrollInset === "rows" && wl.rows).className}
      >
        {children}
      </ScrollArea>
    </AgentWorkspaceView>
  );
}
