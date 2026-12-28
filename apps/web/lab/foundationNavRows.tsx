import { FileText, Folder, Pin, PinOff, Plus } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useId, useState } from "react";
import {
  ArrivingText,
  Button,
  HoverTrack,
  MoreMenu,
  NavGroup,
  NavList,
  NavRow,
  vocab,
} from "@flame/ui";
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

export function NavListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const movable = variant === views.movable.id;
  const indent = variant === views.branches.id ? "nested" : "none";
  const names = [
    ...notes(locale),
    copy.glanceGangway,
    copy.glanceRails,
    copy.glanceBuoy,
    copy.glanceSandbar,
    copy.glanceLight,
  ];
  const [order, setOrder] = useState(() => names.map((_, i) => String(i)));
  const [pinned, setPinned] = useState<readonly string[]>(["0"]);
  const [selected, select] = useState("6");
  const [pinnedOpen, showPinned] = useState(true);
  const [recentOpen, showRecent] = useState(true);

  const list = (fixed: boolean) => {
    const rows = order
      .filter((id) => !movable || pinned.includes(id) === fixed)
      .map((id) => ({ id, name: names[Number(id)]! }));
    if (!rows.length) return null;
    return (
      <NavList
        items={rows}
        currentId={selected}
        initial={3}
        indent={indent}
        moreLabel={copy.moreText}
        lessLabel={copy.lessText}
      >
        {({ id, name }) => (
          <NavRow
            icon={fixed ? Pin : undefined}
            indent={indent}
            active={selected === id}
            aria-current={selected === id ? "page" : undefined}
            onClick={() => {
              select(id);
              observe("select", name);
            }}
            action={
              movable && (
                <MoreMenu label={copy.navOptions.replace("{name}", name)}>
                  <MoreMenu.Item
                    icon={fixed ? PinOff : Pin}
                    label={(fixed ? copy.navUnpin : copy.glancePin).replace("{name}", name)}
                    onClick={() => {
                      setPinned(fixed ? pinned.filter((item) => item !== id) : [id, ...pinned]);
                      if (fixed) showRecent(true);
                      else showPinned(true);
                      setOrder([id, ...order.filter((item) => item !== id)]);
                      observe(fixed ? "unpin" : "pin", name);
                    }}
                  />
                  {rows.length > 1 && (
                    <MoreMenu.Item
                      label={rows[0]?.id === id ? copy.navToEnd : copy.navToTop}
                      onClick={() => {
                        const rest = order.filter((item) => item !== id);
                        setOrder(rows[0]?.id === id ? [...rest, id] : [id, ...rest]);
                        observe("move", name);
                      }}
                    />
                  )}
                </MoreMenu>
              )
            }
          >
            {name}
          </NavRow>
        )}
      </NavList>
    );
  };
  return (
    <HoverTrack styles={vocab.column}>
      {movable ? (
        <>
          <NavGroup label={copy.tabPinned} open={pinnedOpen} onOpenChange={showPinned}>
            {list(true)}
          </NavGroup>
          <NavGroup label={copy.recentNotes} open={recentOpen} onOpenChange={showRecent}>
            {list(false)}
          </NavGroup>
        </>
      ) : (
        list(false)
      )}
    </HoverTrack>
  );
}
