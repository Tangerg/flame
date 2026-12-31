import * as stylex from "@stylexjs/stylex";
import { useMemo, useRef, type ComponentProps, type ReactNode } from "react";
import { actionVisibility } from "../action-visibility";
import { Disclosure, type DisclosureProps } from "../basic/disclosure";
import { bequeathFocus } from "../basic/record-focus";
import { recordRow } from "../basic/record-row.styles";
import { RecordSummary } from "../basic/records";
import { RowEnd, type RowEndProps } from "../basic/row-end";
import { controlStyles } from "../control.styles";
import { NoticeFocus } from "../notice-focus";
import { useSharedRef } from "../shared-ref";
import { SurfaceContext } from "../surface-context";
import { layout, room, space } from "../tokens.stylex";

const styles = stylex.create({
  trigger: { paddingBlock: 0 },
  notice: {
    paddingInline: room.rowInset,
    paddingBlockEnd: { default: layout.rowPadding, ":empty": 0 },
  },
  body: {
    display: "flex",
    flexDirection: "column",
    gap: space.s2,
    paddingInline: room.rowInset,
    paddingBlockStart: space.s1,
    // The end of an opened record stays nearer to it than the next record.
    paddingBlockEnd: `calc(${space.s2} + ${layout.rowPadding})`,
  },
});

export type RecordDisclosureProps = Omit<
  ComponentProps<typeof RecordSummary>,
  "mark"
> &
  Pick<
    DisclosureProps,
    | "ref"
    | "open"
    | "onOpenChange"
    | "defaultOpen"
    | "keepMounted"
    | "triggerRef"
    | "tabIndex"
    | "aria-label"
    | "children"
  > &
  RowEndProps & {
    /** What there is to say about it while it is closed as well. */
    notice?: ReactNode;
  };

/** The row of a record that opens in place. */
export function RecordDisclosure({
  title,
  description,
  icon,
  status,
  time,
  size,
  ref,
  triggerRef,
  actions,
  controls,
  notice,
  keepMounted,
  children,
  ...disclosure
}: RecordDisclosureProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const returnToRecord = useMemo(() => ({ body: trigger }), []);
  const under = !!icon && recordRow.underTitle;
  return (
    <Disclosure
      {...disclosure}
      ref={useSharedRef(bequeathFocus, ref)}
      data-record-disclosure=""
      className={stylex.props(actionVisibility.host).className}
    >
      <div {...stylex.props(recordRow.row, recordRow.opens)}>
        <Disclosure.Heading {...stylex.props(recordRow.subject)}>
          <Disclosure.Trigger
            ref={useSharedRef(trigger, triggerRef)}
            {...stylex.props(
              styles.trigger,
              recordRow.cover,
              controlStyles.cover,
            )}
          >
            <RecordSummary
              title={title}
              description={description}
              icon={icon}
              status={status}
              mark={<Disclosure.Indicator />}
              time={time}
              size={size}
            />
          </Disclosure.Trigger>
        </Disclosure.Heading>
        <RowEnd actions={actions} controls={controls} />
      </div>
      {notice && (
        <div {...stylex.props(styles.notice, under)}>
          <SurfaceContext value>
            <NoticeFocus value={returnToRecord}>{notice}</NoticeFocus>
          </SurfaceContext>
        </div>
      )}
      <Disclosure.Content keepMounted={keepMounted}>
        <div {...stylex.props(styles.body, under)}>{children}</div>
      </Disclosure.Content>
    </Disclosure>
  );
}
