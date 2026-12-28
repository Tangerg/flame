import {
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
  type PointerEvent,
} from "react";
import {
  useTranslator,
  type SessionComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { ButtonPrimitive, ScrollShadow, Tooltip } from "@flame/ui";
import {
  color,
  fontSize,
  leading,
  motion,
  radius,
  space,
  weight,
} from "@flame/ui/tokens.stylex";
import { en } from "./locales/en";
import { de } from "./locales/de";
import { es } from "./locales/es";
import { fr } from "./locales/fr";
import { ja } from "./locales/ja";
import { ko } from "./locales/ko";
import { zh } from "./locales/zh";
import { zhTW } from "./locales/zh-TW";

const catalogs = { en, de, es, fr, ja, ko, zh, "zh-TW": zhTW };
const styles = {
  rail: {
    pointerEvents: "auto",
    width: space.s9,
    maxHeight: "min(100%, 70vh, 40rem)",
    overscrollBehavior: "contain",
    scrollPaddingBlock: space.s10,
  },
  target: {
    display: "flex",
    alignItems: "center",
    width: "100%",
    height: space.s2_5,
    paddingInlineStart: space.s1,
    cursor: "pointer",
    borderRadius: space.s1,
  },
  mark: {
    height: space.s0_5,
    width: space.s7,
    borderRadius: space.s1,
    borderBlockStart: `${space.s0_5} solid currentColor`,
    color: color.muted,
    opacity: 0.45,
    transformOrigin: "left",
    transform: "scaleX(0.35)",
    pointerEvents: "none",
    transition: `transform ${motion.fast} ${motion.easeOut}, opacity ${motion.instant} ${motion.easeOut}, color ${motion.instant} ${motion.easeOut}`,
  },
  current: {
    transform: "scaleX(0.5)",
    color: color.foreground,
    opacity: 0.8,
  },
  expanded: { color: color.foreground, opacity: 1 },
  preview: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr) auto",
    columnGap: space.s3,
    rowGap: space.s1_5,
    width: "19rem",
    borderRadius: radius.lg,
    padding: space.s3,
    fontSize: fontSize.uiSm,
    textAlign: "start",
    lineHeight: leading.body,
  },
  question: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 2,
    overflow: "hidden",
    fontWeight: weight.semibold,
    fontSize: fontSize.uiMd,
    color: color.foreground,
  },
  position: {
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
  answer: {
    gridColumn: "1 / -1",
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    overflow: "hidden",
    color: color.muted,
  },
} satisfies Record<string, CSSProperties>;

const PREVIEW_WIDTHS = [
  "scaleX(1)",
  "scaleX(0.8)",
  "scaleX(0.6)",
  "scaleX(0.45)",
];

// Stay near the reveal inset even on tall screens with several short turns in view.
const READING_INSET = 56;
const SCROLL_EDGE_TOLERANCE = 1;

type Turn = { id: string; question: string; answer?: string };

function previewText(message: TranscriptRailMessage) {
  for (const block of message.text) {
    const text = block
      .slice(0, 1024)
      .replace(/```[\s\S]*?(?:```|$)/g, " ")
      .replace(/^\|.*\|[ \t]*\r?\n\|[-: |]+\|[ \t]*$/gm, "")
      .replace(/^\|(.+)\|[ \t]*$/gm, (_, row: string) =>
        row.trim().replace(/[ \t]*\|[ \t]*/g, " · "),
      )
      .replace(/^(?:#{1,6}|[-*+>])[ \t]+/gm, "")
      .replace(/!?\[([^\]\n]+)\]\([^)\n]+\)/g, "$1")
      .replace(/\*\*|`/g, "")
      .replace(/\s+/g, " ")
      .trim();
    if (text) return text;
  }
}

function conversationTurns(messages: readonly TranscriptRailMessage[]) {
  const turns: Turn[] = [];
  for (const message of messages) {
    const turn = turns.at(-1);
    if (message.role === "user" || !turn) {
      turns.push({ id: message.id, question: previewText(message) ?? "" });
    } else if (message.role === "assistant") {
      turn.answer = previewText(message) || turn.answer;
    }
  }
  return turns;
}

function readCurrentTurn(
  navigation: TranscriptRailInput["navigation"],
  turnIds: readonly string[],
): string | null {
  const { positions, contentLength, scroll, viewportLength } =
    navigation.readLayout(turnIds);
  if (viewportLength <= 0) return null;
  // The last turn may be visible below the reading line once the scroll position is clamped.
  if (contentLength - scroll - viewportLength <= SCROLL_EDGE_TOLERANCE)
    return positions.at(-1)?.id ?? null;
  if (scroll <= SCROLL_EDGE_TOLERANCE) return positions[0]?.id ?? null;
  const readingLine = scroll + Math.min(READING_INSET, viewportLength / 2);
  return (
    (positions.findLast(({ top }) => top <= readingLine) ?? positions[0])?.id ??
    null
  );
}

function useCurrentTurn(
  navigation: TranscriptRailInput["navigation"],
  turnKeys: string,
) {
  const [current, setCurrent] = useState<string | null>(null);
  useEffect(() => {
    const turnIds = turnKeys ? turnKeys.split("\n") : [];
    let frame = 0;
    const update = () => {
      frame = 0;
      setCurrent(readCurrentTurn(navigation, turnIds));
    };
    const stop = navigation.subscribeLayout(() => {
      if (!frame) frame = requestAnimationFrame(update);
    });
    update();
    return () => {
      stop();
      if (frame) cancelAnimationFrame(frame);
    };
  }, [navigation, turnKeys]);
  return current;
}

function markerForKey(event: KeyboardEvent<HTMLDivElement>) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const button = event.target;
  if (!(button instanceof HTMLButtonElement)) return;
  const strip = event.currentTarget;
  const markers = Array.from(strip.querySelectorAll("button"));
  const index = markers.indexOf(button);
  let next: number;
  switch (event.key) {
    case "ArrowUp":
      next = index - 1;
      break;
    case "ArrowDown":
      next = index + 1;
      break;
    case "Home":
      next = 0;
      break;
    case "End":
      next = markers.length - 1;
      break;
    case "PageUp":
    case "PageDown": {
      const page = Math.max(
        1,
        Math.floor(strip.clientHeight / button.offsetHeight) - 1,
      );
      next = index + (event.key === "PageUp" ? -page : page);
      break;
    }
    default:
      return;
  }
  return markers[Math.max(0, Math.min(next, markers.length - 1))];
}

function followReadingPosition(strip: HTMLElement) {
  if (strip.matches(":hover") || strip.querySelector(":focus-visible")) return;
  strip
    .querySelector<HTMLElement>('[aria-current="location"]')
    ?.scrollIntoView({ block: "nearest" });
}

function markerAt(strip: HTMLElement, clientY: number) {
  const { left, top, width, bottom } = strip.getBoundingClientRect();
  const target = strip.ownerDocument.elementFromPoint(
    left + width / 2,
    Math.max(top, Math.min(clientY, bottom - 1)),
  );
  if (target instanceof HTMLButtonElement && strip.contains(target))
    return target;
}

export function TurnNavigation({
  input,
  locale,
}: SessionComponentProps<TranscriptRailInput>) {
  if (!input) return null;
  return <TurnRail transcript={input} locale={locale} />;
}

function TurnRail({
  transcript,
  locale,
}: {
  transcript: TranscriptRailInput;
  locale: string;
}) {
  const { messages, navigation } = transcript;
  const t = useTranslator(catalogs, locale);
  const rail = useRef<HTMLDivElement>(null);
  const keyboard = useRef(false);
  const pointer = useRef<number | null>(null);
  const scrubbed = useRef<HTMLButtonElement | null>(null);
  const markerPrefix = useId();
  const [preview, setPreview] = useState<{ id: string; open: boolean } | null>(
    null,
  );
  const [focus, setFocus] = useState<string | null>(null);
  const turns = useMemo(() => conversationTurns(messages), [messages]);
  const current = useCurrentTurn(
    navigation,
    turns.map(({ id }) => id).join("\n"),
  );
  const previewIndex = turns.findIndex(({ id }) => id === preview?.id);
  const highlighted = preview?.open ? previewIndex : -1;
  const turn = turns[previewIndex];
  const tabStop = focus ?? current ?? turns[0]?.id;

  function previewTurn(id: string | null) {
    // Keep the last turn and its anchor in place while the shared preview fades out.
    setPreview((old) =>
      id === null ? old && { ...old, open: false } : { id, open: true },
    );
  }

  function startDrag(event: PointerEvent<HTMLButtonElement>, id: string) {
    if (!event.isPrimary || event.button !== 0) return;
    scrubbed.current = null;
    if (event.pointerType === "touch") return;
    keyboard.current = false;
    pointer.current = event.pointerId;
    event.currentTarget.setPointerCapture(event.pointerId);
    previewTurn(id);
  }

  function scrub(event: PointerEvent<HTMLButtonElement>) {
    if (!rail.current || event.pointerId !== pointer.current) return;
    const next = markerAt(rail.current, event.clientY);
    if (
      !next?.dataset.turnId ||
      next === (scrubbed.current ?? event.currentTarget)
    )
      return;
    scrubbed.current = next;
    previewTurn(next.dataset.turnId);
    navigation.reveal(next.dataset.turnId, { instant: true });
  }

  function endDrag(event: PointerEvent<HTMLButtonElement>) {
    if (event.pointerId !== pointer.current) return;
    // WebKit can deliver the final position only on release.
    if (event.type === "pointerup") scrub(event);
    pointer.current = null;
    const { currentTarget, clientX, clientY } = event;
    if (event.type !== "pointerup" || !scrubbed.current) {
      previewTurn(null);
      return;
    }
    if (currentTarget.matches(":focus"))
      scrubbed.current.focus({ preventScroll: true });
    const under = currentTarget.ownerDocument.elementFromPoint(
      clientX,
      clientY,
    );
    if (!rail.current?.contains(under)) previewTurn(null);
  }

  useLayoutEffect(() => {
    const strip = rail.current;
    if (!strip) return;
    const observer = new ResizeObserver(() => followReadingPosition(strip));
    // Closing Find can replace the list during a row's resize pass. Start
    // after that pass and follow every size of a growing composer.
    const frame = requestAnimationFrame(() => observer.observe(strip));
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
    };
  }, [current, turns.length]);

  if (turns.length < 2) return null;

  return (
    <ScrollShadow
      ref={rail}
      hideScrollBar
      role="toolbar"
      aria-label={t("title")}
      aria-orientation="vertical"
      tabIndex={-1}
      style={styles.rail}
      onKeyDown={(event) => {
        const target = markerForKey(event);
        if (!target) return;
        event.preventDefault();
        keyboard.current = true;
        // At either end the focused mark may have scrolled away without losing focus.
        if (target === event.target) previewTurn(target.dataset.turnId ?? null);
        else target.focus({ preventScroll: true });
        target.scrollIntoView({ block: "nearest" });
      }}
      onWheel={() => {
        keyboard.current = false;
      }}
      onMouseLeave={({ currentTarget }) => followReadingPosition(currentTarget)}
      onBlur={({ currentTarget, relatedTarget }) => {
        if (!currentTarget.contains(relatedTarget))
          followReadingPosition(currentTarget);
      }}
    >
      <Tooltip
        delay={highlighted >= 0 ? 0 : 80}
        closeDelay={0}
        open={highlighted >= 0}
        triggerId={turn ? markerPrefix + previewIndex : null}
        // Home and End can scroll another trigger under a stationary pointer.
        canOpen={(trigger) => !keyboard.current || trigger.matches(":focus")}
        onOpenChange={(open, trigger) => {
          if (pointer.current !== null) return;
          previewTurn(
            open ? (trigger?.getAttribute("data-turn-id") ?? null) : null,
          );
        }}
      >
        {turns.map(({ id, question }, index) => {
          const active = id === current;
          const width =
            highlighted < 0
              ? undefined
              : PREVIEW_WIDTHS[Math.abs(index - highlighted)];
          const position = t("message", { position: index + 1 });
          return (
            <ButtonPrimitive
              key={id}
              id={markerPrefix + index}
              data-focus-inset=""
              data-turn-id={id}
              style={styles.target}
              aria-label={question ? `${position} · ${question}` : position}
              aria-current={active ? "location" : undefined}
              tabIndex={id === tabStop ? 0 : -1}
              onPointerDownCapture={(event) => startDrag(event, id)}
              onPointerMove={(event) => {
                // WebKit also sends a move with no displacement after a keyboard scroll.
                if (keyboard.current && (event.movementX || event.movementY)) {
                  keyboard.current = false;
                  previewTurn(id);
                }
                scrub(event);
              }}
              onPointerUp={endDrag}
              onPointerCancel={endDrag}
              onLostPointerCapture={endDrag}
              onFocus={(event) => {
                keyboard.current =
                  event.currentTarget.matches(":focus-visible");
                setFocus(id);
              }}
              onBlur={() => setFocus(null)}
              onClick={(event) => {
                // A drag releases its click on the marker that captured the pointer.
                if (event.detail && scrubbed.current) {
                  scrubbed.current = null;
                  return;
                }
                navigation.reveal(id);
              }}
            >
              <span
                aria-hidden
                style={{
                  ...styles.mark,
                  ...(active && styles.current),
                  ...(width && { transform: width }),
                  ...(index === highlighted && styles.expanded),
                }}
              />
            </ButtonPrimitive>
          );
        })}
        {turn && (
          <Tooltip.Content placement="right" offset={4} style={styles.preview}>
            <span dir="auto" style={styles.question}>
              {turn.question || t("message", { position: previewIndex + 1 })}
            </span>
            <span dir="ltr" style={styles.position}>
              {previewIndex + 1} / {turns.length}
            </span>
            {turn.answer && (
              <span dir="auto" style={styles.answer}>
                {turn.answer}
              </span>
            )}
          </Tooltip.Content>
        )}
      </Tooltip>
    </ScrollShadow>
  );
}
