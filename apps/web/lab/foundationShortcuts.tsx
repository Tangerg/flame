import { useState } from "react";
import * as stylex from "@stylexjs/stylex";
import { foundationStyles } from "./foundationStyles";
import { ListRow, RecordGroup, RecordHeading, ShortcutKeys, ShortcutList } from "@flame/ui";
import { foundationMessages } from "./foundationMessages";
import { foundationViews as views } from "./foundationVariants";
import type { LabExampleProps } from "./story";

export function ShortcutKeysExample({ locale, variant }: LabExampleProps) {
  const copy = foundationMessages[locale];
  return (
    <div {...stylex.props(foundationStyles.listInset)}>
      <RecordGroup variant="list">
        {[
          { label: copy.openSearch, combo: "Mod+K" },
          { label: copy.searchNotes, combo: "Mod+Shift+J" },
          { label: copy.save, combo: "Alt+Enter" },
        ].map(({ label, combo }) => (
          <ListRow key={combo}>
            <RecordHeading
              title={label}
              controls={<ShortcutKeys combo={combo} compact={variant === views.compact.id} />}
            />
          </ListRow>
        ))}
      </RecordGroup>
    </div>
  );
}

export function ShortcutListExample({ locale, variant, observe }: LabExampleProps) {
  const copy = foundationMessages[locale];
  const [edits, setEdits] = useState<Record<string, string | null>>(
    variant === views.stored.id ? { map: "Shift+L", photo: "Shift+J" } : {},
  );
  const fixed = { id: "save", label: copy.save, combos: ["Shift+Enter", "Mod+Enter"] };
  const commands = [
    { id: "map", label: copy.viewMap, initial: "Shift+J" },
    { id: "photo", label: copy.viewPictures, initial: "Shift+K" },
    { id: "water", label: copy.viewReadings },
  ].map((item) => ({
    ...item,
    editable: true as const,
    overridden: item.id in edits,
    combo: item.id in edits ? (edits[item.id] ?? undefined) : item.initial,
  }));
  return (
    <div {...stylex.props(foundationStyles.scroll, foundationStyles.listInset)}>
      <ShortcutList
        label={copy.shortcuts}
        groups={[
          { label: copy.readerTitle, items: [fixed] },
          { label: copy.views, items: commands },
        ]}
        search={{
          label: copy.shortcutFilter,
          placeholder: copy.shortcutFilter,
          clearLabel: copy.clear,
        }}
        labels={{
          edit: (name) => copy.shortcutEdit.replace("{name}", name),
          or: copy.shortcutOr,
          empty: copy.shortcutEmpty,
          recording: copy.shortcutPress,
          cancel: copy.cancel,
          reset: copy.restoreFormats,
          resetAll: copy.shortcutAll,
          replace: copy.shortcutReplace,
          recordAgain: copy.shortcutRepeat,
        }}
        onResetAll={
          Object.keys(edits).length
            ? () => {
                setEdits({});
                observe("reset");
              }
            : undefined
        }
        onEdit={(id, edit, replacement) => {
          const next = { ...edits };
          const combo =
            edit.kind === "assign" ? edit.combo : commands.find((item) => item.id === id)?.initial;
          if (combo) {
            if (fixed.combos.includes(combo)) {
              return { combo, message: copy.shortcutBusy.replace("{name}", fixed.label) };
            }
            const owner = commands.find((item) => item.id !== id && item.combo === combo);
            if (owner) {
              if (replacement?.commandId !== owner.id || replacement.combo !== combo) {
                return {
                  combo,
                  message: copy.shortcutBusy.replace("{name}", owner.label),
                  replaceId: owner.id,
                };
              }
              next[owner.id] = null;
            }
          }
          if (edit.kind === "restore") {
            delete next[id];
          } else {
            next[id] = edit.combo;
          }
          setEdits(next);
          observe(edit.kind, combo);
        }}
      />
    </div>
  );
}
