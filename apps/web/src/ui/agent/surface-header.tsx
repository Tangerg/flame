import * as stylex from "@stylexjs/stylex";
import { createContext, use, type ComponentPropsWithoutRef } from "react";
import { closestFindBar } from "@flame/ui";
import { layout, motion, space } from "@flame/ui/tokens.stylex";
import { readingGutter, shell, windowBar } from "./shell.stylex";

const styles = stylex.create({
  bar: {
    // The window moves with it. `globals.css` keeps the controls in it from doing so.
    "--wails-draggable": "drag",
    display: "flex",
    height: windowBar.height,
    flexShrink: 0,
    alignItems: "center",
    gap: space.s2,
    // WebKit does not run a transition of `padding-inline`.
    transitionProperty: "padding-inline-start, padding-inline-end",
    transitionDuration: motion.drawer,
    transitionTimingFunction: motion.easeDrawer,
  },
});

// Beside those buttons the work starts one gap from the edge of the window.
const afterSidebarButton = `calc(${windowBar.afterSidebarButton} - ${shell.gap})`;

const starts = stylex.create({
  free: { "--header-start": "0px" },
  system: { "--header-start": `calc(${layout.windowControlsGutter} - ${shell.gap})` },
  sidebar: { "--header-start": afterSidebarButton },
  // The same button of a narrow window, where the sidebar opens over the work.
  drawer: { "--header-start": afterSidebarButton, transitionProperty: "none" },
});

const ends = stylex.create({
  free: { "--header-end": "0px" },
  dock: { "--header-end": windowBar.dockButtons },
});

/** The buttons of the window in the corner where a header starts, which it makes room for. */
export const HeaderStart = createContext<keyof typeof starts>("free");
/** The buttons of the window in the corner where a header ends. */
export const HeaderEnd = createContext<keyof typeof ends>("free");

const pageEnd = {
  default: `max(${layout.compactGutter}, var(--header-end))`,
  "@media (min-width: 640px)": `max(${layout.pageGutter}, var(--header-end))`,
};

/** Each starts where the text below it does, unless the buttons of the window stand there. */
const places = stylex.create({
  conversation: {
    height: "auto",
    minHeight: windowBar.height,
    paddingInlineStart: `max(${readingGutter.inline}, var(--header-start))`,
    paddingInlineEnd: `max(${readingGutter.inline}, var(--header-end))`,
  },
  page: {
    paddingInlineStart: {
      default: `max(${layout.compactGutter}, var(--header-start))`,
      "@media (min-width: 640px)": `max(${layout.pageGutter}, var(--header-start))`,
    },
    paddingInlineEnd: pageEnd,
  },
  settings: {
    paddingInlineStart: `max(calc(${layout.navigationGutter} + ${space.s2}), var(--header-start))`,
    paddingInlineEnd: pageEnd,
  },
  dock: {
    gap: space.s1,
    paddingInlineStart: `max(calc(${layout.edgeGutter} - ${space.s2}), var(--header-start))`,
    paddingInlineEnd: "var(--header-end)",
  },
});

const CONVERSATION = "data-conversation-header";

/** Whether the element is a part of the conversation's own search, which stands in its header. */
export function inConversationFind(element: Element): boolean {
  return closestFindBar(element)?.closest(`[${CONVERSATION}]`) != null;
}

/** The part of the window's bar over a plane. Without a place it is the bare strip. */
export function AgentSurfaceHeader({
  place,
  ...props
}: Omit<ComponentPropsWithoutRef<"div">, "className" | "style"> & {
  place?: keyof typeof places;
}) {
  const start = use(HeaderStart);
  const end = use(HeaderEnd);
  return (
    <div
      {...props}
      {...(place === "conversation" ? { [CONVERSATION]: "" } : {})}
      {...stylex.props(styles.bar, starts[start], ends[end], place && places[place])}
    />
  );
}
