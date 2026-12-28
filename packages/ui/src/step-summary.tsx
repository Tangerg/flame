import { ChevronUp, CircleCheck, ListChecks } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useEffect, useRef, type RefObject } from "react";
import { Button } from "./button";
import { Icon } from "./font-scale";
import { Popover } from "./popover";
import {
  scrollReaderWithForeignSelection,
  scrollReaderWithLocalArrow,
} from "./reader-selection";
import { ScrollFrame } from "./scroll-frame";
import { Steps, type StepsProps } from "./steps";
import { color, leading, space, type, weight } from "./tokens.stylex";

const styles = stylex.create({
  summary: { minWidth: 0, padding: space.s1 },
  trigger: {
    minInlineSize: 0,
    minHeight: "max(2rem, var(--control-target-min))",
    paddingInline: space.s2,
    justifyContent: "flex-start",
    gap: space.s2,
    fontWeight: weight.regular,
  },
  icon: { color: color.muted, marginInline: 0 },
  text: {
    minInlineSize: 0,
    overflow: "hidden",
    textOverflow: "ellipsis",
    whiteSpace: "nowrap",
  },
  position: {
    flexShrink: 0,
    fontVariantNumeric: "tabular-nums",
    color: color.muted,
  },
  open: {
    marginInlineStart: "auto",
    marginInlineEnd: space.s1,
    color: color.muted,
  },
  popup: { padding: space.s1_5 },
  reader: {
    position: "relative",
    width: "min(24rem, var(--available-width) - 0.75rem)",
    maxHeight: "min(21rem, var(--available-height) - 0.75rem)",
    padding: space.s2_5,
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
          fullWidth
          size="sm"
          aria-label={description ? `${description} — ${progress}` : progress}
          {...stylex.props(styles.trigger)}
        >
          <Icon
            glyph={index < 0 ? CircleCheck : ListChecks}
            size="md"
            {...stylex.props(styles.icon)}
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
          <Icon glyph={ChevronUp} size="xs" {...stylex.props(styles.open)} />
        </Button>
        <Popover.Content
          placement="top start"
          aria-label={labels.title}
          initialFocus={viewport}
        >
          <Popover.Dialog {...stylex.props(styles.popup)}>
            <StepReader
              ref={viewport}
              items={items}
              label={complete}
              statusLabel={labels.status}
              index={index}
            />
          </Popover.Dialog>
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
      if (port)
        port.scrollTop =
          step.offsetTop -
          Math.max(0, (port.clientHeight - step.offsetHeight) / 2);
    });
    return () => cancelAnimationFrame(frame);
  }, [ref]);
  return (
    <ScrollFrame
      ref={ref}
      role="region"
      aria-label={label}
      data-slot="step-reader"
      onKeyDown={(event) => {
        scrollReaderWithForeignSelection(event, "both");
        scrollReaderWithLocalArrow(event);
      }}
      {...stylex.props(styles.reader, type.uiMd)}
    >
      <Steps ref={list} items={items} statusLabel={statusLabel} />
    </ScrollFrame>
  );
}
