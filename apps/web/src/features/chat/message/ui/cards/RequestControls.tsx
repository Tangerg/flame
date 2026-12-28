import * as stylex from "@stylexjs/stylex";
import { TextArea } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";

const styles = stylex.create({
  text: {
    paddingBlockStart: { default: space.s1_5, "@container (max-height: 30rem)": 0 },
    paddingBlockEnd: space.s1_5,
  },
  textArea: { maxHeight: "min(8lh, 32dvh)", display: "block", resize: "none" },
});

export interface RequestControlState {
  disabled: boolean;
  /** It takes no input now and keeps the focus. */
  readOnly: boolean;
}

interface TextProps extends RequestControlState {
  label: string;
  placeholder: string;
  value: string;
  onChange(value: string): void;
}

export function RequestText({
  label,
  placeholder,
  value,
  disabled,
  readOnly,
  onChange,
}: TextProps) {
  return (
    <div {...stylex.props(styles.text)}>
      <TextArea
        fullWidth
        rows={3}
        value={value}
        aria-label={label}
        placeholder={placeholder}
        disabled={disabled}
        readOnly={readOnly}
        aria-disabled={readOnly || undefined}
        onChange={(event) => onChange(event.currentTarget.value)}
        {...stylex.props(styles.textArea)}
      />
    </div>
  );
}
