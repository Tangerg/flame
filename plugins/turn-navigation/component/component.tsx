import {
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
  type KeyboardEvent,
} from "react";
import {
  useTranslator,
  type SessionComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { ButtonPrimitive, Tooltip } from "@flame/ui";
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
    overflowY: "auto",
    overscrollBehavior: "contain",
    scrollbarWidth: "none",
    width: "100%",
    maxHeight: "80%",
  },
  target: {
    display: "flex",
    alignItems: "center",
    width: "100%",
    height: space.s3,
    paddingInlineStart: space.s3_5,
    cursor: "pointer",
    borderRadius: space.s1_5,
  },
  mark: {
    height: space.s0_5,
    width: space.s4,
    borderRadius: space.s1,
    backgroundColor: color.foreground,
    transformOrigin: "left",
    transform: "scaleX(0.4)",
    opacity: 0.26,
    pointerEvents: "none",
    transition: `transform ${motion.fast} ${motion.easeOut}, opacity ${motion.fast} ${motion.easeOut}`,
  },
  current: { transform: "scaleX(0.8)", opacity: 0.88 },
  nearby: { transform: "scaleX(0.6)", opacity: 0.5 },
  expanded: { transform: "scaleX(1)", opacity: 1 },
  preview: {
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: space.s1,
    maxWidth: "20rem",
    borderRadius: radius.lg,
    padding: space.s2_5,
    fontSize: fontSize.uiSm,
    textAlign: "start",
    lineHeight: leading.body,
  },
  question: {
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    fontWeight: weight.medium,
    color: color.foreground,
  },
  answer: {
    display: "-webkit-box",
    WebkitBoxOrient: "vertical",
    WebkitLineClamp: 3,
    overflow: "hidden",
    color: color.foregroundSoft,
  },
} satisfies Record<string, CSSProperties>;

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

function navigateMarkers(event: KeyboardEvent<HTMLDivElement>) {
  const button = event.target;
  if (!(button instanceof HTMLButtonElement)) return;
  const rail = event.currentTarget;
  let target;
  switch (event.key) {
    case "ArrowUp":
      target = button.previousElementSibling;
      break;
    case "ArrowDown":
      target = button.nextElementSibling;
      break;
    case "Home":
      target = rail.firstElementChild;
      break;
    case "End":
      target = rail.lastElementChild;
      break;
    default:
      return;
  }
  event.preventDefault();
  if (target instanceof HTMLElement) target.focus();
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
  const [preview, setPreview] = useState<string | null>(null);
  const [focus, setFocus] = useState<string | null>(null);
  const turns = useMemo(() => conversationTurns(messages), [messages]);
  const current = useCurrentTurn(
    navigation,
    turns.map(({ id }) => id).join("\n"),
  );
  const highlighted = turns.findIndex(({ id }) => id === preview);
  const tabStop = focus ?? current ?? turns[0]?.id;

  useLayoutEffect(() => {
    const strip = rail.current;
    if (!strip) return;
    const observer = new ResizeObserver(() => {
      if (strip.matches(":hover, :focus-within")) return;
      const item = strip.querySelector<HTMLElement>(
        '[aria-current="location"]',
      );
      item?.scrollIntoView({ block: "nearest", inline: "nearest" });
    });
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
    <div
      role="toolbar"
      aria-label={t("title")}
      aria-orientation="vertical"
      ref={rail}
      style={styles.rail}
      onKeyDown={navigateMarkers}
      onWheel={() => {
        keyboard.current = false;
      }}
    >
      {turns.map(({ id, question, answer }, index) => {
        const active = id === current;
        const near = highlighted !== -1 && Math.abs(index - highlighted) === 1;
        const position = t("message", { position: index + 1 });
        return (
          <Tooltip
            key={id}
            delay={preview ? 0 : 80}
            closeDelay={0}
            open={id === preview}
            // Home and End can scroll another trigger under a stationary pointer.
            canOpen={(trigger) =>
              !keyboard.current || trigger.matches(":focus")
            }
            onOpenChange={(open) =>
              setPreview((old) => (open ? id : old === id ? null : old))
            }
          >
            <ButtonPrimitive
              data-focus-inset=""
              style={styles.target}
              aria-label={question ? `${position} · ${question}` : position}
              aria-current={active ? "location" : undefined}
              tabIndex={id === tabStop ? 0 : -1}
              onPointerMove={() => {
                if (!keyboard.current) return;
                keyboard.current = false;
                setPreview(id);
              }}
              onFocus={(event) => {
                keyboard.current =
                  event.currentTarget.matches(":focus-visible");
                setFocus(id);
              }}
              onBlur={() => setFocus(null)}
              onClick={() => navigation.reveal(id)}
            >
              <span
                aria-hidden
                style={{
                  ...styles.mark,
                  ...(near && styles.nearby),
                  ...(active && styles.current),
                  ...(id === preview && styles.expanded),
                }}
              />
            </ButtonPrimitive>
            <Tooltip.Content
              placement="right"
              offset={6}
              style={styles.preview}
            >
              <span dir="auto" style={styles.question}>
                {question || position}
              </span>
              {answer && (
                <span dir="auto" style={styles.answer}>
                  {answer}
                </span>
              )}
            </Tooltip.Content>
          </Tooltip>
        );
      })}
    </div>
  );
}
