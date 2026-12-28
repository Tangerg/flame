import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  ChoiceMenu,
  Disclosure,
  Dropdown,
  FormField,
  Popover,
  ReaderDialog,
  Tooltip,
  Input,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationPlacement, foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function ChoiceMenuExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const detailed = variant === views.withDetails.id;
  const options = [
    { value: "ferry", label: copy.bankFerry, detail: detailed ? "05:45" : undefined },
    { value: "pier", label: copy.bankPier, detail: detailed ? "10:20" : undefined },
    { value: "birds", label: copy.bankBirds, detail: detailed ? "16:10" : undefined },
  ] as const;
  const [value, setValue] = useState<(typeof options)[number]["value"]>("pier");
  return (
    <ChoiceMenu
      label={copy.chooseNote}
      options={options}
      value={value}
      onValueChange={(next) => {
        setValue(next);
        observe("note", next);
      }}
      isPending={variant === views.pending.id}
    />
  );
}

export function TooltipExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const placement = foundationPlacement(variant);
  return (
    <div {...stylex.props(styles.row)}>
      <Tooltip>
        <Button variant="outline" onClick={() => observe("click", "tooltip")}>
          {copy.help}
        </Button>
        <Tooltip.Content placement={placement}>{copy.helpDescription}</Tooltip.Content>
      </Tooltip>
      <Tooltip>
        <Button variant="outline" onClick={() => observe("click", "rich-tooltip")}>
          {copy.details}
        </Button>
        <Tooltip.Content placement={placement} showArrow>
          <Tooltip.Arrow />
          <strong>{copy.title}</strong>
          <p>{copy.helpDescription}</p>
        </Tooltip.Content>
      </Tooltip>
    </div>
  );
}

export function PopoverExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(false);
  const [value, setValue] = useState(copy.draft);
  const change = (next: boolean) => {
    setOpen(next);
    observe("openChange", next);
  };
  return (
    <Popover open={open} onOpenChange={change}>
      <Button variant="outline">{copy.details}</Button>
      <Popover.Content placement={foundationPlacement(variant)} aria-label={copy.details}>
        <Popover.Dialog>
          <div {...stylex.props(styles.stack, styles.popup)}>
            <FormField label={copy.note}>
              <Input
                value={value}
                onChange={(event) => {
                  setValue(event.target.value);
                  observe("valueChange.length", event.target.value.length);
                }}
              />
            </FormField>
            <Button onClick={() => change(false)} variant="ghost">
              {copy.close}
            </Button>
          </div>
        </Popover.Dialog>
      </Popover.Content>
    </Popover>
  );
}

export function ReaderDialogExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const trigger = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const [refused, setRefused] = useState(false);
  const plain = variant === views.plain.id;
  function change(next: boolean) {
    if (next) setRefused(false);
    setOpen(next);
    observe("openChange", next);
  }
  return (
    <>
      <Button ref={trigger} aria-haspopup="dialog" onClick={() => change(true)}>
        {copy.readerTitle}
      </Button>
      <ReaderDialog
        open={open}
        title={copy.readerTitle}
        closeLabel={copy.close}
        finalFocus={trigger}
        onClose={() => change(false)}
        source={plain ? undefined : "notes.txt"}
        action={
          variant === views.retry.id
            ? {
                label: copy.save,
                failure: refused ? copy.readerFailure : undefined,
                onClick: () => {
                  observe("save", refused);
                  if (refused) change(false);
                  else setRefused(true);
                },
              }
            : undefined
        }
      >
        {plain ? copy.readerBody : copy.readerJournal}
      </ReaderDialog>
    </>
  );
}

export function DropdownExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  type Action = "open" | "duplicate" | "remove" | "unavailable";
  const [selected, setSelected] = useState<Action | null>(null);
  const select = (value: Action) => {
    setSelected(value);
    observe("select", value);
  };
  return (
    <div {...stylex.props(styles.stack)}>
      <Dropdown>
        <Button variant="tertiary" disabled={variant === views.disabled.id}>
          {copy.actions}
        </Button>
        <Dropdown.Popover placement="bottom start" aria-label={copy.actions}>
          <Dropdown.Menu>
            <Dropdown.Item onClick={() => select("open")}>{copy.open}</Dropdown.Item>
            <Dropdown.Item onClick={() => select("duplicate")}>{copy.duplicate}</Dropdown.Item>
            <Dropdown.Item variant="danger" onClick={() => select("remove")}>
              {copy.remove}
            </Dropdown.Item>
            <Dropdown.Item disabled onClick={() => select("unavailable")}>
              {copy.unavailable}
            </Dropdown.Item>
          </Dropdown.Menu>
        </Dropdown.Popover>
      </Dropdown>
      {selected && (
        <p role="status">
          {copy.actionResult}: {copy[selected]}
        </p>
      )}
    </div>
  );
}

function DisclosureDraft({ locale, observe }: Pick<LabExampleProps, "locale" | "observe">) {
  const copy = foundationMessages[locale];
  const [draft, setDraft] = useState(copy.draft);
  return (
    <FormField label={copy.retainedDraft}>
      <Input
        value={draft}
        onChange={(event) => {
          setDraft(event.target.value);
          observe("valueChange.length", event.target.value.length);
        }}
      />
    </FormField>
  );
}

export function DisclosureExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(false);
  return (
    <Disclosure
      open={open}
      onOpenChange={(next) => {
        setOpen(next);
        observe("openChange", next);
      }}
    >
      <Disclosure.Heading>
        <Disclosure.Trigger>
          {copy.disclosure}
          <Disclosure.Indicator />
        </Disclosure.Trigger>
      </Disclosure.Heading>
      <Disclosure.Content keepMounted={variant === views.retained.id}>
        <Disclosure.Body>
          <div {...stylex.props(styles.stack)}>
            <p>{copy.disclosureBody}</p>
            <DisclosureDraft locale={locale} observe={observe} />
          </div>
        </Disclosure.Body>
      </Disclosure.Content>
    </Disclosure>
  );
}
