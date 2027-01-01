import { BookOpen, FileEdit, Pencil } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import { ChoiceMenu, Dropdown, Input, ModeMenu, Notice, ToolButton } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

const styles = stylex.create({
  tools: { minWidth: 0 },
  compact: { width: "12rem", maxWidth: "100%" },
  row: { display: "flex", minWidth: 0, alignItems: "center" },
});

export function ToolButtonExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [value, setValue] = useState("ferry");
  const options = [
    {
      value: "ferry",
      label: variant === views.wideName.id ? copy.navLongNote : copy.bankFerry,
      detail: "05:45",
    },
    { value: "pier", label: copy.bankPier, detail: "06:30" },
    { value: "birds", label: copy.bankBirds, detail: "08:10" },
  ];
  const selected = options.find((option) => option.value === value)!;
  const disabled = variant === views.disabled.id;
  return (
    <div {...stylex.props(styles.tools, variant === views.compact.id && styles.compact)}>
      <div {...stylex.props(styles.row)}>
        <Dropdown disabled={disabled}>
          <Dropdown.Trigger>
            <ToolButton
              label={selected.label}
              detail={selected.detail}
              actionLabel={copy.toolLocation}
              disabled={disabled}
            />
          </Dropdown.Trigger>
          <Dropdown.Popover aria-label={copy.toolLocation}>
            <Dropdown.Menu>
              <ChoiceMenu.Group
                label={copy.toolLocation}
                value={value}
                options={options}
                onValueChange={(next) => {
                  setValue(next);
                  observe("value", next);
                }}
              />
            </Dropdown.Menu>
          </Dropdown.Popover>
        </Dropdown>
      </div>
    </div>
  );
}

export function ModeMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const options = [
    { value: "read", label: copy.modeReading, icon: BookOpen, description: copy.modeReadDetail },
    { value: "note", label: copy.modeNotes, icon: Pencil, description: copy.modeNoteDetail },
    { value: "edit", label: copy.modeEditing, icon: FileEdit, description: copy.modeEditDetail },
  ] as const;
  const [value, setValue] = useState<(typeof options)[number]["value"]>("read");
  const [failed, setFailed] = useState(false);
  const first = useRef(true);
  const field = useRef<HTMLInputElement>(null);
  const selected = options.find((option) => option.value === value)!;
  const withDraft = variant === views.withField.id || variant === views.pending.id;
  return (
    <div {...stylex.props(foundationStyles.stack, styles.tools)}>
      {withDraft && <Input ref={field} aria-label={copy.note} defaultValue={copy.bankFerry} />}
      <div {...stylex.props(styles.row)}>
        <ModeMenu
          label={copy.modeTitle}
          trigger={{
            label: selected.label,
            actionLabel: copy.modeSwitch,
            icon: selected.icon,
            warning: value === "edit",
          }}
          value={value}
          options={options}
          origin={
            withDraft
              ? {
                  field,
                  capture: (source) => () => {
                    source.focus();
                    return source.matches(":focus");
                  },
                }
              : undefined
          }
          onApply={async (next) => {
            observe("apply", next);
            if (variant === views.pending.id) {
              await new Promise((resolve) => setTimeout(resolve, 1000));
            }
            if (variant === views.retry.id && first.current) {
              first.current = false;
              setFailed(true);
              return;
            }
            setFailed(false);
            setValue(next);
            const mode = options.find((option) => option.value === next)!;
            return copy.modeApplied.replace("{mode}", mode.label);
          }}
        />
      </div>
      {failed && <Notice status="danger">{copy.modeFailure}</Notice>}
    </div>
  );
}
