import {
  type CSSProperties,
  type RefObject,
  useEffectEvent,
  useLayoutEffect,
} from "react";
import { handoffFocus } from "@flame/ui";
import {
  color,
  font,
  layout,
  radius,
  space,
  surface,
} from "@flame/ui/tokens.stylex";

export const styles = {
  pane: {
    height: "100%",
    minHeight: 0,
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    gap: space.s2,
    padding: layout.compactGutter,
  },
  toolbar: {
    display: "flex",
    alignItems: "center",
    flexWrap: "wrap",
    gap: space.s2,
  },
  terminal: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    backgroundColor: surface.canvas,
    color: color.foreground,
    fontFamily: font.mono,
  },
  start: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    gap: space.s4,
    minHeight: 0,
    overflow: "auto",
    paddingInline: space.s1,
    alignItems: "center",
  },
  screen: {
    flex: "1 1 0",
    minHeight: 0,
    overflow: "hidden",
    display: "grid",
    placeItems: "center",
    borderRadius: radius.sm,
    backgroundColor: surface.canvas,
  },
  image: {
    display: "block",
    width: "100%",
    height: "100%",
    minHeight: 0,
    objectFit: "contain",
    userSelect: "none",
  },
} satisfies Record<string, CSSProperties>;

/** Finish the handoff only if the user hasn't moved to another control. */
export function useLaunchFocus(
  ready: boolean,
  input: () => HTMLElement | null | undefined,
  launch?: RefObject<HTMLElement | null>,
) {
  const focusInput = useEffectEvent(() => {
    const target = input();
    if (!target) return;
    const doc = target.ownerDocument;
    if (doc.activeElement === doc.body) {
      handoffFocus(doc.body, target);
    } else if (launch?.current) {
      handoffFocus(launch.current, target);
    }
  });
  useLayoutEffect(() => {
    if (ready) focusInput();
  }, [ready]);
}

// Keep escaped UTF-8 input below the local socket packet limit.
export function sendText(data: string, send: (chunk: string) => boolean) {
  for (let i = 0; i < data.length;) {
    let end = Math.min(i + 8192, data.length);
    if (end < data.length && /[\uD800-\uDBFF]/u.test(data[end - 1]!)) end--;
    if (!send(data.slice(i, end))) return;
    i = end;
  }
}
