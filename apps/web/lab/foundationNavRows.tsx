import { FileText, Folder, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import { ArrivingText, Button, HoverTrack, NavGroup, NavRow, vocab } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function notes(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return [copy.bankFerry, copy.bankPier, copy.bankBirds];
}

export function NavRowExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [selected, select] = useState(0);
  const [open, setOpen] = useState(true);
  const [created, setCreated] = useState(0);
  const id = useId();
  const nested = variant === views.branches.id;
  const entries = notes(locale);
  const journal = copy.readerJournal.split("\n\n").map((entry) => entry.split("\n"));
  if (variant === views.wideName.id) entries[0] = copy.navLongNote;
  for (let i = 0; i < created; i++) entries.push(copy.readerTitle + " " + (i + 1));
  const pick = (index: number) => {
    select(index);
    observe("selected", index);
  };
  return (
    <HoverTrack styles={vocab.column}>
      {nested && (
        <NavRow
          icon={Folder}
          active={selected === -1}
          aria-current={selected === -1 ? "page" : undefined}
          onClick={() => pick(-1)}
          toggle={{
            label: copy.navOpenNotes,
            open,
            controls: id,
            onToggle: () => {
              setOpen(!open);
              observe("open", !open);
            },
          }}
          trailing={entries.length}
          action={{
            label: copy.navNewNote,
            icon: Plus,
            onClick: () => {
              setCreated(created + 1);
              setOpen(true);
              pick(entries.length);
            },
          }}
        >
          {copy.readerTitle}
        </NavRow>
      )}
      <div id={id} hidden={!open}>
        {entries.map((entry, i) => (
          <NavRow
            key={i}
            icon={nested ? undefined : FileText}
            indent={nested ? "nested" : "none"}
            active={selected === i}
            aria-current={selected === i ? "page" : undefined}
            disabled={variant === views.disabled.id}
            onClick={() => pick(i)}
            detail={variant === views.withDetails.id ? journal[i]?.[1] : undefined}
            note={journal[i]?.[0]}
          >
            {entry}
          </NavRow>
        ))}
      </div>
    </HoverTrack>
  );
}

export function NavGroupExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [open, setOpen] = useState(variant !== views.collapsed.id);
  const [rows, setRows] = useState(() => (variant === views.empty.id ? [] : notes(locale)));
  const [current, select] = useState(0);
  return (
    <HoverTrack styles={vocab.column}>
      <NavGroup
        label={copy.readerTitle}
        count={rows.length}
        open={open}
        onOpenChange={(next) => {
          setOpen(next);
          observe("open", next);
        }}
        action={{
          label: copy.navNewNote,
          icon: Plus,
          onClick: () => {
            const name = copy.readerTitle + " " + (rows.length + 1);
            setRows([...rows, name]);
            select(rows.length);
            setOpen(true);
            observe("added", name);
          },
        }}
      >
        {rows.map((name, i) => (
          <NavRow
            key={name}
            icon={FileText}
            active={current === i}
            aria-current={current === i ? "page" : undefined}
            onClick={() => {
              select(i);
              observe("selected", name);
            }}
          >
            {name}
          </NavRow>
        ))}
      </NavGroup>
    </HoverTrack>
  );
}

export function ArrivingTextExample({ locale, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [index, setIndex] = useState(0);
  const names = notes(locale);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div>
        <ArrivingText>{names[index]!}</ArrivingText>
      </div>
      <Button
        size="sm"
        variant="tertiary"
        onClick={() => {
          const next = (index + 1) % names.length;
          setIndex(next);
          observe("title", names[next]);
        }}
      >
        {copy.navRename}
      </Button>
    </div>
  );
}
