import { BookOpen, ChartColumn, FileText, Globe, Image } from "@flame/icons/react";
import * as stylex from "@stylexjs/stylex";
import { useState } from "react";
import { ViewLauncher, ViewMenu, vocab, type ViewOption } from "@flame/ui";
import { space } from "@flame/ui/tokens.stylex";
import { foundationMessages } from "./foundationMessages";
import { foundationStyles } from "./foundationStyles";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps, LabLocale } from "./story";

const styles = stylex.create({
  launcher: { height: "min(19rem, 68dvh)" },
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

export function ViewLauncherExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const items = choices(locale);
  if (variant === views.wideName.id)
    items[0] = { id: "ferry", title: copy.navLongNote, icon: FileText };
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
