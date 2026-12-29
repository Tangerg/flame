import { useRef, useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { Trash } from "@flame/icons/react";
import {
  Button,
  DaySections,
  EventHistory,
  Facts,
  RecordTime,
  ListRow,
  Notice,
  MoreMenu,
  PanelHeader,
  ReaderDialog,
  RecordActions,
  RecordBody,
  RecordEntry,
  RecordGroup,
  RecordPanel,
  RecordDisclosure,
  Switch,
  TextIndex,
  useMoreRows,
} from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles as styles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

function fieldNotes(locale: LabLocale) {
  const copy = foundationMessages[locale];
  return [
    {
      id: "birds",
      title: copy.bankBirds,
      body: copy.birdsNote,
      at: new Date(2026, 4, 6, 8, 10, 22).toISOString(),
    },
    {
      id: "pier",
      title: copy.bankPier,
      body: copy.pierNote,
      at: new Date(2026, 4, 6, 6, 30, 5).toISOString(),
    },
    {
      id: "ferry",
      title: copy.bankFerry,
      body: copy.readerBody,
      at: new Date(2026, 4, 5, 5, 45, 36).toISOString(),
    },
  ];
}

export function TextIndexExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const items =
    variant === views.resultRange.id
      ? copy.readerJournal.split("\n\n").map((entry) => {
          const [id, text] = entry.split("\n");
          return { id: id!, text: text! };
        })
      : [
          { id: copy.readerTitle, text: copy.readerJournal },
          ...fieldNotes(locale).map(({ title, body }) => ({ id: title, text: body })),
        ];
  return (
    <TextIndex
      locale={locale}
      items={items}
      pageSize={variant === views.resultRange.id ? 3 : items.length}
      labels={{
        search: copy.searchNotes,
        clear: copy.clear,
        empty: copy.noMatchingNotes,
        pages: copy.readerTitle,
        previous: copy.previousPage,
        next: copy.nextPage,
      }}
    />
  );
}

export function RecordTimeExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [recent] = useState(() => new Date(Date.now() - 12 * 60_000).toISOString());
  const at = fieldNotes(locale)[0]!.at;
  const precision = variant === views.seconds.id ? "second" : "minute";
  return (
    <Facts
      layout="rows"
      values={[
        [copy.recordStamp, <RecordTime locale={locale} at={at} precision={precision} />],
        [
          copy.recordClock,
          <RecordTime locale={locale} at={at} variant="clock" precision={precision} />,
        ],
        [copy.recordDay, <RecordTime locale={locale} at={at} variant="day" />],
        [copy.recordAge, <RecordTime locale={locale} at={recent} variant="relative" />],
      ]}
    />
  );
}

export function EventHistoryExample(props: LabExampleProps) {
  const { copy, notes, note, open, close } = useNotes(props);
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <>
      <EventHistory
        label={copy.readerTitle}
        locale={props.locale}
        precision={props.variant === views.seconds.id ? "second" : "minute"}
        events={notes.map(({ id, at, title, body }) => {
          if (id === "birds") return { id, at, title, body };
          if (id === "pier") return { id, at, title, details: <RecordBody>{body}</RecordBody> };
          return {
            id,
            at,
            title,
            onOpen: (row) => {
              trigger.current = row;
              open(id, row);
            },
          };
        })}
      />
      <ReaderDialog
        open={!!note}
        title={note?.title ?? copy.readerTitle}
        closeLabel={copy.close}
        finalFocus={trigger}
        onClose={close}
      >
        {note?.body}
      </ReaderDialog>
    </>
  );
}

export function DaySectionsExample({ locale, variant, observe }: LabExampleProps) {
  const { rows, refFor, more } = useMoreRows(
    fieldNotes(locale),
    variant === views.incremental.id
      ? {
          initial: 1,
          step: 1,
          label: () => foundationMessages[locale].showEarlier,
        }
      : undefined,
  );
  return (
    <div {...stylex.props(styles.stack)}>
      <DaySections
        records={rows}
        at={(note) => note.at}
        locale={locale}
        precision={variant === views.seconds.id ? "second" : "minute"}
      >
        {(note, time) => (
          <RecordDisclosure
            key={note.id}
            triggerRef={refFor(note)}
            title={note.title}
            time={time}
            onOpenChange={(open) => observe(open ? "open" : "close", note.id)}
          >
            <RecordBody>{note.body}</RecordBody>
          </RecordDisclosure>
        )}
      </DaySections>
      {more}
    </div>
  );
}

function useNotes({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [hidden, hide] = useState<string[]>([]);
  const [selected, select] = useState<{ id: string; row?: HTMLButtonElement } | undefined>(
    variant === views.direct.id ? { id: "pier" } : undefined,
  );
  const notes = fieldNotes(locale).filter(({ id }) => !hidden.includes(id));
  const note = notes.find(({ id }) => id === selected?.id);
  function open(id: string, button: HTMLButtonElement) {
    select({ id, row: button });
    observe("open", id);
  }
  function close() {
    select(undefined);
    observe("close", selected?.id);
  }
  function remove(id: string) {
    if (id === selected?.id) select(undefined);
    hide([...hidden, id]);
    observe("remove", id);
  }
  const reset = !notes.length && (
    <Button
      variant="tertiary"
      onClick={() => {
        hide([]);
        observe("reset");
      }}
    >
      {copy.reset}
    </Button>
  );
  return { copy, notes, note, row: selected?.row, open, close, remove, reset };
}

export function RecordDisclosureExample(props: LabExampleProps) {
  const { copy, notes, remove, reset } = useNotes(props);
  const [failed, setFailed] = useState(props.variant === views.retry.id);
  const withActions = props.variant === views.menu.id;
  return (
    <>
      <RecordGroup variant="list">
        {notes.map(({ id, title, body, at }) => (
          <ListRow key={id}>
            <RecordDisclosure
              title={title}
              time={!withActions && <RecordTime at={at} locale={props.locale} variant="clock" />}
              onOpenChange={(open) => props.observe(open ? "open" : "close", id)}
              actions={
                withActions && (
                  <>
                    <Switch
                      aria-label={copy.enableNotifications + " · " + title}
                      onCheckedChange={(enabled) => props.observe("notifications." + id, enabled)}
                    />
                    <MoreMenu label={copy.more + " · " + title}>
                      <MoreMenu.Item
                        icon={Trash}
                        label={copy.removeItem}
                        onClick={() => remove(id)}
                      />
                    </MoreMenu>
                  </>
                )
              }
              notice={
                failed &&
                id === "pier" && (
                  <Notice
                    status="warning"
                    action={{
                      label: copy.retryRead,
                      onClick: () => {
                        setFailed(false);
                        props.observe("retry", id);
                      },
                    }}
                  >
                    {copy.readerFailure}
                  </Notice>
                )
              }
            >
              <RecordBody>{body}</RecordBody>
            </RecordDisclosure>
          </ListRow>
        ))}
      </RecordGroup>
      {reset}
    </>
  );
}

export function RecordEntryExample(props: LabExampleProps) {
  const { copy, notes, note, open, close, remove, reset } = useNotes(props);
  const trigger = useRef<HTMLButtonElement>(null);
  return (
    <>
      <RecordGroup variant="list">
        {notes.map(({ id, title }) => (
          <RecordEntry
            key={id}
            title={title}
            aria-haspopup="dialog"
            disabled={props.variant === views.disabled.id && id === "pier"}
            onOpen={(button) => {
              trigger.current = button;
              open(id, button);
            }}
            actions={
              props.variant === views.menu.id ? (
                <MoreMenu label={copy.more + " · " + title}>
                  <MoreMenu.Item icon={Trash} label={copy.removeItem} onClick={() => remove(id)} />
                </MoreMenu>
              ) : undefined
            }
          />
        ))}
      </RecordGroup>
      {reset}
      <ReaderDialog
        open={!!note}
        title={note?.title ?? copy.readerTitle}
        closeLabel={copy.close}
        finalFocus={trigger}
        onClose={close}
      >
        {note?.body}
      </ReaderDialog>
    </>
  );
}

export function RecordPanelExample(props: LabExampleProps) {
  const { copy, notes, note, row, open, close, remove, reset } = useNotes(props);
  return (
    <div {...stylex.props(styles.stack, styles.panel)}>
      <RecordPanel
        label={copy.readerTitle}
        header={<PanelHeader title={copy.readerTitle} />}
        opened={
          note && {
            id: note.id,
            title: note.title,
            row,
            backLabel: copy.backToNotes,
            onBack: close,
            children: (
              <>
                <RecordActions>
                  <Button size="sm" variant="tertiary" onClick={() => remove(note.id)}>
                    {copy.removeItem}
                  </Button>
                </RecordActions>
                <RecordBody>{note.body}</RecordBody>
              </>
            ),
          }
        }
      >
        {props.variant === views.eventList.id ? (
          <EventHistory
            label={copy.readerTitle}
            locale={props.locale}
            events={notes.map(({ id, at, title }) => ({
              id,
              at,
              title,
              onOpen: (button) => open(id, button),
            }))}
          />
        ) : (
          <RecordGroup variant="list">
            {notes.map(({ id, title }) => (
              <RecordEntry
                key={id}
                recordId={id}
                title={title}
                onOpen={(button) => open(id, button)}
              />
            ))}
          </RecordGroup>
        )}
        {reset}
      </RecordPanel>
    </div>
  );
}
