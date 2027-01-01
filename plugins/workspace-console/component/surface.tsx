import { type CSSProperties, useEffectEvent, useLayoutEffect } from "react";
import { handoffFocus } from "@flame/ui";
import {
  color,
  fontSize,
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
  terminal: {
    display: "flex",
    flexDirection: "column",
    flex: 1,
    minWidth: 0,
    minHeight: 0,
    gap: space.s2,
  },
  stage: { position: "relative", flex: "1 1 0", minHeight: 0 },
  wait: {
    position: "absolute",
    insetBlockStart: 0,
    insetInlineStart: 0,
    margin: 0,
    color: color.muted,
  },
  finder: {
    position: "absolute",
    insetBlockStart: 0,
    insetInlineEnd: space.s2,
    maxWidth: "100%",
  },
  ended: {
    display: "flex",
    alignItems: "center",
    justifyContent: "space-between",
    gap: space.s2,
    minHeight: layout.controlHeightSm,
    color: color.muted,
    fontSize: fontSize.uiSm,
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

/** Takes the focus only if nobody has it. */
export function useLaunchFocus(
  ready: boolean,
  input: () => HTMLElement | null,
) {
  const focusInput = useEffectEvent(() => {
    const target = input();
    const body = target?.ownerDocument.body;
    if (body && body === body.ownerDocument.activeElement) {
      handoffFocus(body, target);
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
