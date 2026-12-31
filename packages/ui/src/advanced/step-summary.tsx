import { ChevronUp, CircleCheck, ListChecks } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, type RefObject } from "react";
import { Button } from "../basic/button";
import { Icon } from "../basic/font-scale";
import { Popover } from "../basic/popover";
import { popup } from "../basic/popup.stylex";
import { ReadingBlock } from "../basic/reading-block";
import { Steps, type StepsProps } from "./steps";
import { vocab } from "../vocabulary";
import { color, leading, space, type, weight } from "../tokens.stylex";

const styles = stylex.create({
  summary: { minWidth: 0, padding: space.s1 },
  trigger: { width: "100%" },
  text: {
    flex: 1,
    minInlineSize: 0,
    overflow: "hidden",
    textAlign: "start",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
    fontWeight: weight.regular,
  },
  position: {
    flexShrink: 0,
    fontVariantNumeric: "tabular-nums",
    fontWeight: weight.regular,
    color: color.muted,
  },
  popup: { width: `clamp(24rem, ${popup.triggerWidth}, 32rem)` },
  reader: {
    position: "relative",
    maxHeight: "21rem",
    padding: space.s4,
    lineHeight: leading.body,
    overscrollBehavior: "contain",
  },
});

export interface StepSummaryProps {
  items: StepsProps["items"];
  labels: {
    title: string;
    status: StepsProps["statusLabel"];
    progress(current: number, total: number): string;
    complete(done: number, total: number): string;
  };
  onOpenChange?(open: boolean): void;
}

export function StepSummary({ items, labels, onOpenChange }: StepSummaryProps) {
  const viewport = useRef<HTMLDivElement>(null);
  const total = items.length;
  if (!total) return null;
  const done = items.filter(({ status }) => status === "completed").length;
  const active = items.findIndex(({ status }) => status === "in_progress");
  const index =
    active < 0 ? items.findIndex(({ status }) => status === "pending") : active;
  const complete = labels.complete(done, total);
  const description = items[index]?.description.trim();
  const progress = index < 0 ? complete : labels.progress(index + 1, total);
  return (
    <div data-slot="step-summary" {...stylex.props(styles.summary)}>
      <Popover onOpenChange={onOpenChange}>
        <Button
          variant="ghost"
          aria-label={description ? `${description} — ${progress}` : progress}
          {...stylex.props(styles.trigger)}
        >
          <Icon
            glyph={index < 0 ? CircleCheck : ListChecks}
            {...stylex.props(vocab.muted)}
          />
          <bdi {...stylex.props(styles.text)}>{description || progress}</bdi>
          {description && (
            <bdi
              dir="ltr"
              aria-hidden="true"
              {...stylex.props(styles.position, type.uiSm)}
            >
              {index + 1}/{total}
            </bdi>
          )}
          <Icon glyph={ChevronUp} size="xs" {...stylex.props(vocab.muted)} />
        </Button>
        <Popover.Content
          placement="top start"
          aria-label={labels.title}
          initialFocus={viewport}
          {...stylex.props(styles.popup)}
        >
          <StepReader
            ref={viewport}
            items={items}
            label={complete}
            statusLabel={labels.status}
            index={index}
          />
        </Popover.Content>
      </Popover>
    </div>
  );
}

function StepReader({
  items,
  label,
  statusLabel,
  ref,
  index,
}: Pick<StepsProps, "items" | "statusLabel"> & {
  label: string;
  index: number;
  ref: RefObject<HTMLDivElement | null>;
}) {
  const list = useRef<HTMLOListElement>(null);
  const opened = useRef(index);
  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      const step = list.current?.children[opened.current];
      if (!(step instanceof HTMLElement)) return;
      const port = ref.current;
      if (port) {
        port.scrollTop =
          step.offsetTop -
          Math.max(0, (port.clientHeight - step.offsetHeight) / 2);
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [ref]);
  return (
    <ReadingBlock
      ref={ref}
      label={label}
      focusMode="always"
      styles={[styles.reader, type.uiMd]}
    >
      <Steps ref={list} items={items} statusLabel={statusLabel} />
    </ReadingBlock>
  );
}
