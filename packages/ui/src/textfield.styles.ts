import * as stylex from "@stylexjs/stylex";
const styles = stylex.create({
  base: {
    "@layer components": {
      display: "flex",
      flexDirection: "column",
      gap: "0.25rem",
    },
  },
  fullWidth: {
    "@layer components": {
      width: {
        default: "100%",
        ':where(*) [data-slot="input"]': "100%",
        ':where(*) [data-slot="textarea"]': "100%",
      },
    },
  },
  invalid: {
    "@layer components": {
      ':where(*) [data-slot="description"]': { display: "none" },
    },
  },
});
export interface TextFieldVariants {
  fullWidth?: boolean;
}
export function textFieldVariants(
  { fullWidth }: TextFieldVariants = {},
  invalid?: boolean,
) {
  return stylex.props(
    styles.base,
    fullWidth && styles.fullWidth,
    invalid && styles.invalid,
  ).className;
}
