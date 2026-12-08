import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import {
  AlertDialog,
  Button,
  Disclosure,
  Dropdown,
  FormField,
  Popover,
  Tooltip,
  Input,
  Modal,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationPlacement, foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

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

export function ModalExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(copy.draft);
  const [settlement, setSettlement] = useState<"saved" | "discarded" | null>(null);
  const opener = useRef<HTMLButtonElement>(null);
  const size = variant === views.sm.id || variant === views.lg.id ? variant : "md";
  const change = (next: boolean) => {
    setOpen(next);
    observe("openChange", next);
  };
  const settle = (next: "saved" | "discarded") => {
    setSettlement(next);
    if (next === "discarded") {
      setDraft("");
      observe("discard");
    } else observe("save.length", draft.length);
    change(false);
  };
  return (
    <div {...stylex.props(styles.stack)}>
      <Button ref={opener} variant="outline" onClick={() => change(true)}>
        {copy.openDialog}
      </Button>
      {settlement && <p role="status">{copy[settlement]}</p>}
      {variant === views.confirmation.id ? (
        <AlertDialog open={open} onOpenChange={change}>
          <AlertDialog.Backdrop>
            <AlertDialog.Container size="sm" finalFocus={opener}>
              <AlertDialog.Dialog>
                <AlertDialog.Header>
                  <AlertDialog.Icon status="danger" />
                  <AlertDialog.Heading>{copy.confirmTitle}</AlertDialog.Heading>
                </AlertDialog.Header>
                <AlertDialog.Body>
                  <p>{copy.confirmDescription}</p>
                </AlertDialog.Body>
                <AlertDialog.Footer>
                  <Button onClick={() => change(false)} variant="tertiary">
                    {copy.cancel}
                  </Button>
                  <Button onClick={() => settle("discarded")} variant="danger">
                    {copy.discard}
                  </Button>
                </AlertDialog.Footer>
              </AlertDialog.Dialog>
            </AlertDialog.Container>
          </AlertDialog.Backdrop>
        </AlertDialog>
      ) : (
        <Modal open={open} onOpenChange={change}>
          <Modal.Backdrop>
            <Modal.Container size={size} finalFocus={opener}>
              <Modal.Dialog>
                <Modal.CloseTrigger aria-label={copy.close} />
                <Modal.Header>
                  <Modal.Heading>{copy.title}</Modal.Heading>
                </Modal.Header>
                <Modal.Body>
                  <Modal.Description>{copy.overlayDescription}</Modal.Description>
                  <FormField label={copy.note}>
                    <Input
                      value={draft}
                      onChange={(event) => {
                        setDraft(event.target.value);
                        observe("valueChange.length", event.target.value.length);
                      }}
                    />
                  </FormField>
                </Modal.Body>
                <Modal.Footer>
                  <Button onClick={() => change(false)} variant="secondary">
                    {copy.cancel}
                  </Button>
                  <Button onClick={() => settle("saved")} variant="primary">
                    {copy.save}
                  </Button>
                </Modal.Footer>
              </Modal.Dialog>
            </Modal.Container>
          </Modal.Backdrop>
        </Modal>
      )}
    </div>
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
        <Button variant="secondary" disabled={variant === views.disabled.id}>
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
