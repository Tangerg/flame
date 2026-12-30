import * as stylex from "@stylexjs/stylex";
import { Button, Icon, Tooltip } from "@flame/ui";
import { color, face, motion, space, surface, type } from "@flame/ui/tokens.stylex";
import { Refresh } from "@flame/icons/react";
import { lazy, Suspense, useState, type ComponentType, type SyntheticEvent } from "react";
import { ErrorBoundary } from "react-error-boundary";
import { messages } from "../messages";
import {
  localize,
  type ComponentStory,
  type LabExampleProps,
  type LabLocale,
  type ObservationValue,
} from "../story";

const examples = new Map<string, ComponentType<LabExampleProps>>();

function exampleOf(story: ComponentStory) {
  let example = examples.get(story.id);
  if (!example) {
    example = lazy(story.load);
    examples.set(story.id, example);
  }
  return example;
}

const nothing = () => {};

const appear = stylex.keyframes({ from: { opacity: 0 } });
const linger = stylex.keyframes({
  "0%": { opacity: 0 },
  "4%, 80%": { opacity: 1 },
  "100%": { opacity: 0 },
});

const styles = stylex.create({
  box: {
    minWidth: 0,
    maxWidth: "100%",
    overflowWrap: "anywhere",
    animationName: appear,
    animationDuration: motion.med,
    animationTimingFunction: motion.easeOut,
  },
  column: { width: 480 },
  reading: { width: 720 },
  cardColumn: { width: 400 },
  cardReading: { width: 480 },
  frame: {
    position: "relative",
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    alignItems: "center",
    justifyItems: "center",
    minHeight: 320,
    paddingBlock: space.s14,
    paddingInline: space.s12,
    borderRadius: 20,
    backgroundColor: surface.canvas,
    boxShadow: "var(--surface-shadow)",
    "--replay": { default: 0, ":hover": 1, ":focus-within": 1 },
  },
  replay: {
    position: "absolute",
    insetBlockStart: space.s3,
    insetInlineEnd: space.s3,
    color: color.muted,
    opacity: "var(--replay)",
    transitionProperty: "opacity",
    transitionDuration: motion.fast,
  },
  report: {
    position: "absolute",
    insetBlockEnd: space.s3,
    insetInline: space.s12,
    textAlign: "center",
    color: color.muted,
    pointerEvents: "none",
    opacity: 0,
    animationName: linger,
    animationDuration: "4s",
  },
  failure: { display: "grid", justifyItems: "center", gap: space.s3, color: color.muted },
});

/** A still picture of a component: drawn by the component itself, and out of reach. */
export function Picture({
  story,
  variantId,
  locale,
}: {
  story: ComponentStory;
  variantId: string;
  locale: LabLocale;
}) {
  const Example = exampleOf(story);
  return (
    <ErrorBoundary fallback={null}>
      <Suspense fallback={null}>
        <div
          {...stylex.props(
            styles.box,
            story.fit === "column" && styles.cardColumn,
            story.fit === "reading" && styles.cardReading,
          )}
        >
          <Example variant={variantId} locale={locale} observe={nothing} />
        </div>
      </Suspense>
    </ErrorBoundary>
  );
}

/** The first press settles where an example stands, so what it unfolds does not carry it away. */
function settle({ currentTarget: box }: SyntheticEvent<HTMLElement>) {
  const frame = box.parentElement;
  if (!frame || box.style.alignSelf) return;
  const top = box.getBoundingClientRect().top - frame.getBoundingClientRect().top;
  const inset = parseFloat(getComputedStyle(frame).paddingBlockStart);
  box.style.marginBlockStart = `${top - inset}px`;
  box.style.alignSelf = "start";
}

/** A component in use, alone on its island. */
export function Specimen({
  story,
  variantId,
  locale,
}: {
  story: ComponentStory;
  variantId: string;
  locale: LabLocale;
}) {
  const Example = exampleOf(story);
  const [run, setRun] = useState(0);
  const [report, setReport] = useState<{ sequence: number; text: string }>();
  const t = (key: keyof typeof messages) => localize(messages[key], locale);

  function observe(name: string, value?: ObservationValue) {
    const text = value === undefined || value === "" ? name : `${name} · ${value}`;
    setReport((last) => ({ sequence: (last?.sequence ?? 0) + 1, text }));
  }

  return (
    <div {...stylex.props(styles.frame)}>
      <ErrorBoundary
        resetKeys={[run]}
        onReset={() => examples.delete(story.id)}
        fallbackRender={({ error }) => (
          <div role="alert" {...stylex.props(styles.failure)}>
            <span>{t("renderError")}</span>
            <code {...stylex.props(type.uiSm)}>
              {error instanceof Error ? error.message : String(error)}
            </code>
            <Button variant="tertiary" size="sm" onClick={() => setRun(run + 1)}>
              {t("retry")}
            </Button>
          </div>
        )}
      >
        <Suspense fallback={null}>
          <div
            key={run}
            data-example={variantId}
            onPointerDownCapture={settle}
            onKeyDownCapture={settle}
            {...stylex.props(
              styles.box,
              story.fit === "column" && styles.column,
              story.fit === "reading" && styles.reading,
            )}
          >
            <Example variant={variantId} locale={locale} observe={observe} />
          </div>
        </Suspense>
      </ErrorBoundary>
      <div {...stylex.props(styles.replay)}>
        <Tooltip.Button
          isIconOnly
          size="sm"
          variant="ghost"
          aria-label={t("replay")}
          onClick={() => setRun(run + 1)}
        >
          <Icon glyph={Refresh} />
        </Tooltip.Button>
      </div>
      {report && (
        <span
          key={report.sequence}
          aria-hidden
          {...stylex.props(styles.report, type.uiXs, face.mono)}
        >
          {report.text}
        </span>
      )}
    </div>
  );
}
