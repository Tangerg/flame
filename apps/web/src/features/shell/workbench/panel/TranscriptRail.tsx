import { onResize } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import * as stylex from "@stylexjs/stylex";
import { useLayoutEffect, useRef } from "react";
import { Slot } from "@/extensions/host/Slot";
import { retainDraftFocus } from "@/ui/agent/index";

// From here on it stands clear of the text.
const ROOM_PX = 928;

const styles = stylex.create({
  place: { position: "absolute", inset: 0, pointerEvents: "none" },
  rail: {
    position: "absolute",
    insetInlineStart: space.s2,
    insetBlock: space.s6,
    display: { default: "none", ":is([data-rail-room] > *)": "flex" },
    flexDirection: "column",
    justifyContent: "center",
    alignItems: "center",
    pointerEvents: "none",
    width: space.s10,
  },
});

/** What leads through a transcript, in the free room beside its text. */
export function TranscriptRail() {
  const placeRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const place = placeRef.current!;
    return onResize([place], () => {
      const hasRoom = place.clientWidth >= ROOM_PX;
      return () => {
        place.toggleAttribute("data-rail-room", hasRoom);
      };
    });
  }, []);
  return (
    <div ref={placeRef} {...stylex.props(styles.place)}>
      <div {...stylex.props(styles.rail)} onMouseDown={retainDraftFocus}>
        <Slot name="chat.transcript.rail" />
      </div>
    </div>
  );
}
