import { ListOrdered, TextSearch, WrapText } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useRef, useState, type ReactNode, type RefObject } from "react";
import { setCodeWrap, useCodeWrap } from "../code-actions";
import { Dropdown } from "../basic/dropdown";
import { BarField } from "./find-bar";
import { Icon } from "../basic/font-scale";
import { findKeyLabel, isImeKey } from "../keyboard";
import { Label } from "../basic/menu-text";
import { MoreMenu } from "./more-menu";
import { Popover } from "../basic/popover";
import { color, radius, space, type } from "../tokens.stylex";

const styles = stylex.create({
  bar: {
    borderRadius: radius.floatingPanel,
    width: "min(13rem, var(--available-width))",
  },
  form: {
    display: "flex",
    alignItems: "center",
    gap: space.s0_5,
    paddingBlock: space.s1,
    paddingInline: space.s3,
  },
  range: {
    flexShrink: 0,
    color: color.muted,
    fontVariantNumeric: "tabular-nums",
  },
});

interface LineJump {
  label: string;
  start: number;
  end: number;
  onGo(line: number): void;
  onReturnFocus(): void;
}

function LinePicker({
  open,
  onOpenChange,
  anchor,
  jump,
}: {
  open: boolean;
  onOpenChange(open: boolean): void;
  anchor: RefObject<HTMLButtonElement | null>;
  jump: LineJump;
}) {
  const range = useId();
  const [value, setValue] = useState("");
  const digits = value.normalize("NFKC").trim();
  const line = /^\d+$/.test(digits) ? Number(digits) : 0;
  const valid = Number.isSafeInteger(line) && line > 0;
  return (
    <Popover
      open={open}
      onOpenChange={onOpenChange}
      onOpenChangeComplete={(visible) => {
        if (!visible) setValue("");
      }}
    >
      <Popover.Content
        anchor={anchor}
        placement="bottom end"
        offset={6}
        aria-label={jump.label}
        finalFocus={() => {
          jump.onReturnFocus();
          return false;
        }}
        className={stylex.props(styles.bar).className}
      >
        <form
          onSubmit={(event) => {
            event.preventDefault();
            if (!valid) return;
            jump.onGo(line);
            onOpenChange(false);
          }}
          {...stylex.props(styles.form)}
        >
          <BarField
            glyph={ListOrdered}
            inputMode="numeric"
            aria-label={jump.label}
            aria-describedby={range}
            value={value}
            onChange={(event) => setValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== "Enter") return;
              event.preventDefault();
              if (!isImeKey(event.nativeEvent)) {
                event.currentTarget.form?.requestSubmit();
              }
            }}
            aria-invalid={(value !== "" && !valid) || undefined}
          />
          <span
            id={range}
            {...stylex.props(styles.range, type.uiSm)}
          >{`${jump.start}–${jump.end}`}</span>
        </form>
      </Popover.Content>
    </Popover>
  );
}

export interface CodeMenuProps {
  label: string;
  isPending?: boolean;
  find?: { label: string; onFind(): void };
  line?: LineJump;
  wrapLabel?: string;
  children?: ReactNode;
}

export function CodeMenu({
  label,
  isPending,
  find,
  line,
  wrapLabel,
  children,
}: CodeMenuProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const [picking, setPicking] = useState(false);
  const wrapped = useCodeWrap();
  return (
    <>
      <MoreMenu ref={trigger} label={label} isPending={isPending}>
        {(find || line) && (
          <Dropdown.Section>
            {find && (
              <MoreMenu.Item
                icon={TextSearch}
                label={find.label}
                shortcut={findKeyLabel()}
                onAfterClose={find.onFind}
              />
            )}
            {line && (
              <MoreMenu.Item
                icon={ListOrdered}
                label={line.label}
                onAfterClose={() => setPicking(true)}
              />
            )}
          </Dropdown.Section>
        )}
        {wrapLabel && (
          <Dropdown.Section
            selectionMode="multiple"
            selectedKeys={wrapped ? ["wrap"] : []}
            onSelectionChange={(keys) => setCodeWrap(keys.has("wrap"))}
          >
            <Dropdown.Item id="wrap" textValue={wrapLabel}>
              <Icon glyph={WrapText} size="md" />
              <Label>{wrapLabel}</Label>
              <Dropdown.ItemIndicator placement="end" />
            </Dropdown.Item>
          </Dropdown.Section>
        )}
        {children}
      </MoreMenu>
      {line && (
        <LinePicker
          open={picking}
          onOpenChange={setPicking}
          anchor={trigger}
          jump={line}
        />
      )}
    </>
  );
}
