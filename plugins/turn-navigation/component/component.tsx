import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react";
import {
  useTranslator,
  type PluginComponentProps,
  type TranscriptRailInput,
  type TranscriptRailMessage,
} from "@flame/component-sdk";
import { Check, List } from "@flame/icons/react";
import { Button, DropdownMenu, Icon } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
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
  trigger: {
    alignSelf: "flex-end",
    marginBlockStart: space.s4,
    marginInlineEnd: space.s2,
    pointerEvents: "auto",
  },
  menu: {
    width: "min(22rem, var(--available-width))",
  },
  label: {
    minWidth: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
} satisfies Record<string, CSSProperties>;

const READING_LINE = 0.35;
const SCROLL_EDGE_TOLERANCE = 1;

function previewText(message: TranscriptRailMessage): string {
  for (const block of message.text) {
    const text = block
      .replace(/```[\s\S]*?```/g, " ")
      .replace(/\s+/g, " ")
      .trim();
    if (text) return text;
  }
  return "";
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
  const readingLine = scroll + viewportLength * READING_LINE;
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

export function TurnNavigation({
  input,
  locale,
}: PluginComponentProps<TranscriptRailInput>) {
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
  const currentItem = useRef<HTMLElement>(null);
  const turns = useMemo(
    () =>
      messages
        .filter((message, index) => index === 0 || message.role === "user")
        .map((message, index) => ({
          id: message.id,
          label: previewText(message) || t("message", { position: index + 1 }),
        })),
    [messages, t],
  );
  const current = useCurrentTurn(
    navigation,
    turns.map(({ id }) => id).join("\n"),
  );

  if (turns.length < 2) return null;

  return (
    <DropdownMenu.Root
      onOpenChangeComplete={(open) => {
        const item = currentItem.current;
        if (!open || !item) return;
        // Keep the keyboard's focused row visible when the menu opens from the keyboard.
        if (item.parentElement?.querySelector('[role="menuitem"]:focus'))
          return;
        item.scrollIntoView({ block: "nearest", inline: "nearest" });
      }}
    >
      <DropdownMenu.Trigger
        render={<Button variant="ghost" size="sm" style={styles.trigger} />}
      >
        <Icon glyph={List} size="sm" />
        <span style={styles.label}>{t("title")}</span>
      </DropdownMenu.Trigger>
      <DropdownMenu.Content align="start" sideOffset={6} style={styles.menu}>
        {turns.map(({ id, label }) => {
          const active = id === current;
          return (
            <DropdownMenu.Item
              key={id}
              ref={active ? currentItem : undefined}
              aria-current={active ? "location" : undefined}
              label={label}
              layout="pickPlain"
              onClick={() => navigation.reveal(id)}
            >
              <span dir="auto" style={styles.label}>
                {label}
              </span>
              {active && <Icon glyph={Check} size="xs" />}
            </DropdownMenu.Item>
          );
        })}
      </DropdownMenu.Content>
    </DropdownMenu.Root>
  );
}
