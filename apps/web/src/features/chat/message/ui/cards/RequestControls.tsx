import * as stylex from "@stylexjs/stylex";
import { TextArea } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { requestStyles } from "./requestStyles";

const styles = stylex.create({
  text: {
    paddingBlockStart: { default: space.s1_5, "@container (max-height: 30rem)": 0 },
    paddingBlockEnd: space.s1_5,
  },
  textArea: { maxHeight: "min(8lh, 32dvh)", display: "block", resize: "none" },
});

interface TextProps {
  label: string;
  placeholder: string;
  autoFocus?: boolean;
  disabled: boolean;
  value: string;
  onChange(value: string): void;
}

export function RequestText({
  label,
  placeholder,
  autoFocus,
  value,
  disabled,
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
        autoFocus={autoFocus}
        disabled={disabled}
        onChange={(event) => onChange(event.currentTarget.value)}
        {...stylex.props(requestStyles.field, styles.textArea)}
      />
    </div>
  );
}
