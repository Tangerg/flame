import { type Ref, useId } from "react";
import * as stylex from "@stylexjs/stylex";

interface ColorPickerInputProps {
  id?: string;
  "aria-label": string;
  "aria-describedby"?: string;
  value: string;
  disabled?: boolean;
  ref?: Ref<HTMLInputElement>;
  onValueChange: (value: string) => void;
}

const styles = stylex.create({
  overlay: {
    position: "absolute",
    inset: 0,
    height: "100%",
    width: "100%",
    cursor: "pointer",
    opacity: 0,
  },
});

export function ColorPickerInput({
  value,
  onValueChange,
  "aria-describedby": description,
  ...props
}: ColorPickerInputProps) {
  const valueId = useId();
  return (
    <>
      <span id={valueId} className="sr-only">
        {value.toUpperCase()}
      </span>
      <input
        {...props}
        aria-describedby={[valueId, description].filter(Boolean).join(" ")}
        type="color"
        value={value}
        onChange={(event) => onValueChange(event.currentTarget.value)}
        {...stylex.props(styles.overlay)}
      />
    </>
  );
}
