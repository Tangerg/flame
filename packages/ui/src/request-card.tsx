import * as stylex from "@stylexjs/stylex";
import { useId, type ReactNode, type Ref } from "react";
import { WholeCodeContext } from "./code-block";
import { CARD_SURFACE } from "./control-surface";
import { ScrollFrame } from "./scroll-frame";
import { SurfaceContext } from "./surface-context";
import { color, leading, space, type, weight } from "./tokens.stylex";

const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    minWidth: 0,
    minHeight: 0,
    color: color.foreground,
    outline: { default: null, ":focus": "none" },
  },
  head: {
    display: "flex",
    flexWrap: "wrap",
    alignItems: "baseline",
    columnGap: space.s3,
    rowGap: space.s1,
    paddingInline: space.s4,
    paddingBlock: `${space.s3} ${space.s2}`,
  },
  question: {
    flex: "1 1 16rem",
    minWidth: 0,
    margin: 0,
    fontWeight: weight.medium,
    lineHeight: leading.body,
    overflowWrap: "anywhere",
    textWrap: "balance",
  },
  note: { color: color.muted },
  scroller: { overscrollBehavior: "contain" },
  // What is asked about scrolls as one, the question and the answers stay.
  subject: {
    "--code-max-height": "none",
    display: "grid",
    gridTemplateColumns: "minmax(0, 1fr)",
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: `${space.s0_5} ${space.s1}`,
  },
  answers: {
    display: "flex",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    flexShrink: 0,
    gap: space.s2,
    paddingInline: space.s4,
    paddingBlock: `${space.s2} ${space.s3}`,
  },
});

/**
 * A question the work waits for. It stands in the dock of a `Conversation`, over
 * the next message, until it is answered.
 */
export function RequestCard({
  question,
  note,
  answers,
  children,
  ref,
}: {
  question: string;
  /** Quiet words beside the question, such as how many more wait. */
  note?: string;
  /** Buttons, the one that lets the work go on last. */
  answers: ReactNode;
  /** What the question is about. */
  children?: ReactNode;
  ref?: Ref<HTMLElement>;
}) {
  const title = useId();
  return (
    <section
      ref={ref}
      tabIndex={-1}
      aria-labelledby={title}
      data-slot="request"
      {...stylex.props(CARD_SURFACE.face, styles.card, type.uiMd)}
    >
      <div {...stylex.props(styles.head)}>
        <p id={title} {...stylex.props(styles.question)}>
          {question}
        </p>
        {note && <span {...stylex.props(styles.note, type.uiSm)}>{note}</span>}
      </div>
      <SurfaceContext value>
        {children && (
          <ScrollFrame
            contentElement={
              <div
                {...stylex.props(styles.subject)}
                // Long lines scroll within their own frames.
                style={{ minWidth: 0 }}
              />
            }
            {...stylex.props(styles.scroller)}
          >
            <WholeCodeContext value>{children}</WholeCodeContext>
          </ScrollFrame>
        )}
        <div {...stylex.props(styles.answers)}>{answers}</div>
      </SurfaceContext>
    </section>
  );
}
