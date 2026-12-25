import * as stylex from "@stylexjs/stylex";
import { ChoiceList, ChoiceOption, Chip, TextArea, vocab } from "@flame/ui";
import { color, space, type as typeStep, weight } from "@flame/ui/tokens.stylex";
import { useT } from "@/lib/i18n/index";
import { chatStyles as ct } from "@/ui/agent/chatStyles";

const styles = stylex.create({
  line: {
    display: "flex",
    flexWrap: "wrap",
    minWidth: 0,
    flex: 1,
    alignItems: "baseline",
    columnGap: space.s2,
    rowGap: space.s0_5,
  },
  label: {
    minWidth: 0,
    maxWidth: "100%",
    overflowWrap: "anywhere",
    fontWeight: weight.medium,
    color: color.foreground,
  },
  description: { flexBasis: "100%", minWidth: 0, overflowWrap: "anywhere" },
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

interface RequestChoice<Value extends string> {
  value: Value;
  label: string;
  description?: string;
  recommended?: boolean;
}

interface ChoicesProps<Value extends string> extends RequestControlState {
  labelledBy: string;
  multiple?: boolean;
  choices: readonly RequestChoice<Value>[];
  chosen: Value[];
  /** In the order of the choices. */
  onChange(chosen: Value[]): void;
}

export function RequestChoices<Value extends string>({
  labelledBy,
  multiple = false,
  choices,
  chosen,
  disabled,
  readOnly,
  onChange,
}: ChoicesProps<Value>) {
  const t = useT();
  const values = choices.map(({ value }) => value);
  return (
    <ChoiceList
      multiple={multiple}
      value={chosen}
      values={values}
      aria-labelledby={labelledBy}
      disabled={disabled}
      numbered
      pending={readOnly}
      onValueChange={(next) => onChange(values.filter((value) => next.includes(value)))}
    >
      {choices.map(({ value, label, description, recommended }, index) => (
        <ChoiceOption
          key={value}
          multiple={multiple}
          value={value}
          selected={chosen.includes(value)}
          ordinal={index + 1}
          label={label}
          description={description}
          disabled={disabled}
          pending={readOnly}
        >
          <span {...stylex.props(styles.line)}>
            <span {...stylex.props(styles.label, typeStep.uiMd)}>{label}</span>
            {recommended && <Chip>{t("question.recommended")}</Chip>}
            {description && (
              <span
                {...stylex.props(styles.description, ct.bodyLeading, vocab.muted, typeStep.uiSm)}
              >
                {description}
              </span>
            )}
          </span>
        </ChoiceOption>
      ))}
    </ChoiceList>
  );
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
