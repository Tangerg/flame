import * as stylex from "@stylexjs/stylex";
import { useState, type FormEvent, type RefObject } from "react";
import { BarField, Popover, isImeKey } from "@flame/ui";
import { color, radius, space, type } from "@flame/ui/tokens.stylex";
import { type LineRange } from "@/lib/highlight/PierreReader";
import { useT } from "@/lib/i18n/index";
import { iconGlyph } from "@/ui/icons/index";

const styles = stylex.create({
  bar: { borderRadius: radius.floatingPanel },
  form: {
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    width: "13rem",
    paddingBlock: space.s1,
    paddingInline: space.s3,
  },
  range: { flexShrink: 0, color: color.muted, fontVariantNumeric: "tabular-nums" },
});

function lineNumber(value: string): number | undefined {
  const digits = value.normalize("NFKC").trim();
  const line = /^\d+$/.test(digits) ? Number(digits) : 0;
  return Number.isSafeInteger(line) && line > 0 ? line : undefined;
}

export function GoToLine({
  open,
  onOpenChange,
  anchor,
  lines,
  onGo,
  onClosed,
}: {
  open: boolean;
  onOpenChange(open: boolean): void;
  anchor: RefObject<HTMLElement | null>;
  lines: LineRange;
  onGo(line: number): void;
  /** Takes the focus back. */
  onClosed(): void;
}) {
  const t = useT();
  const [value, setValue] = useState("");
  const line = lineNumber(value);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (line === undefined) return;
    onGo(line);
    onOpenChange(false);
  };
  return (
    <Popover
      open={open}
      onOpenChange={onOpenChange}
      onOpenChangeComplete={(open) => {
        if (!open) setValue("");
      }}
    >
      <Popover.Content
        anchor={anchor}
        placement="bottom end"
        offset={6}
        aria-label={t("file.goToLine")}
        finalFocus={() => {
          onClosed();
          return false;
        }}
        className={stylex.props(styles.bar).className}
      >
        <form onSubmit={submit} {...stylex.props(styles.form)}>
          <BarField
            glyph={iconGlyph("list-ordered")}
            inputMode="numeric"
            aria-label={t("file.goToLine")}
            value={value}
            onChange={(event) => setValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== "Enter") return;
              // Implicit submission would bypass the IME guard, so Enter always routes here.
              event.preventDefault();
              if (!isImeKey(event.nativeEvent)) event.currentTarget.form?.requestSubmit();
            }}
            aria-invalid={(value !== "" && line === undefined) || undefined}
          />
          <span {...stylex.props(styles.range, type.uiSm)}>{`${lines.start}–${lines.end}`}</span>
        </form>
      </Popover.Content>
    </Popover>
  );
}
