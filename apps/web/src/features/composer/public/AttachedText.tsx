import * as stylex from "@stylexjs/stylex";
import { useRef, useState, type ReactElement } from "react";
import { Disclosure, Popover, ScrollRegion, vocab } from "@flame/ui";
import { useT } from "@/lib/i18n/index";
import { color, face, leading, space, type as typeStep } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  card: {
    display: "flex",
    flexDirection: "column",
    width: "max-content",
    maxWidth: "min(24rem, var(--available-width))",
    maxHeight: "min(16rem, var(--available-height))",
    overflow: "hidden",
  },
  codeCard: { maxWidth: "min(36rem, var(--available-width))" },
  quoteCard: { width: "24rem", maxHeight: "var(--available-height)" },
  quote: { maxHeight: "16rem", minHeight: 0, paddingBlockEnd: space.s1, tabSize: "6em" },
  details: { flexShrink: 0, paddingInline: space.s4, paddingBlockEnd: space.s2 },
  notes: {
    maxHeight: "min(12rem, 0.42 * var(--available-height))",
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
    color: color.foregroundSoft,
    lineHeight: leading.body,
  },
  origin: {
    flexShrink: 0,
    paddingBlockStart: space.s3,
    paddingInline: space.s4,
    color: color.muted,
  },
  text: {
    paddingBlock: space.s3,
    paddingInline: space.s4,
    color: color.foregroundSoft,
    lineHeight: leading.body,
    whiteSpace: "pre-wrap",
    overflowWrap: "anywhere",
  },
  code: { whiteSpace: "pre", overflowWrap: "normal", lineHeight: leading.relaxed },
  underOrigin: { paddingBlockStart: space.s1_5 },
});

/** Shows attached text while the pointer rests on its trigger. Without another meaning, a press keeps it open. */
export function AttachedText({
  label,
  origin,
  text,
  details,
  code,
  onPress,
  children,
}: {
  label: string;
  origin?: string;
  text: string;
  details?: string;
  code?: boolean;
  onPress?: (trigger: HTMLElement) => void;
  children: ReactElement | ((preview: () => void) => ReactElement);
}) {
  const t = useT();
  const [open, setOpen] = useState(false);
  const popup = useRef<HTMLDivElement>(null);
  const preview = () => {
    if (open) popup.current?.focus();
    else setOpen(true);
  };
  return (
    <Popover openOnHover onPress={onPress} open={open} onOpenChange={setOpen}>
      {typeof children === "function" ? children(preview) : children}
      <Popover.Content
        ref={popup}
        tabIndex={-1}
        initialFocus={onPress ? popup : undefined}
        placement="top start"
        aria-label={label}
        {...stylex.props(styles.card, code && styles.codeCard, !!details && styles.quoteCard)}
      >
        {origin && (
          <div {...stylex.props(styles.origin, typeStep.uiXs, vocab.truncate)}>
            <bdi>{origin}</bdi>
          </div>
        )}
        <ScrollRegion
          label={label}
          data-copyable=""
          data-focus-inset=""
          styles={[
            styles.text,
            !!details && [styles.quote, vocab.figures],
            code ? [styles.code, face.mono, typeStep.code] : typeStep.uiSm,
            !!origin && styles.underOrigin,
          ]}
        >
          {text}
        </ScrollRegion>
        {details && (
          <Disclosure summary={t("composer.reference.details")} {...stylex.props(styles.details)}>
            <ScrollRegion
              label={t("composer.reference.details")}
              data-copyable=""
              styles={[styles.notes, typeStep.uiXs]}
            >
              {details}
            </ScrollRegion>
          </Disclosure>
        )}
      </Popover.Content>
    </Popover>
  );
}
