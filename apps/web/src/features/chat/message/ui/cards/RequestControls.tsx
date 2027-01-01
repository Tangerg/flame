import * as stylex from "@stylexjs/stylex";
import { Fragment, type ReactNode } from "react";
import { Input, TextArea } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { requestStyles } from "./requestStyles";

const styles = stylex.create({
  text: {
    paddingBlockStart: { default: space.s1_5, "@media (max-height: 33rem)": 0 },
    paddingBlockEnd: space.s1_5,
  },
  textArea: { maxHeight: "min(8lh, 32dvh)", display: "block", resize: "none" },
});

/** Puts what is said about a request on one line. */
export function requestLine(parts: readonly ReactNode[]): ReactNode {
  const said = parts.filter(Boolean);
  if (said.length === 0) return undefined;
  return said.map((part, index) => (
    <Fragment key={index}>
      {index > 0 && " · "}
      {part}
    </Fragment>
  ));
}

interface TextProps {
  label: string;
  placeholder: string;
  /** What is written is a single word, such as a number or an address. */
  isWord?: boolean;
  isInvalid?: boolean;
  describedBy?: string;
  autoFocus?: boolean;
  disabled: boolean;
  value: string;
  onChange(value: string): void;
}

export function RequestText({
  label,
  isWord,
  isInvalid,
  describedBy,
  onChange,
  ...props
}: TextProps) {
  const field = {
    ...props,
    fullWidth: true,
    "aria-label": label,
    "aria-invalid": isInvalid || undefined,
    "aria-describedby": describedBy,
    onChange: (event: { currentTarget: { value: string } }) => onChange(event.currentTarget.value),
  };
  return (
    <div {...stylex.props(styles.text)}>
      {isWord ? (
        <Input autoComplete="off" {...field} {...stylex.props(requestStyles.field)} />
      ) : (
        <TextArea rows={3} {...field} {...stylex.props(requestStyles.field, styles.textArea)} />
      )}
    </div>
  );
}
