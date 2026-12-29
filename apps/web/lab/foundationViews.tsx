import { BookOpen, ChartColumn, FileText, Globe, Image, RotateLeft } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useRef, useState } from "react";
import {
  Button,
  ContentTabs,
  Icon,
  SkeletonText,
  Tabs,
  Tooltip,
  ViewLauncher,
  ViewMenu,
  ViewTabs,
  vocab,
  type ViewOption,
  type ViewTab,
} from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const styles = stylex.create({
  launcher: { height: "min(19rem, 68dvh)" },
  compact: { width: "min(100%, 20rem)" },
  heading: { display: "flex", alignItems: "center", gap: space.s2, minWidth: 0 },
  result: { minWidth: 0, minHeight: "1lh", paddingInline: space.s1, overflowWrap: "anywhere" },
});

function choices(locale: LabLocale): ViewOption[] {
  const copy = foundationMessages[locale];
  return [
    { id: "notes", title: copy.readerTitle, icon: BookOpen },
    { id: "photos", title: copy.viewPictures, icon: Image },
    { id: "levels", title: copy.viewReadings, icon: ChartColumn },
    { id: "map", title: copy.viewMap, icon: Globe },
  ];
}

export function ContentTabsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const loading = variant === views.loading.id;
  const [count, setCount] = useState(0);
  const [value, setValue] = useState(0);
  const entries = copy.readerJournal.split("\n\n").slice(0, variant === views.scrolling.id ? 8 : 3);
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <ContentTabs
        label={copy.readerTitle}
        value={value}
        onValueChange={(index) => {
          setValue(index);
          observe("entry", index);
        }}
        pending={<SkeletonText label={copy.loadingNotes} />}
        items={entries.map((entry, index) => {
          const [time, note] = entry.split("\n");
          return {
            value: index,
            label: time!,
            disabled: loading ? index >= count : variant === views.disabled.id && index === 1,
            content: <div {...stylex.props(styles.result)}>{note}</div>,
          };
        })}
      />
      {loading && (
        <div {...stylex.props(foundationStyles.pair)}>
          <Button
            size="sm"
            variant="tertiary"
            disabled={count === entries.length}
            onClick={() => {
              setCount(count + 1);
              observe("loaded", count + 1);
            }}
          >
            {copy.nextReading}
          </Button>
        </div>
      )}
    </div>
  );
}

export function ViewLauncherExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const items = choices(locale);
  if (variant === views.wideName.id) {
    items[0] = { id: "ferry", title: copy.navLongNote, icon: FileText };
  }
  const groups =
    variant === views.plain.id
      ? [items]
      : variant === views.withoutPrimary.id
        ? [[], items.slice(2)]
        : [items.slice(0, 2), items.slice(2)];
  const [chosen, select] = useState<string>();
  return (
    <div {...stylex.props(foundationStyles.stack)}>
      <div {...stylex.props(styles.launcher)}>
        <ViewLauncher
          label={copy.openViews}
          moreLabel={copy.more}
          groups={groups}
          onOpen={(id) => {
            select(id);
            observe("open", id);
          }}
        />
      </div>
      <output aria-label={copy.selected} {...stylex.props(styles.result, vocab.muted)}>
        {items.find((item) => item.id === chosen)?.title}
      </output>
    </div>
  );
}

type NoteTab = ViewTab & { text: string };

function noteTabs(locale: LabLocale, variant: string): NoteTab[] {
  const copy = foundationMessages[locale];
  const notes = [
    { id: "boat", title: copy.bankFerry, icon: BookOpen, text: copy.ferryNote },
    { id: "pier", title: copy.bankPier, icon: BookOpen, text: copy.pierNote },
    { id: "birds", title: copy.bankBirds, icon: BookOpen, text: copy.birdsNote },
  ];
  const files = ["spring", "autumn"].map((detail, index) => ({
    id: detail,
    title: copy.notesFile + " · " + detail,
    icon: FileText,
    display: { name: copy.notesFile, detail },
    file: { path: "observations/" + detail + "/" + copy.notesFile },
    text: index ? copy.beaconAnswer : copy.readerBody,
  }));
  if (variant === views.oneFile.id) return files.slice(0, 1);
  if (variant === views.duplicates.id) return files;
  if (variant === views.scrolling.id) return [...notes, ...files];
  return notes;
}

export function ViewTabsExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const reset = useRef<HTMLButtonElement>(null);
  const [tabs, setTabs] = useState(() => noteTabs(locale, variant));
  const [value, select] = useState<string | null>(() => tabs[0]?.id ?? null);
  function close(id: string) {
    const rest = tabs.filter((tab) => tab.id !== id);
    if (id === value) {
      select((rest[tabs.findIndex((tab) => tab.id === id)] ?? rest.at(-1))?.id ?? null);
    }
    setTabs(rest);
    observe("close", id);
  }
  return (
    <ViewTabs
      value={value}
      onValueChange={(id) => {
        select(id);
        observe("select", id);
      }}
      {...stylex.props(foundationStyles.stack, variant === views.scrolling.id && styles.compact)}
    >
      <div {...stylex.props(styles.heading)}>
        <ViewTabs.List
          label={copy.readerTitle}
          allLabel={copy.changeViews}
          tabs={tabs}
          closeLabel={(title) => copy.tabClose.replace("{name}", title)}
          onClose={close}
          closeOthers={{
            label: copy.tabOthers,
            onClick: (id) => {
              select(id);
              setTabs(tabs.filter((tab) => tab.id === id));
              observe("keep", id);
            },
          }}
          closeAll={{
            label: copy.tabAll,
            onClick: () => {
              select(null);
              setTabs([]);
              observe("closeAll");
            },
          }}
          pin={{
            label: copy.tabPin,
            onClick: (id) => {
              setTabs(
                tabs.map((tab) =>
                  tab.id === id && tab.file
                    ? { ...tab, description: copy.tabPinned, file: { ...tab.file, pinned: true } }
                    : tab,
                ),
              );
              observe("pin", id);
            },
          }}
          fallbackFocus={() => reset.current}
          reorder={{
            onMove: (id, to) => {
              const from = tabs.findIndex((tab) => tab.id === id);
              if (from < 0 || from === to || to < 0 || to >= tabs.length) return null;
              const moved = tabs[from]!;
              setTabs(tabs.toSpliced(from, 1).toSpliced(to, 0, moved));
              observe("move", id);
              return copy.tabMoved
                .replace("{name}", moved.title)
                .replace("{n}", String(to + 1))
                .replace("{total}", String(tabs.length));
            },
            handleLabel: (title) => copy.tabMove.replace("{name}", title),
            liftedLabel: (title) => copy.tabPicked.replace("{name}", title),
            unchangedLabel: (title) => copy.tabKept.replace("{name}", title),
            instructions: copy.tabDrag,
            moveLeftLabel: copy.tabLeft,
            moveRightLabel: copy.tabRight,
          }}
        />
        <Tooltip.Button
          ref={reset}
          aria-label={copy.reset}
          variant="ghost"
          size="sm"
          isIconOnly
          onClick={() => {
            const next = noteTabs(locale, variant);
            setTabs(next);
            select(next[0]?.id ?? null);
            observe("reset");
          }}
        >
          <Icon glyph={RotateLeft} />
        </Tooltip.Button>
      </div>
      {tabs.map((tab) => (
        <Tabs.Panel key={tab.id} value={tab.id} {...stylex.props(styles.result)}>
          {tab.text}
        </Tabs.Panel>
      ))}
    </ViewTabs>
  );
}

export function ViewMenuExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const switching = variant !== views.plain.id;
  const items = choices(locale);
  if (variant === views.wideName.id) {
    const files = ["ferry/spring", "ferry/autumn/observations/2026/east-bank"].map((detail) => ({
      id: detail,
      title: copy.notesFile + " · " + detail,
      icon: FileText,
      display: { name: copy.notesFile, detail },
    }));
    items.splice(0, 2, ...files);
  }
  const [chosen, select] = useState(switching ? items[0]?.id : undefined);
  return (
    <div {...stylex.props(styles.heading)}>
      <ViewMenu
        label={switching ? copy.changeViews : copy.openViews}
        groups={switching ? [items] : [items.slice(0, 2), items.slice(2)]}
        currentId={switching ? chosen : undefined}
        onOpen={(id) => {
          select(id);
          observe("open", id);
        }}
      />
      <output aria-label={copy.selected} {...stylex.props(styles.result)}>
        {items.find((item) => item.id === chosen)?.title}
      </output>
    </div>
  );
}
