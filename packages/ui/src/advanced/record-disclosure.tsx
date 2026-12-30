import { useMemo, useRef, type ComponentProps, type ReactNode } from "react";
import { Disclosure, type DisclosureProps } from "../basic/disclosure";
import { NoticeFocus } from "../notice-focus";
import { RecordSummary } from "../basic/records";
import { useSharedRef } from "../shared-ref";

export type RecordDisclosureProps = ComponentProps<typeof RecordSummary> &
  Pick<
    DisclosureProps,
    | "open"
    | "onOpenChange"
    | "defaultOpen"
    | "keepMounted"
    | "triggerRef"
    | "actions"
    | "notice"
    | "tabIndex"
    | "aria-label"
  > & { children: ReactNode };

export function RecordDisclosure({
  title,
  description,
  icon,
  status,
  time,
  size,
  triggerRef,
  notice,
  ...disclosure
}: RecordDisclosureProps) {
  const trigger = useRef<HTMLButtonElement>(null);
  const ref = useSharedRef(trigger, triggerRef);
  const returnToRecord = useMemo(() => ({ body: trigger }), []);
  return (
    <Disclosure
      {...disclosure}
      data-record-disclosure=""
      triggerRef={ref}
      notice={<NoticeFocus value={returnToRecord}>{notice}</NoticeFocus>}
      summary={
        <RecordSummary
          title={title}
          description={description}
          icon={icon}
          status={status}
          time={time}
          size={size}
        />
      }
    />
  );
}
