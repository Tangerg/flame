import {
  type HTMLAttributes,
  type MouseEvent,
  type Ref,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import type { Translate } from "@flame/component-sdk";
import { handoffFocus, isImeKey } from "@flame/ui";
import type { Frame, Input } from "./channel";
import { sendText, styles } from "./surface";

type Send = (input: Input) => boolean;

type Position = { x: number; y: number; width: number; height: number };

// The picture is centred in the element and scaled to fit it.
function positionOn(page: Frame, event: MouseEvent): Position | null {
  const rect = event.currentTarget.getBoundingClientRect();
  const scale = Math.min(rect.width / page.width, rect.height / page.height);
  if (scale <= 0) return null;
  const x =
    (event.clientX - rect.left - (rect.width - page.width * scale) / 2) / scale;
  const y =
    (event.clientY - rect.top - (rect.height - page.height * scale) / 2) /
    scale;
  return x >= 0 && y >= 0 && x < page.width && y < page.height
    ? { x, y, width: page.width, height: page.height }
    : null;
}

function modifiers(event: {
  altKey: boolean;
  ctrlKey: boolean;
  metaKey: boolean;
  shiftKey: boolean;
}) {
  return (
    Number(event.altKey) |
    (Number(event.ctrlKey) << 1) |
    (Number(event.metaKey) << 2) |
    (Number(event.shiftKey) << 3)
  );
}

/** Passes the reader's pointer and keys on the picture of a page to that page. */
export function useRemoteInput({
  page,
  send,
  onLeave,
}: {
  page: Frame | undefined;
  send: Send;
  /** The reader takes the keys back from the page. */
  onLeave(): void;
}) {
  const [isPicking, pick] = useState(false);
  const keyboard = useRef<HTMLTextAreaElement>(null);
  const attachKeyboard = useCallback((field: HTMLTextAreaElement | null) => {
    if (!field) return;
    keyboard.current = field;
    return () => {
      keyboard.current = null;
      const owner = field.ownerDocument;
      if (owner.activeElement !== field) return;
      queueMicrotask(() => {
        if (owner.activeElement === owner.body) {
          handoffFocus(owner.body, keyboard.current);
        }
      });
    };
  }, []);
  const lastClick = useRef<
    | { x: number; y: number; time: number; button: number; count: number }
    | undefined
  >(undefined);
  const drag = useRef<
    (Position & { document: number; button: number }) | undefined
  >(undefined);
  useEffect(() => {
    drag.current = undefined;
    lastClick.current = undefined;
    pick(false);
  }, [page?.document, page?.width, page?.height]);

  const handlers: HTMLAttributes<HTMLElement> = {
    onContextMenu(event) {
      if (page) event.preventDefault();
    },
    onPointerDown(event) {
      const position = page && positionOn(page, event);
      if (!position || ![0, 2].includes(event.button)) return;
      event.preventDefault();
      if (isPicking) {
        send({ type: "inspect", ...position, document: page.document });
        pick(false);
        return;
      }
      keyboard.current?.focus({ preventScroll: true });
      event.currentTarget.setPointerCapture(event.pointerId);
      const prev = lastClick.current;
      const count =
        prev &&
        prev.button === event.button &&
        event.timeStamp - prev.time < 450 &&
        Math.hypot(prev.x - position.x, prev.y - position.y) < 5
          ? Math.min(3, prev.count + 1)
          : 1;
      lastClick.current = {
        ...position,
        time: event.timeStamp,
        button: event.button,
        count,
      };
      drag.current = {
        ...position,
        document: page.document,
        button: event.button,
      };
      send({
        type: "down",
        ...drag.current,
        modifiers: modifiers(event),
        buttons: event.button === 2 ? 2 : 1,
        count,
      });
    },
    onPointerMove(event) {
      const position = page && positionOn(page, event);
      if (!position || isPicking) return;
      if (drag.current) drag.current = { ...drag.current, ...position };
      send({
        type: "move",
        ...position,
        document: page.document,
        modifiers: modifiers(event),
        buttons: drag.current ? (drag.current.button === 2 ? 2 : 1) : 0,
        count: 0,
      });
    },
    onLostPointerCapture(event) {
      if (!drag.current) return;
      send({
        type: "up",
        ...drag.current,
        modifiers: modifiers(event),
        buttons: 0,
        count: lastClick.current?.count ?? 1,
      });
      drag.current = undefined;
    },
    onWheel(event) {
      const position = page && positionOn(page, event);
      if (!position) return;
      const scale =
        event.deltaMode === 1 ? 16 : event.deltaMode === 2 ? page.height : 1;
      send({
        type: "scroll",
        document: page.document,
        ...position,
        dx: event.deltaX * scale,
        dy: event.deltaY * scale,
        modifiers: modifiers(event),
      });
    },
    onKeyDown(event) {
      if (
        !page ||
        event.target !== keyboard.current ||
        isImeKey(event.nativeEvent) ||
        event.key === "Process" ||
        event.key === "Dead"
      ) {
        return;
      }
      if (
        (event.shiftKey && event.key === "Escape") ||
        ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "l")
      ) {
        event.preventDefault();
        onLeave();
        return;
      }
      if (
        event.metaKey ||
        event.ctrlKey ||
        ["Meta", "Control", "Alt", "Shift"].includes(event.key)
      ) {
        return;
      }
      event.preventDefault();
      send({
        type: "key",
        document: page.document,
        key: event.key,
        data: event.code,
        modifiers: modifiers(event),
      });
    },
    onPaste(event) {
      if (!page || event.target !== keyboard.current) return;
      event.preventDefault();
      sendText(event.clipboardData.getData("text/plain"), (data) =>
        send({ type: "text", document: page.document, data }),
      );
    },
  };
  return { isPicking, pick, attachKeyboard, handlers };
}

/** The picture of a page, and the hidden field that takes the keys meant for it. */
export function RemotePage({
  page,
  keyboard,
  send,
  t,
}: {
  page: Frame;
  keyboard: Ref<HTMLTextAreaElement>;
  send: Send;
  t: Translate;
}) {
  return (
    <>
      <textarea
        key={page.document}
        ref={keyboard}
        aria-label={t("previewKeys")}
        style={{
          position: "absolute",
          opacity: 0,
          width: 1,
          height: 1,
          padding: 0,
          border: 0,
          pointerEvents: "none",
        }}
        autoCapitalize="none"
        autoComplete="off"
        spellCheck={false}
        onCompositionEnd={(event) => {
          if (event.data) {
            send({ type: "text", data: event.data, document: page.document });
          }
          event.currentTarget.value = "";
        }}
      />
      <img
        src={"data:image/jpeg;base64," + page.data}
        alt={page.title || t("preview")}
        draggable={false}
        style={styles.image}
      />
    </>
  );
}
