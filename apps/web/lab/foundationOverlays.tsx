import { useRef, useState } from "react";
import { BookOpen, ChevronDown, FileText, Plus, Save, Trash, X } from "@flame/icons/react";
import { createTranslator } from "@flame/component-sdk";
import * as stylex from "@stylexjs/stylex";
import {
  Button,
  ChoiceMenu,
  ConfirmDialog,
  ContextMenu,
  CopyButton,
  DialogPresence,
  Disclosure,
  LiteralBlock,
  RecordGroup,
  Dropdown,
  FormDialog,
  FormField,
  Icon,
  MenuActions,
  Notice,
  Popover,
  RankedCatalogPicker,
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
  const clear = variant === views.clearChoice.id;
  const field = useRef<HTMLInputElement>(null);
  const created = useRef(false);
  const [added, setAdded] = useState<string[]>([]);
  const [name, setName] = useState<string>();
  const [value, setValue] = useState<string | undefined>("pier");
  const loading = variant === views.loading.id && !added.length;
  const options = [
    { value: "ferry", label: copy.bankFerry, detail: detailed ? "05:45" : undefined },
    { value: "pier", label: copy.bankPier, detail: detailed ? "10:20" : undefined },
    { value: "birds", label: copy.bankBirds, detail: detailed ? "16:10" : undefined },
    ...added.map((label, index) => ({ value: String(index), label })),
  ];
  function choose(next?: string) {
    setValue(next);
    observe("note", next ?? null);
  }
  if (!clear && variant !== views.createChoice.id && variant !== views.loading.id) {
    return (
      <ChoiceMenu
        label={copy.chooseNote}
        options={options}
        value={value}
        onValueChange={choose}
        isPending={variant === views.pending.id}
      />
    );
  }
  return (
    <div {...stylex.props(styles.stack)}>
      <div {...stylex.props(styles.row)}>
        <ChoiceMenu
          label={copy.chooseNote}
          trigger={
            <Button size="sm" variant="tertiary">
              <Icon glyph={BookOpen} />
              {options.find((option) => option.value === value)?.label ?? copy.chooseNote}
            </Button>
          }
          icon={BookOpen}
          loadingLabel={loading ? copy.loadingNotes : undefined}
          options={options}
          value={value}
          onValueChange={choose}
          onAfterClose={() => field.current?.focus()}
          action={
            clear
              ? { icon: X, label: copy.noFieldNote, disabled: !value, onChoose: () => choose() }
              : {
                  icon: Plus,
                  label: copy.addFieldNote,
                  onOpen: () => {
                    created.current = false;
                    setName("");
                  },
                }
          }
        />
      </div>
      <Input aria-label={copy.composeText} ref={field} placeholder={copy.messagePrompt} />
      <DialogPresence>
        {name !== undefined && (
          <FormDialog
            open
            title={copy.addFieldNote}
            size="sm"
            cancelLabel={copy.cancel}
            submitLabel={copy.saveText}
            disabled={!name.trim()}
            finalFocus={() => (created.current ? field.current : true)}
            onClose={() => setName(undefined)}
            onSubmit={() => {
              created.current = true;
              choose(String(added.length));
              setAdded([...added, name.trim()]);
              setName(undefined);
            }}
          >
            <FormField label={copy.name}>
              <Input value={name} onChange={(e) => setName(e.currentTarget.value)} />
            </FormField>
          </FormDialog>
        )}
      </DialogPresence>
    </div>
  );
}

export function RankedCatalogPickerExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const plain = variant === views.plain.id;
  const [current, setCurrent] = useState("pier");
  const [recent, setRecent] = useState(["pier"]);
  const [offline, setOffline] = useState(variant === views.retry.id);
  const east = { id: "east", label: copy.eastChannel };
  const west = { id: "west", label: copy.westChannel };
  const notes = [
    { id: "ferry", label: copy.bankFerry, group: east, text: copy.ferryNote },
    { id: "pier", label: copy.bankPier, group: east, text: copy.pierNote },
    { id: "birds", label: copy.bankBirds, group: west, text: copy.birdsNote },
    {
      id: "light",
      label: copy.glanceLight,
      group: west,
      text: copy.beaconAnswer,
      warning: copy.noteDraft,
    },
  ];
  const items = notes
    .filter((note) => !offline || note.group === east)
    .map((note) => ({
      ...note,
      group: plain ? undefined : note.group,
      keywords: [note.group.label],
      active: note.id === current,
    }));
  return (
    <RankedCatalogPicker
      items={items}
      trigger={<Button variant="tertiary">{items.find((item) => item.active)?.label}</Button>}
      label={copy.chooseNote}
      placeholder={copy.searchNotes}
      clearLabel={copy.clear}
      emptyLabel={copy.noMatchingNotes}
      placement="bottom start"
      recent={{ label: copy.recentNotes, ids: recent }}
      details={
        plain
          ? undefined
          : {
              label: (item) => `${copy.details} · ${item.label}`,
              title: copy.details,
              backLabel: copy.backToNotes,
              render: (item) => ({ title: item.label, body: item.text }),
            }
      }
      feedback={offline ? <Notice status="warning">{copy.offlineNotes}</Notice> : undefined}
      actions={
        offline ? (
          <Button
            size="sm"
            variant="tertiary"
            onClick={() => {
              setOffline(false);
              observe("retry", true);
            }}
          >
            {copy.retryRead}
          </Button>
        ) : undefined
      }
      onOpenChange={(open) => observe("openChange", open)}
      onSelect={({ id }) => {
        setCurrent(id);
        setRecent([id, ...recent.filter((entry) => entry !== id)].slice(0, 2));
        observe("select", id);
      }}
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
                  if (refused) {
                    change(false);
                  } else {
                    setRefused(true);
                  }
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

export function MenuActionsExample({ variant, locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const trigger = useRef<HTMLButtonElement>(null);
  const [note, setNote] = useState(copy.bankPier);
  const [result, setResult] = useState("");
  const [confirm, setConfirm] = useState(false);
  const restricted = variant === views.disabled.id;
  const actions = (
    <MenuActions
      items={[
        {
          id: "save",
          label: copy.save,
          icon: Save,
          disabled: restricted,
          onClick: () => {
            setResult(copy.saved);
            observe("save", note);
          },
        },
        {
          id: "notes",
          label: copy.chooseNote,
          icon: BookOpen,
          items: [copy.bankFerry, copy.bankPier, copy.bankBirds].map(
            (name) =>
              !restricted && {
                id: name,
                label: name,
                disabled: note === name,
                onClick: () => {
                  setNote(name);
                  setResult("");
                  observe("open", name);
                },
              },
          ),
        },
        {
          id: "discard",
          label: copy.discard,
          icon: Trash,
          variant: "danger",
          onAfterClose: () => setConfirm(true),
        },
      ]}
    />
  );
  return (
    <div {...stylex.props(styles.pair)}>
      <ContextMenu>
        <ContextMenu.Trigger render={<div />}>
          <Dropdown>
            <Button variant="tertiary" ref={trigger}>
              <Icon glyph={FileText} />
              {note}
              <Icon glyph={ChevronDown} size="xs" />
            </Button>
            <Dropdown.Popover placement="bottom start" aria-label={note}>
              <Dropdown.Menu>{actions}</Dropdown.Menu>
            </Dropdown.Popover>
          </Dropdown>
        </ContextMenu.Trigger>
        <ContextMenu.Popover aria-label={note} finalFocus={trigger}>
          <ContextMenu.Menu>{actions}</ContextMenu.Menu>
        </ContextMenu.Popover>
      </ContextMenu>
      <span role="status">{result}</span>
      <DialogPresence>
        {confirm && (
          <ConfirmDialog
            open
            title={copy.confirmTitle}
            description={copy.discardNote}
            confirmLabel={copy.discard}
            cancelLabel={copy.cancel}
            finalFocus={trigger}
            destructive
            onConfirm={() => {
              setConfirm(false);
              setResult(copy.discarded);
              observe("discard", note);
            }}
            onCancel={() => setConfirm(false)}
          />
        )}
      </DialogPresence>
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
  if (variant === views.row.id) {
    return (
      <RecordGroup variant="list">
        <Disclosure summary={copy.bankBirds} onOpenChange={(open) => observe("birds", open)}>
          {copy.birdsNote}
        </Disclosure>
        <Disclosure summary={copy.bankPier} onOpenChange={(open) => observe("pier", open)}>
          {copy.pierNote}
        </Disclosure>
      </RecordGroup>
    );
  }
  if (variant === views.copy.id) {
    const t = createTranslator({}, locale);
    const text = "ENOENT  notes/estuary.md";
    return (
      <Disclosure
        summary={copy.diagnostics}
        onOpenChange={(next) => observe("openChange", next)}
        actions={
          <CopyButton
            showLabel
            material={text}
            label={copy.copyDiagnostics}
            copiedLabel={t("common.copied")}
          />
        }
      >
        <LiteralBlock label={copy.diagnostics} text={text} />
      </Disclosure>
    );
  }
  return (
    <Disclosure
      summary={copy.disclosure}
      keepMounted={variant === views.retained.id}
      onOpenChange={(next) => observe("openChange", next)}
    >
      <DisclosureDraft locale={locale} observe={observe} />
    </Disclosure>
  );
}
