import type { ComponentProps } from "react";
import { RecordButton, RecordSummary } from "../basic/records";

export type RecordEntryProps = Omit<
  ComponentProps<typeof RecordSummary>,
  "mark"
> &
  Pick<
    ComponentProps<typeof RecordButton>,
    | "ref"
    | "recordId"
    | "aria-label"
    | "aria-haspopup"
    | "aria-current"
    | "disabled"
    | "focusableWhenDisabled"
    | "isPending"
    | "actions"
    | "controls"
  > & {
    onOpen(row: HTMLButtonElement): void;
  };

export function RecordEntry({
  title,
  description,
  icon,
  status,
  time,
  size,
  onOpen,
  ...button
}: RecordEntryProps) {
  return (
    <RecordButton {...button} onClick={(event) => onOpen(event.currentTarget)}>
      <RecordSummary
        title={title}
        description={description}
        icon={icon}
        status={status}
        time={time}
        size={size}
      />
    </RecordButton>
  );
}
